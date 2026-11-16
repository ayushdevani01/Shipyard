package microvm

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	ecstypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"
	"github.com/aws/aws-sdk-go-v2/service/efs"
	efstypes "github.com/aws/aws-sdk-go-v2/service/efs/types"
)

// Fargate runs one ECS Fargate task per project. Each task is its own Firecracker
// microVM with a private IP in the VPC, so the control plane dials the daemon
// directly (no auth proxy). The project's files live on EFS, mounted through a
// per-project access point at the same path the control plane uses, so the
// daemon sees exactly the paths the API sends.
//
// Fargate has no suspend: Suspend and Terminate stop the task, and the next
// start launches a fresh one against the same EFS directory.

const (
	fargateContainer = "agent"
	fargateVolume    = "workspace"
	fargateStartedBy = "shipyard-api"
)

var projectIDPattern = regexp.MustCompile(`^[A-Za-z0-9-]{1,100}$`)

// ErrFargateNotConfigured is returned by NewFargateFromEnv when required settings are missing.
var ErrFargateNotConfigured = errors.New("microvm: Fargate backend is not configured")

type ecsAPI interface {
	RegisterTaskDefinition(ctx context.Context, in *ecs.RegisterTaskDefinitionInput, opts ...func(*ecs.Options)) (*ecs.RegisterTaskDefinitionOutput, error)
	RunTask(ctx context.Context, in *ecs.RunTaskInput, opts ...func(*ecs.Options)) (*ecs.RunTaskOutput, error)
	DescribeTasks(ctx context.Context, in *ecs.DescribeTasksInput, opts ...func(*ecs.Options)) (*ecs.DescribeTasksOutput, error)
	StopTask(ctx context.Context, in *ecs.StopTaskInput, opts ...func(*ecs.Options)) (*ecs.StopTaskOutput, error)
	ListTasks(ctx context.Context, in *ecs.ListTasksInput, opts ...func(*ecs.Options)) (*ecs.ListTasksOutput, error)
}

type efsAPI interface {
	CreateAccessPoint(ctx context.Context, in *efs.CreateAccessPointInput, opts ...func(*efs.Options)) (*efs.CreateAccessPointOutput, error)
	DescribeAccessPoints(ctx context.Context, in *efs.DescribeAccessPointsInput, opts ...func(*efs.Options)) (*efs.DescribeAccessPointsOutput, error)
}

// FargateConfig holds the infrastructure identifiers created by infra/agents.tf.
type FargateConfig struct {
	Cluster          string
	Image            string
	ExecutionRoleARN string
	TaskRoleARN      string
	LogGroup         string
	Region           string
	Subnets          []string
	SecurityGroups   []string
	FileSystemID     string
	// WorkspaceRoot is the absolute workspace path used by the control plane; each
	// project is mounted at WorkspaceRoot/<projectID> inside its task.
	WorkspaceRoot string
	// UID/GID own every file the task writes (the access point enforces them) and
	// must match the control-plane user so both sides can read and write.
	UID, GID   int64
	CPU        string // e.g. "2048"
	MemoryMiB  string // e.g. "4096"
	DaemonPort int
	HooksPort  int
}

// Fargate implements Client, ProjectRunner and Reaper.
type Fargate struct {
	cfg  FargateConfig
	ecs  ecsAPI
	efs  efsAPI
	dial func(ctx context.Context, addr string) error

	pollInterval time.Duration
	runTimeout   time.Duration
}

var (
	_ Client        = (*Fargate)(nil)
	_ ProjectRunner = (*Fargate)(nil)
	_ Reaper        = (*Fargate)(nil)
)

// NewFargate builds a Fargate client from explicit API clients (tests inject fakes).
func NewFargate(cfg FargateConfig, e ecsAPI, f efsAPI) (*Fargate, error) {
	if cfg.Cluster == "" || cfg.Image == "" || cfg.FileSystemID == "" || len(cfg.Subnets) == 0 ||
		len(cfg.SecurityGroups) == 0 || cfg.ExecutionRoleARN == "" || cfg.WorkspaceRoot == "" {
		return nil, fmt.Errorf("%w: cluster, image, file system, subnets, security groups, execution role and workspace root are required", ErrFargateNotConfigured)
	}
	if !path.IsAbs(cfg.WorkspaceRoot) {
		return nil, fmt.Errorf("%w: workspace root %q must be absolute", ErrFargateNotConfigured, cfg.WorkspaceRoot)
	}
	if cfg.UID <= 0 || cfg.GID <= 0 {
		return nil, fmt.Errorf("%w: EFS uid/gid are required", ErrFargateNotConfigured)
	}
	if cfg.CPU == "" {
		cfg.CPU = "2048"
	}
	if cfg.MemoryMiB == "" {
		cfg.MemoryMiB = "4096"
	}
	if cfg.DaemonPort == 0 {
		cfg.DaemonPort = 50051
	}
	if cfg.HooksPort == 0 {
		cfg.HooksPort = 9100
	}
	return &Fargate{
		cfg:          cfg,
		ecs:          e,
		efs:          f,
		pollInterval: 2 * time.Second,
		runTimeout:   4 * time.Minute,
		dial: func(ctx context.Context, addr string) error {
			var d net.Dialer
			c, err := d.DialContext(ctx, "tcp", addr)
			if err != nil {
				return err
			}
			return c.Close()
		},
	}, nil
}

// NewFargateFromEnv reads SHIPYARD_FARGATE_* / SHIPYARD_EFS_* and uses the default
// AWS credential chain, which on EC2 means the instance role.
func NewFargateFromEnv(ctx context.Context) (*Fargate, error) {
	region := firstEnv("AWS_REGION", "AWS_DEFAULT_REGION")
	if region == "" {
		region = "us-east-1"
	}
	uid, _ := strconv.ParseInt(os.Getenv("SHIPYARD_EFS_UID"), 10, 64)
	gid, _ := strconv.ParseInt(os.Getenv("SHIPYARD_EFS_GID"), 10, 64)
	cfg := FargateConfig{
		Cluster:          os.Getenv("SHIPYARD_FARGATE_CLUSTER"),
		Image:            os.Getenv("SHIPYARD_FARGATE_IMAGE"),
		ExecutionRoleARN: os.Getenv("SHIPYARD_FARGATE_EXECUTION_ROLE_ARN"),
		TaskRoleARN:      os.Getenv("SHIPYARD_FARGATE_TASK_ROLE_ARN"),
		LogGroup:         os.Getenv("SHIPYARD_FARGATE_LOG_GROUP"),
		Region:           region,
		Subnets:          splitCSV(os.Getenv("SHIPYARD_FARGATE_SUBNETS")),
		SecurityGroups:   splitCSV(os.Getenv("SHIPYARD_FARGATE_SECURITY_GROUPS")),
		FileSystemID:     os.Getenv("SHIPYARD_EFS_ID"),
		WorkspaceRoot:    os.Getenv("SHIPYARD_WORKSPACE_ROOT"),
		UID:              uid,
		GID:              gid,
		CPU:              os.Getenv("SHIPYARD_FARGATE_CPU"),
		MemoryMiB:        os.Getenv("SHIPYARD_FARGATE_MEMORY"),
	}
	awsCfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region))
	if err != nil {
		return nil, fmt.Errorf("microvm: load AWS config: %w", err)
	}
	return NewFargate(cfg, ecs.NewFromConfig(awsCfg), efs.NewFromConfig(awsCfg))
}

func firstEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

func splitCSV(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Run is not supported: Fargate needs the project to pick its storage.
func (f *Fargate) Run(context.Context, string) (*MicroVM, error) {
	return nil, fmt.Errorf("%w: Fargate requires RunProject", ErrInvalidArgument)
}

// RunProject starts a task for projectID and returns once its daemon accepts connections.
func (f *Fargate) RunProject(ctx context.Context, projectID, template string) (*MicroVM, error) {
	if !projectIDPattern.MatchString(projectID) {
		return nil, fmt.Errorf("%w: invalid project id", ErrInvalidArgument)
	}
	ctx, cancel := context.WithTimeout(ctx, f.runTimeout)
	defer cancel()

	accessPoint, err := f.ensureAccessPoint(ctx, projectID)
	if err != nil {
		return nil, err
	}
	taskDef, err := f.registerTaskDefinition(ctx, projectID, accessPoint)
	if err != nil {
		return nil, err
	}
	out, err := f.ecs.RunTask(ctx, &ecs.RunTaskInput{
		Cluster:        aws.String(f.cfg.Cluster),
		TaskDefinition: aws.String(taskDef),
		Count:          aws.Int32(1),
		LaunchType:     ecstypes.LaunchTypeFargate,
		StartedBy:      aws.String(fargateStartedBy),
		NetworkConfiguration: &ecstypes.NetworkConfiguration{AwsvpcConfiguration: &ecstypes.AwsVpcConfiguration{
			Subnets:        f.cfg.Subnets,
			SecurityGroups: f.cfg.SecurityGroups,
			// The tasks need internet for npm and the model API. Inbound is limited
			// to the control plane by security group, so a public IP is not exposed.
			AssignPublicIp: ecstypes.AssignPublicIpEnabled,
		}},
		Tags: []ecstypes.Tag{
			{Key: aws.String("shipyard:project"), Value: aws.String(projectID)},
			{Key: aws.String("shipyard:template"), Value: aws.String(template)},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("microvm: run task: %w", err)
	}
	if len(out.Failures) > 0 || len(out.Tasks) == 0 {
		return nil, fmt.Errorf("microvm: run task failed: %s", describeFailures(out.Failures))
	}
	taskARN := aws.ToString(out.Tasks[0].TaskArn)

	vm, err := f.waitRunning(ctx, taskARN)
	if err != nil {
		// Do not leave a half-started task billing.
		_ = f.stop(context.Background(), taskARN, "start failed")
		return nil, err
	}
	if err := f.waitDaemon(ctx, vm.Endpoint); err != nil {
		_ = f.stop(context.Background(), taskARN, "daemon not reachable")
		return nil, err
	}
	return vm, nil
}

func (f *Fargate) ensureAccessPoint(ctx context.Context, projectID string) (string, error) {
	token := "shipyard-" + projectID
	root := "/" + projectID
	out, err := f.efs.CreateAccessPoint(ctx, &efs.CreateAccessPointInput{
		FileSystemId: aws.String(f.cfg.FileSystemID),
		ClientToken:  aws.String(token),
		PosixUser:    &efstypes.PosixUser{Uid: aws.Int64(f.cfg.UID), Gid: aws.Int64(f.cfg.GID)},
		RootDirectory: &efstypes.RootDirectory{
			Path: aws.String(root),
			CreationInfo: &efstypes.CreationInfo{
				OwnerUid:    aws.Int64(f.cfg.UID),
				OwnerGid:    aws.Int64(f.cfg.GID),
				Permissions: aws.String("2775"),
			},
		},
		Tags: []efstypes.Tag{{Key: aws.String("shipyard:project"), Value: aws.String(projectID)}},
	})
	var id string
	if err == nil {
		id = aws.ToString(out.AccessPointId)
		if id != "" && out.LifeCycleState == efstypes.LifeCycleStateAvailable {
			return id, nil
		}
	} else {
		var existing *efstypes.AccessPointAlreadyExists
		if !errors.As(err, &existing) || aws.ToString(existing.AccessPointId) == "" {
			return "", fmt.Errorf("microvm: create EFS access point: %w", err)
		}
		id = aws.ToString(existing.AccessPointId)
	}
	if id == "" {
		return "", errors.New("microvm: create EFS access point returned no ID")
	}
	for {
		d, err := f.efs.DescribeAccessPoints(ctx, &efs.DescribeAccessPointsInput{AccessPointId: aws.String(id)})
		if err != nil {
			return "", fmt.Errorf("microvm: describe EFS access point: %w", err)
		}
		if len(d.AccessPoints) == 0 {
			return "", fmt.Errorf("microvm: EFS access point %s disappeared", id)
		}
		ap := d.AccessPoints[0]
		if aws.ToString(ap.AccessPointId) != id || aws.ToString(ap.FileSystemId) != f.cfg.FileSystemID ||
			aws.ToString(ap.ClientToken) != token || ap.RootDirectory == nil || aws.ToString(ap.RootDirectory.Path) != root ||
			ap.PosixUser == nil || aws.ToInt64(ap.PosixUser.Uid) != f.cfg.UID || aws.ToInt64(ap.PosixUser.Gid) != f.cfg.GID {
			return "", fmt.Errorf("microvm: EFS access point %s does not match the project workspace", id)
		}
		switch ap.LifeCycleState {
		case efstypes.LifeCycleStateAvailable:
			return id, nil
		case efstypes.LifeCycleStateCreating, efstypes.LifeCycleStateUpdating:
			if err := sleepCtx(ctx, f.pollInterval); err != nil {
				return "", err
			}
		default:
			return "", fmt.Errorf("microvm: EFS access point %s is %s", id, ap.LifeCycleState)
		}
	}
}

// taskDefinitionInput builds the per-project task definition. It is separate so
// tests can assert on the exact mount and isolation settings.
func (f *Fargate) taskDefinitionInput(projectID, accessPointID string) *ecs.RegisterTaskDefinitionInput {
	mountPath := path.Join(f.cfg.WorkspaceRoot, projectID)
	container := ecstypes.ContainerDefinition{
		Name:      aws.String(fargateContainer),
		Image:     aws.String(f.cfg.Image),
		Essential: aws.Bool(true),
		PortMappings: []ecstypes.PortMapping{
			{ContainerPort: aws.Int32(int32(f.cfg.DaemonPort)), Protocol: ecstypes.TransportProtocolTcp},
			{ContainerPort: aws.Int32(int32(f.cfg.HooksPort)), Protocol: ecstypes.TransportProtocolTcp},
		},
		MountPoints: []ecstypes.MountPoint{{
			SourceVolume:  aws.String(fargateVolume),
			ContainerPath: aws.String(mountPath),
			ReadOnly:      aws.Bool(false),
		}},
		Environment: []ecstypes.KeyValuePair{
			{Name: aws.String("SHIPYARD_PROJECT_ID"), Value: aws.String(projectID)},
		},
	}
	if f.cfg.LogGroup != "" {
		container.LogConfiguration = &ecstypes.LogConfiguration{
			LogDriver: ecstypes.LogDriverAwslogs,
			Options: map[string]string{
				"awslogs-group":         f.cfg.LogGroup,
				"awslogs-region":        f.cfg.Region,
				"awslogs-stream-prefix": "agent",
			},
		}
	}
	in := &ecs.RegisterTaskDefinitionInput{
		Family:                  aws.String("shipyard-agent-" + projectID),
		NetworkMode:             ecstypes.NetworkModeAwsvpc,
		RequiresCompatibilities: []ecstypes.Compatibility{ecstypes.CompatibilityFargate},
		Cpu:                     aws.String(f.cfg.CPU),
		Memory:                  aws.String(f.cfg.MemoryMiB),
		ExecutionRoleArn:        aws.String(f.cfg.ExecutionRoleARN),
		RuntimePlatform: &ecstypes.RuntimePlatform{
			OperatingSystemFamily: ecstypes.OSFamilyLinux,
			CpuArchitecture:       ecstypes.CPUArchitectureX8664,
		},
		ContainerDefinitions: []ecstypes.ContainerDefinition{container},
		Volumes: []ecstypes.Volume{{
			Name: aws.String(fargateVolume),
			EfsVolumeConfiguration: &ecstypes.EFSVolumeConfiguration{
				FileSystemId:      aws.String(f.cfg.FileSystemID),
				TransitEncryption: ecstypes.EFSTransitEncryptionEnabled,
				AuthorizationConfig: &ecstypes.EFSAuthorizationConfig{
					AccessPointId: aws.String(accessPointID),
					Iam:           ecstypes.EFSAuthorizationConfigIAMDisabled,
				},
			},
		}},
	}
	if f.cfg.TaskRoleARN != "" {
		in.TaskRoleArn = aws.String(f.cfg.TaskRoleARN)
	}
	return in
}

func (f *Fargate) registerTaskDefinition(ctx context.Context, projectID, accessPointID string) (string, error) {
	out, err := f.ecs.RegisterTaskDefinition(ctx, f.taskDefinitionInput(projectID, accessPointID))
	if err != nil {
		return "", fmt.Errorf("microvm: register task definition: %w", err)
	}
	if out.TaskDefinition == nil || out.TaskDefinition.TaskDefinitionArn == nil {
		return "", errors.New("microvm: register task definition: empty response")
	}
	return aws.ToString(out.TaskDefinition.TaskDefinitionArn), nil
}

func (f *Fargate) waitRunning(ctx context.Context, taskARN string) (*MicroVM, error) {
	for {
		vm, task, err := f.describe(ctx, taskARN)
		if err != nil {
			return nil, err
		}
		switch vm.State {
		case StateRunning:
			if vm.Endpoint != "" {
				return vm, nil
			}
		case StateTerminated:
			return nil, fmt.Errorf("microvm: task stopped before it was running: %s", stopReason(task))
		}
		if err := sleepCtx(ctx, f.pollInterval); err != nil {
			return nil, fmt.Errorf("microvm: waiting for task to run: %w", err)
		}
	}
}

func (f *Fargate) waitDaemon(ctx context.Context, endpoint string) error {
	var last error
	for {
		dctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		last = f.dial(dctx, endpoint)
		cancel()
		if last == nil {
			return nil
		}
		if err := sleepCtx(ctx, time.Second); err != nil {
			return fmt.Errorf("microvm: daemon at %s not reachable: %w (last: %v)", endpoint, err, last)
		}
	}
}

// describe returns the portable view of a task plus the raw task.
func (f *Fargate) describe(ctx context.Context, taskARN string) (*MicroVM, *ecstypes.Task, error) {
	out, err := f.ecs.DescribeTasks(ctx, &ecs.DescribeTasksInput{Cluster: aws.String(f.cfg.Cluster), Tasks: []string{taskARN}})
	if err != nil {
		var invalid *ecstypes.InvalidParameterException
		if errors.As(err, &invalid) {
			return nil, nil, fmt.Errorf("%w: %s", ErrNotFound, taskARN)
		}
		return nil, nil, fmt.Errorf("microvm: describe task: %w", err)
	}
	if len(out.Tasks) == 0 {
		return nil, nil, fmt.Errorf("%w: %s", ErrNotFound, taskARN)
	}
	task := out.Tasks[0]
	vm := &MicroVM{ID: aws.ToString(task.TaskArn), ImageID: f.cfg.Image, State: taskState(aws.ToString(task.LastStatus)), Direct: true}
	if ip := taskPrivateIP(task); ip != "" {
		vm.Endpoint = net.JoinHostPort(ip, strconv.Itoa(f.cfg.DaemonPort))
		vm.HooksAddr = "http://" + net.JoinHostPort(ip, strconv.Itoa(f.cfg.HooksPort))
	}
	return vm, &task, nil
}

func taskState(last string) State {
	switch strings.ToUpper(last) {
	case "RUNNING":
		return StateRunning
	case "PROVISIONING", "PENDING", "ACTIVATING":
		return StatePending
	default: // DEACTIVATING, STOPPING, DEPROVISIONING, STOPPED, DELETED
		return StateTerminated
	}
}

func taskPrivateIP(task ecstypes.Task) string {
	for _, att := range task.Attachments {
		if aws.ToString(att.Type) != "ElasticNetworkInterface" {
			continue
		}
		for _, kv := range att.Details {
			if aws.ToString(kv.Name) == "privateIPv4Address" {
				return aws.ToString(kv.Value)
			}
		}
	}
	return ""
}

func stopReason(task *ecstypes.Task) string {
	if task == nil {
		return "unknown"
	}
	reason := aws.ToString(task.StoppedReason)
	for _, c := range task.Containers {
		if r := aws.ToString(c.Reason); r != "" {
			reason += "; " + r
		}
	}
	if reason == "" {
		return "unknown"
	}
	return reason
}

func describeFailures(fs []ecstypes.Failure) string {
	if len(fs) == 0 {
		return "no task returned"
	}
	var parts []string
	for _, f := range fs {
		parts = append(parts, aws.ToString(f.Reason)+" "+aws.ToString(f.Detail))
	}
	return strings.Join(parts, "; ")
}

// CreateAuthToken returns no token: access is controlled by security groups.
func (f *Fargate) CreateAuthToken(context.Context, string, []int, time.Duration) (string, error) {
	return "", nil
}

// Suspend stops the task. Fargate cannot suspend; the files stay on EFS.
func (f *Fargate) Suspend(ctx context.Context, id string) error {
	return f.stop(ctx, id, "suspend requested")
}

// Resume is unsupported: start the project again, which launches a fresh task.
func (f *Fargate) Resume(context.Context, string) error {
	return fmt.Errorf("%w: Fargate tasks cannot be resumed; start the project again", ErrInvalidTransition)
}

func (f *Fargate) Terminate(ctx context.Context, id string) error {
	return f.stop(ctx, id, "terminated by Shipyard")
}

func (f *Fargate) stop(ctx context.Context, taskARN, reason string) error {
	_, err := f.ecs.StopTask(ctx, &ecs.StopTaskInput{Cluster: aws.String(f.cfg.Cluster), Task: aws.String(taskARN), Reason: aws.String(reason)})
	if err != nil {
		var invalid *ecstypes.InvalidParameterException
		if errors.As(err, &invalid) {
			return nil // already gone
		}
		return fmt.Errorf("microvm: stop task: %w", err)
	}
	return nil
}

func (f *Fargate) Get(ctx context.Context, id string) (*MicroVM, error) {
	vm, _, err := f.describe(ctx, id)
	return vm, err
}

// ReapOlderThan stops this control plane's tasks that started more than maxAge
// ago, whether or not anything still tracks them. It bounds cost after a restart.
func (f *Fargate) ReapOlderThan(ctx context.Context, maxAge time.Duration) (int, error) {
	list, err := f.ecs.ListTasks(ctx, &ecs.ListTasksInput{
		Cluster:       aws.String(f.cfg.Cluster),
		StartedBy:     aws.String(fargateStartedBy),
		DesiredStatus: ecstypes.DesiredStatusRunning,
	})
	if err != nil {
		return 0, fmt.Errorf("microvm: list tasks: %w", err)
	}
	if len(list.TaskArns) == 0 {
		return 0, nil
	}
	desc, err := f.ecs.DescribeTasks(ctx, &ecs.DescribeTasksInput{Cluster: aws.String(f.cfg.Cluster), Tasks: list.TaskArns})
	if err != nil {
		return 0, fmt.Errorf("microvm: describe tasks: %w", err)
	}
	stopped := 0
	for _, t := range desc.Tasks {
		if t.StartedAt == nil || time.Since(*t.StartedAt) <= maxAge {
			continue
		}
		if err := f.stop(ctx, aws.ToString(t.TaskArn), "maximum age reached"); err != nil {
			return stopped, err
		}
		stopped++
	}
	return stopped, nil
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

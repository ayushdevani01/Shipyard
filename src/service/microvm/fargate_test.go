package microvm

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	ecstypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"
	"github.com/aws/aws-sdk-go-v2/service/efs"
	efstypes "github.com/aws/aws-sdk-go-v2/service/efs/types"
)

type fakeECS struct {
	registered []*ecs.RegisterTaskDefinitionInput
	ran        []*ecs.RunTaskInput
	stopped    []string
	// statuses are returned by successive DescribeTasks calls (last one repeats).
	statuses []string
	ip       string
	listed   []ecstypes.Task
	runFail  []ecstypes.Failure
	calls    int
}

func (f *fakeECS) RegisterTaskDefinition(_ context.Context, in *ecs.RegisterTaskDefinitionInput, _ ...func(*ecs.Options)) (*ecs.RegisterTaskDefinitionOutput, error) {
	f.registered = append(f.registered, in)
	return &ecs.RegisterTaskDefinitionOutput{TaskDefinition: &ecstypes.TaskDefinition{TaskDefinitionArn: aws.String("arn:td/" + aws.ToString(in.Family) + ":1")}}, nil
}

func (f *fakeECS) RunTask(_ context.Context, in *ecs.RunTaskInput, _ ...func(*ecs.Options)) (*ecs.RunTaskOutput, error) {
	f.ran = append(f.ran, in)
	if len(f.runFail) > 0 {
		return &ecs.RunTaskOutput{Failures: f.runFail}, nil
	}
	return &ecs.RunTaskOutput{Tasks: []ecstypes.Task{{TaskArn: aws.String("arn:task/1")}}}, nil
}

func (f *fakeECS) DescribeTasks(_ context.Context, in *ecs.DescribeTasksInput, _ ...func(*ecs.Options)) (*ecs.DescribeTasksOutput, error) {
	if len(in.Tasks) > 1 || (len(f.listed) > 0 && in.Tasks[0] != "arn:task/1") {
		return &ecs.DescribeTasksOutput{Tasks: f.listed}, nil
	}
	i := f.calls
	if i >= len(f.statuses) {
		i = len(f.statuses) - 1
	}
	f.calls++
	task := ecstypes.Task{TaskArn: aws.String("arn:task/1"), LastStatus: aws.String(f.statuses[i]), StoppedReason: aws.String("Essential container exited")}
	if f.ip != "" && f.statuses[i] == "RUNNING" {
		task.Attachments = []ecstypes.Attachment{{
			Type:    aws.String("ElasticNetworkInterface"),
			Details: []ecstypes.KeyValuePair{{Name: aws.String("privateIPv4Address"), Value: aws.String(f.ip)}},
		}}
	}
	return &ecs.DescribeTasksOutput{Tasks: []ecstypes.Task{task}}, nil
}

func (f *fakeECS) StopTask(_ context.Context, in *ecs.StopTaskInput, _ ...func(*ecs.Options)) (*ecs.StopTaskOutput, error) {
	f.stopped = append(f.stopped, aws.ToString(in.Task))
	return &ecs.StopTaskOutput{}, nil
}

func (f *fakeECS) ListTasks(_ context.Context, _ *ecs.ListTasksInput, _ ...func(*ecs.Options)) (*ecs.ListTasksOutput, error) {
	var arns []string
	for _, t := range f.listed {
		arns = append(arns, aws.ToString(t.TaskArn))
	}
	return &ecs.ListTasksOutput{TaskArns: arns}, nil
}

type fakeEFS struct {
	deleted   []string
	created   []*efs.CreateAccessPointInput
	states    []efstypes.LifeCycleState
	polls     int
	conflict  bool
	wrongRoot bool
}

func (f *fakeEFS) DeleteAccessPoint(_ context.Context, in *efs.DeleteAccessPointInput, _ ...func(*efs.Options)) (*efs.DeleteAccessPointOutput, error) {
	f.deleted = append(f.deleted, aws.ToString(in.AccessPointId))
	return &efs.DeleteAccessPointOutput{}, nil
}

func TestStaticBuildHasNoTaskRoleAndWaitsForCompleteStop(t *testing.T) {
	e := &fakeECS{statuses: []string{"RUNNING"}, ip: "172.31.4.9"}
	f := &fakeEFS{}
	fg := testFargate(t, e, f)
	vm, err := fg.RunBuild(t.Context(), "build-1")
	if err != nil {
		t.Fatal(err)
	}
	if vm.AccessPointID != "fsap-123" || vm.Endpoint == "" {
		t.Fatal(vm)
	}
	if aws.ToString(e.registered[0].TaskRoleArn) != "" || fg.cfg.TaskRoleARN == "" {
		t.Fatal("build credentials were not isolated from project tasks")
	}
	e.calls = 0
	e.statuses = []string{"STOPPING", "STOPPED"}
	if err := fg.StopBuild(t.Context(), vm.ID, vm.AccessPointID); err != nil {
		t.Fatal(err)
	}
	if e.calls < 2 || len(f.deleted) != 1 || f.deleted[0] != "fsap-123" {
		t.Fatal("build cleanup did not wait for STOPPED before deleting its access point")
	}
}

func (f *fakeEFS) CreateAccessPoint(_ context.Context, in *efs.CreateAccessPointInput, _ ...func(*efs.Options)) (*efs.CreateAccessPointOutput, error) {
	f.created = append(f.created, in)
	if f.conflict {
		return nil, &efstypes.AccessPointAlreadyExists{AccessPointId: aws.String("fsap-123")}
	}
	state := efstypes.LifeCycleStateAvailable
	if len(f.states) > 0 {
		state = f.states[0]
	}
	return &efs.CreateAccessPointOutput{AccessPointId: aws.String("fsap-123"), LifeCycleState: state}, nil
}

func (f *fakeEFS) DescribeAccessPoints(_ context.Context, req *efs.DescribeAccessPointsInput, _ ...func(*efs.Options)) (*efs.DescribeAccessPointsOutput, error) {
	f.polls++
	in := f.created[len(f.created)-1]
	root := in.RootDirectory
	if f.wrongRoot {
		root = &efstypes.RootDirectory{Path: aws.String("/different-project")}
	}
	return &efs.DescribeAccessPointsOutput{AccessPoints: []efstypes.AccessPointDescription{{
		AccessPointId: req.AccessPointId, FileSystemId: in.FileSystemId, ClientToken: in.ClientToken,
		RootDirectory: root, PosixUser: in.PosixUser, LifeCycleState: efstypes.LifeCycleStateAvailable,
	}}}, nil
}

func TestFargateReusesOnlyMatchingAccessPoint(t *testing.T) {
	efs := &fakeEFS{conflict: true}
	fargate := testFargate(t, &fakeECS{}, efs)
	id, err := fargate.ensureAccessPoint(t.Context(), "project-a")
	if err != nil || id != "fsap-123" {
		t.Fatalf("reuse returned %q, %v", id, err)
	}
	efs.wrongRoot = true
	if id, err := fargate.ensureAccessPoint(t.Context(), "project-a"); err == nil || id != "" {
		t.Fatalf("unrelated access point returned %q, %v", id, err)
	}
}

func testFargate(t *testing.T, e *fakeECS, f *fakeEFS) *Fargate {
	t.Helper()
	fg, err := NewFargate(FargateConfig{
		Cluster: "shipyard", Image: "123.dkr.ecr/agent:1", ExecutionRoleARN: "arn:role/exec", TaskRoleARN: "arn:role/task",
		LogGroup: "/shipyard/agents", Region: "us-east-1", Subnets: []string{"subnet-a"}, SecurityGroups: []string{"sg-1"},
		FileSystemID: "fs-1", WorkspaceRoot: "/var/lib/shipyard/workspace", UID: 998, GID: 997,
	}, e, f)
	if err != nil {
		t.Fatal(err)
	}
	fg.pollInterval = time.Millisecond
	fg.dial = func(context.Context, string) error { return nil }
	return fg
}

func TestFargateRunProjectMountsOnlyThatProjectAndReturnsDirectEndpoint(t *testing.T) {
	e := &fakeECS{statuses: []string{"PROVISIONING", "PENDING", "RUNNING"}, ip: "172.31.4.9"}
	f := &fakeEFS{states: []efstypes.LifeCycleState{efstypes.LifeCycleStateCreating}}
	fg := testFargate(t, e, f)

	vm, err := fg.RunProject(context.Background(), "proj-1", "nextjs-postgres")
	if err != nil {
		t.Fatal(err)
	}
	if vm.ID != "arn:task/1" || vm.State != StateRunning || !vm.Direct {
		t.Fatalf("vm = %+v", vm)
	}
	if vm.Endpoint != "172.31.4.9:50051" || vm.HooksAddr != "http://172.31.4.9:9100" {
		t.Fatalf("endpoint %q hooks %q", vm.Endpoint, vm.HooksAddr)
	}
	if f.polls == 0 {
		t.Fatal("did not wait for the access point to become available")
	}

	// The access point confines the task to its own directory as the control-plane user.
	ap := f.created[0]
	if aws.ToString(ap.RootDirectory.Path) != "/proj-1" || aws.ToInt64(ap.PosixUser.Uid) != 998 || aws.ToInt64(ap.PosixUser.Gid) != 997 {
		t.Fatalf("access point not confined: %+v %+v", ap.RootDirectory, ap.PosixUser)
	}
	if aws.ToString(ap.ClientToken) != "shipyard-proj-1" {
		t.Fatalf("access point creation is not idempotent per project: %q", aws.ToString(ap.ClientToken))
	}

	// The task mounts that access point at the same path the control plane uses.
	td := e.registered[0]
	vol := td.Volumes[0].EfsVolumeConfiguration
	if aws.ToString(vol.AuthorizationConfig.AccessPointId) != "fsap-123" || vol.TransitEncryption != ecstypes.EFSTransitEncryptionEnabled {
		t.Fatalf("volume = %+v", vol)
	}
	mp := td.ContainerDefinitions[0].MountPoints[0]
	if aws.ToString(mp.ContainerPath) != "/var/lib/shipyard/workspace/proj-1" || aws.ToBool(mp.ReadOnly) {
		t.Fatalf("mount = %+v", mp)
	}
	if td.NetworkMode != ecstypes.NetworkModeAwsvpc || aws.ToString(td.Cpu) != "2048" || aws.ToString(td.Memory) != "4096" {
		t.Fatalf("task definition = %+v", td)
	}

	run := e.ran[0]
	if run.LaunchType != ecstypes.LaunchTypeFargate || aws.ToString(run.StartedBy) != "shipyard-api" {
		t.Fatalf("run task = %+v", run)
	}
	if len(e.stopped) != 0 {
		t.Fatalf("healthy task was stopped: %v", e.stopped)
	}
}

func TestFargateRejectsUnsafeProjectIDs(t *testing.T) {
	fg := testFargate(t, &fakeECS{statuses: []string{"RUNNING"}}, &fakeEFS{})
	for _, id := range []string{"", "../etc", "a/b", "a b", strings.Repeat("a", 101), "a;rm"} {
		if _, err := fg.RunProject(context.Background(), id, "t"); !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("id %q: err = %v", id, err)
		}
	}
}

func TestFargateStopsTaskThatDiesBeforeRunning(t *testing.T) {
	e := &fakeECS{statuses: []string{"PENDING", "STOPPED"}}
	fg := testFargate(t, e, &fakeEFS{})
	if _, err := fg.RunProject(context.Background(), "proj-2", "t"); err == nil || !strings.Contains(err.Error(), "Essential container exited") {
		t.Fatalf("err = %v", err)
	}
	if len(e.stopped) != 1 {
		t.Fatalf("a failed start must stop the task, stopped=%v", e.stopped)
	}
}

func TestFargateStopsTaskWhoseDaemonNeverAnswers(t *testing.T) {
	e := &fakeECS{statuses: []string{"RUNNING"}, ip: "10.0.0.5"}
	fg := testFargate(t, e, &fakeEFS{})
	fg.runTimeout = 50 * time.Millisecond
	fg.dial = func(context.Context, string) error { return errors.New("connection refused") }
	if _, err := fg.RunProject(context.Background(), "proj-3", "t"); err == nil {
		t.Fatal("expected an error")
	}
	if len(e.stopped) != 1 {
		t.Fatalf("unreachable task must be stopped, stopped=%v", e.stopped)
	}
}

func TestFargateReportsCapacityFailures(t *testing.T) {
	e := &fakeECS{statuses: []string{"RUNNING"}, runFail: []ecstypes.Failure{{Reason: aws.String("RESOURCE:CPU"), Detail: aws.String("quota")}}}
	fg := testFargate(t, e, &fakeEFS{})
	if _, err := fg.RunProject(context.Background(), "proj-4", "t"); err == nil || !strings.Contains(err.Error(), "RESOURCE:CPU") {
		t.Fatalf("err = %v", err)
	}
}

func TestFargateStateMappingAndUnsupportedCalls(t *testing.T) {
	for in, want := range map[string]State{
		"PROVISIONING": StatePending, "ACTIVATING": StatePending, "RUNNING": StateRunning,
		"DEACTIVATING": StateTerminated, "STOPPED": StateTerminated, "DEPROVISIONING": StateTerminated,
	} {
		if got := taskState(in); got != want {
			t.Fatalf("taskState(%s) = %s, want %s", in, got, want)
		}
	}
	fg := testFargate(t, &fakeECS{statuses: []string{"RUNNING"}}, &fakeEFS{})
	if _, err := fg.Run(context.Background(), "image"); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("Run without a project = %v", err)
	}
	if err := fg.Resume(context.Background(), "x"); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("Resume = %v", err)
	}
	if tok, err := fg.CreateAuthToken(context.Background(), "x", []int{1}, time.Hour); err != nil || tok != "" {
		t.Fatalf("token = %q, %v", tok, err)
	}
}

func TestFargateReapOlderThanStopsOnlyOldTasks(t *testing.T) {
	old, fresh := time.Now().Add(-5*time.Hour), time.Now().Add(-time.Minute)
	e := &fakeECS{statuses: []string{"RUNNING"}, listed: []ecstypes.Task{
		{TaskArn: aws.String("arn:task/old"), StartedAt: &old},
		{TaskArn: aws.String("arn:task/new"), StartedAt: &fresh},
	}}
	fg := testFargate(t, e, &fakeEFS{})
	n, err := fg.ReapOlderThan(context.Background(), 3*time.Hour)
	if err != nil || n != 1 || len(e.stopped) != 1 || e.stopped[0] != "arn:task/old" {
		t.Fatalf("reaped %d, stopped %v, err %v", n, e.stopped, err)
	}
}

func TestNewFargateValidatesConfig(t *testing.T) {
	if _, err := NewFargate(FargateConfig{}, &fakeECS{}, &fakeEFS{}); !errors.Is(err, ErrFargateNotConfigured) {
		t.Fatalf("err = %v", err)
	}
	if _, err := NewFargate(FargateConfig{
		Cluster: "c", Image: "i", ExecutionRoleARN: "r", Subnets: []string{"s"}, SecurityGroups: []string{"g"},
		FileSystemID: "fs", WorkspaceRoot: "relative/path", UID: 1, GID: 1,
	}, &fakeECS{}, &fakeEFS{}); !errors.Is(err, ErrFargateNotConfigured) {
		t.Fatalf("relative workspace root accepted: %v", err)
	}
	if _, err := NewFargate(FargateConfig{
		Cluster: "c", Image: "i", ExecutionRoleARN: "r", Subnets: []string{"s"}, SecurityGroups: []string{"g"},
		FileSystemID: "fs", WorkspaceRoot: "/w",
	}, &fakeECS{}, &fakeEFS{}); !errors.Is(err, ErrFargateNotConfigured) {
		t.Fatalf("missing uid/gid accepted: %v", err)
	}
}

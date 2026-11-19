package microvm

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/efs"
	efstypes "github.com/aws/aws-sdk-go-v2/service/efs/types"
)

func (f *Fargate) RunBuild(ctx context.Context, id string) (*BuildCompute, error) {
	isolated := *f
	isolated.cfg = f.cfg
	isolated.cfg.TaskRoleARN = ""
	accessPoint, err := isolated.ensureAccessPoint(ctx, id)
	if err != nil {
		return nil, err
	}
	vm, err := isolated.RunProject(ctx, id, "static-build")
	if err != nil {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
		defer cancel()
		_ = isolated.deleteBuildAccessPoint(cleanup, accessPoint)
		return nil, err
	}
	return &BuildCompute{ID: vm.ID, Endpoint: vm.Endpoint, AccessPointID: accessPoint}, nil
}

func (f *Fargate) StopBuild(ctx context.Context, id, accessPoint string) error {
	_, task, err := f.describe(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return f.deleteBuildAccessPoint(ctx, accessPoint)
	}
	if err != nil {
		return err
	}
	if !strings.EqualFold(aws.ToString(task.LastStatus), "STOPPED") {
		if err := f.Terminate(ctx, id); err != nil {
			return err
		}
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		_, task, err := f.describe(ctx, id)
		if errors.Is(err, ErrNotFound) {
			return f.deleteBuildAccessPoint(ctx, accessPoint)
		}
		if err != nil {
			return err
		}
		if strings.EqualFold(aws.ToString(task.LastStatus), "STOPPED") {
			return f.deleteBuildAccessPoint(ctx, accessPoint)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (f *Fargate) deleteBuildAccessPoint(ctx context.Context, id string) error {
	client, ok := f.efs.(interface {
		DeleteAccessPoint(context.Context, *efs.DeleteAccessPointInput, ...func(*efs.Options)) (*efs.DeleteAccessPointOutput, error)
	})
	if !ok {
		return fmt.Errorf("EFS client does not support build cleanup")
	}
	_, err := client.DeleteAccessPoint(ctx, &efs.DeleteAccessPointInput{AccessPointId: aws.String(id)})
	var missing *efstypes.AccessPointNotFound
	if errors.As(err, &missing) {
		return nil
	}
	return err
}

package microvm_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ayushdevani01/shipyard/src/service/microvm"
)

func TestFakeLifecycle(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fake := microvm.NewFake()

	vm, err := fake.Run(ctx, "image-nextjs")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if vm.State != microvm.StateRunning {
		t.Fatalf("after Run state = %q, want running", vm.State)
	}
	if vm.Endpoint != microvm.DefaultFakeEndpoint {
		t.Fatalf("Endpoint = %q, want %q", vm.Endpoint, microvm.DefaultFakeEndpoint)
	}

	got, err := fake.Get(ctx, vm.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.ImageID != "image-nextjs" {
		t.Fatalf("ImageID = %q, want image-nextjs", got.ImageID)
	}

	if err := fake.Suspend(ctx, vm.ID); err != nil {
		t.Fatalf("Suspend: %v", err)
	}
	got, err = fake.Get(ctx, vm.ID)
	if err != nil {
		t.Fatalf("Get after suspend: %v", err)
	}
	if got.State != microvm.StateSuspended {
		t.Fatalf("after Suspend state = %q, want suspended", got.State)
	}

	if err := fake.Resume(ctx, vm.ID); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	got, err = fake.Get(ctx, vm.ID)
	if err != nil {
		t.Fatalf("Get after resume: %v", err)
	}
	if got.State != microvm.StateRunning {
		t.Fatalf("after Resume state = %q, want running", got.State)
	}

	if err := fake.Terminate(ctx, vm.ID); err != nil {
		t.Fatalf("Terminate: %v", err)
	}
	got, err = fake.Get(ctx, vm.ID)
	if err != nil {
		t.Fatalf("Get after terminate: %v", err)
	}
	if got.State != microvm.StateTerminated {
		t.Fatalf("after Terminate state = %q, want terminated", got.State)
	}
}

func TestFakeNotFound(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fake := microvm.NewFake()
	missing := "missing-vm-id"

	if _, err := fake.Get(ctx, missing); !errors.Is(err, microvm.ErrNotFound) {
		t.Fatalf("Get: got %v, want ErrNotFound", err)
	}
	if err := fake.Suspend(ctx, missing); !errors.Is(err, microvm.ErrNotFound) {
		t.Fatalf("Suspend: got %v, want ErrNotFound", err)
	}
	if err := fake.Resume(ctx, missing); !errors.Is(err, microvm.ErrNotFound) {
		t.Fatalf("Resume: got %v, want ErrNotFound", err)
	}
	if err := fake.Terminate(ctx, missing); !errors.Is(err, microvm.ErrNotFound) {
		t.Fatalf("Terminate: got %v, want ErrNotFound", err)
	}
}

func TestFakeInvalidTransitions(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fake := microvm.NewFake()

	vm, err := fake.Run(ctx, "image")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if err := fake.Resume(ctx, vm.ID); !errors.Is(err, microvm.ErrInvalidTransition) {
		t.Fatalf("Resume from running: got %v, want ErrInvalidTransition", err)
	}

	if err := fake.Suspend(ctx, vm.ID); err != nil {
		t.Fatalf("Suspend: %v", err)
	}
	if err := fake.Suspend(ctx, vm.ID); !errors.Is(err, microvm.ErrInvalidTransition) {
		t.Fatalf("Suspend from suspended: got %v, want ErrInvalidTransition", err)
	}

	if err := fake.Terminate(ctx, vm.ID); err != nil {
		t.Fatalf("Terminate from suspended: %v", err)
	}
	if err := fake.Suspend(ctx, vm.ID); !errors.Is(err, microvm.ErrInvalidTransition) {
		t.Fatalf("Suspend from terminated: got %v, want ErrInvalidTransition", err)
	}
	if err := fake.Resume(ctx, vm.ID); !errors.Is(err, microvm.ErrInvalidTransition) {
		t.Fatalf("Resume from terminated: got %v, want ErrInvalidTransition", err)
	}
	if err := fake.Terminate(ctx, vm.ID); !errors.Is(err, microvm.ErrInvalidTransition) {
		t.Fatalf("Terminate from terminated: got %v, want ErrInvalidTransition", err)
	}
}

func TestFakeCreateAuthToken(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fake := microvm.NewFake()

	vm, err := fake.Run(ctx, "image")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	before := time.Now()
	token, err := fake.CreateAuthToken(ctx, vm.ID, []int{8080, 3000}, time.Hour)
	if err != nil {
		t.Fatalf("CreateAuthToken: %v", err)
	}
	if !strings.HasPrefix(token, "fake-jwe-") {
		t.Fatalf("token = %q, want fake-jwe- prefix", token)
	}

	got, err := fake.Get(ctx, vm.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	ports := microvm.IntsFromPortSpecs(got.AllowedPorts)
	if len(ports) != 2 || ports[0] != 8080 || ports[1] != 3000 {
		t.Fatalf("AllowedPorts = %v, want [8080 3000]", ports)
	}
	if got.LastAuthToken != token {
		t.Fatalf("LastAuthToken = %q, want %q", got.LastAuthToken, token)
	}
	if got.TokenExpiresAt.Before(before.Add(microvm.MaxTokenTTL - time.Second)) {
		t.Fatalf("TokenExpiresAt = %v, want ~60m from mint (AWS max)", got.TokenExpiresAt)
	}
	if got.TokenExpiresAt.After(before.Add(microvm.MaxTokenTTL + time.Minute)) {
		t.Fatalf("TokenExpiresAt = %v, exceeds AWS max TTL cap", got.TokenExpiresAt)
	}

	if _, err := fake.CreateAuthToken(ctx, "missing-id", []int{8080}, time.Minute); !errors.Is(err, microvm.ErrNotFound) {
		t.Fatalf("CreateAuthToken missing id: got %v, want ErrNotFound", err)
	}
}

func TestFakeCreateAuthTokenTerminated(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fake := microvm.NewFake()

	vm, err := fake.Run(ctx, "image")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if err := fake.Terminate(ctx, vm.ID); err != nil {
		t.Fatalf("Terminate: %v", err)
	}

	_, err = fake.CreateAuthToken(ctx, vm.ID, []int{8080}, time.Minute)
	if !errors.Is(err, microvm.ErrInvalidTransition) {
		t.Fatalf("CreateAuthToken on terminated: got %v, want ErrInvalidTransition", err)
	}
}

func TestFakeCreateAuthTokenValidation(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fake := microvm.NewFake()
	vm, err := fake.Run(ctx, "image")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	_, err = fake.CreateAuthToken(ctx, vm.ID, nil, time.Minute)
	if !errors.Is(err, microvm.ErrInvalidArgument) {
		t.Fatalf("empty ports: got %v, want ErrInvalidArgument", err)
	}

	_, err = fake.CreateAuthToken(ctx, vm.ID, []int{0}, time.Minute)
	if !errors.Is(err, microvm.ErrInvalidArgument) {
		t.Fatalf("invalid port: got %v, want ErrInvalidArgument", err)
	}
}

func TestFakeCustomEndpoint(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fake := microvm.NewFakeWithEndpoint("127.0.0.1:50051")

	vm, err := fake.Run(ctx, "image")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if vm.Endpoint != "127.0.0.1:50051" {
		t.Fatalf("Endpoint = %q, want 127.0.0.1:50051", vm.Endpoint)
	}
}

func TestAuthTokenHeaderConstant(t *testing.T) {
	t.Parallel()

	if microvm.AuthTokenHeader != "X-aws-proxy-auth" {
		t.Fatalf("AuthTokenHeader = %q, want X-aws-proxy-auth", microvm.AuthTokenHeader)
	}
}

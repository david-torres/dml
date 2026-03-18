package launch_test

import (
	"context"
	"errors"
	"testing"

	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/launch"
	"github.com/david-torres/dml/internal/platform/common"
)

func TestExecutorRunsPlanWithEnvironmentAndDir(t *testing.T) {
	t.Parallel()

	runner := &fakeRunner{result: common.CommandResult{ExitCode: 0}}
	executor := launch.NewExecutor(runner)
	result, err := executor.Execute(context.Background(), domain.LaunchPlan{
		Command:     []string{"/steam/Proton/proton", "run", "/games/XCOM2.exe"},
		Environment: map[string]string{"STEAM_COMPAT_DATA_PATH": "/compatdata/268500"},
		WorkingDir:  "/games/XCOM 2",
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if runner.spec.Path != "/steam/Proton/proton" {
		t.Fatalf("unexpected command path %#v", runner.spec)
	}
	if runner.spec.Dir != "/games/XCOM 2" {
		t.Fatalf("unexpected workdir %#v", runner.spec)
	}
	if got := runner.spec.Env["STEAM_COMPAT_DATA_PATH"]; got != "/compatdata/268500" {
		t.Fatalf("unexpected env %#v", runner.spec.Env)
	}
	if result.ExitCode != 0 {
		t.Fatalf("unexpected exit code %d", result.ExitCode)
	}
}

func TestExecutorReturnsRunnerError(t *testing.T) {
	t.Parallel()

	runner := &fakeRunner{result: common.CommandResult{ExitCode: 23}, err: errors.New("boom")}
	executor := launch.NewExecutor(runner)
	result, err := executor.Execute(context.Background(), domain.LaunchPlan{
		Command: []string{"/games/XCOM2"},
	})
	if err == nil {
		t.Fatal("expected runner error")
	}
	if result.ExitCode != 23 {
		t.Fatalf("unexpected exit code %d", result.ExitCode)
	}
}

type fakeRunner struct {
	spec   common.CommandSpec
	result common.CommandResult
	err    error
}

func (r *fakeRunner) Run(_ context.Context, spec common.CommandSpec) (common.CommandResult, error) {
	r.spec = spec
	return r.result, r.err
}

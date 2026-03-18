package launch

import (
	"context"
	"errors"
	"time"

	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/platform/common"
)

type Executor struct {
	runner common.CommandRunner
	now    func() time.Time
}

func NewExecutor(runner common.CommandRunner) Executor {
	return Executor{
		runner: runner,
		now:    time.Now,
	}
}

func (e Executor) Execute(ctx context.Context, plan domain.LaunchPlan) (domain.LaunchExecutionResult, error) {
	if e.runner == nil {
		return domain.LaunchExecutionResult{}, errors.New("command runner is not configured")
	}
	if len(plan.Command) == 0 {
		return domain.LaunchExecutionResult{}, errors.New("launch plan command is empty")
	}

	startedAt := e.now().UTC()
	result, err := e.runner.Run(ctx, common.CommandSpec{
		Path: plan.Command[0],
		Args: append([]string(nil), plan.Command[1:]...),
		Dir:  plan.WorkingDir,
		Env:  plan.Environment,
	})
	finishedAt := e.now().UTC()

	return domain.LaunchExecutionResult{
		Plan:       plan,
		ExitCode:   result.ExitCode,
		StartedAt:  startedAt,
		FinishedAt: finishedAt,
	}, err
}

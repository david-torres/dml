package common

import (
	"context"
	"os"
	"os/exec"
)

type CommandSpec struct {
	Path string
	Args []string
	Dir  string
	Env  map[string]string
}

type CommandResult struct {
	ExitCode int
}

type CommandRunner interface {
	Run(context.Context, CommandSpec) (CommandResult, error)
}

type OSCommandRunner struct{}

func (OSCommandRunner) Run(ctx context.Context, spec CommandSpec) (CommandResult, error) {
	cmd := exec.CommandContext(ctx, spec.Path, spec.Args...)
	cmd.Dir = spec.Dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	cmd.Env = mergedEnv(spec.Env)

	err := cmd.Run()
	exitCode := 0
	if cmd.ProcessState != nil {
		exitCode = cmd.ProcessState.ExitCode()
	}
	if err != nil {
		return CommandResult{ExitCode: exitCode}, err
	}
	return CommandResult{ExitCode: exitCode}, nil
}

func mergedEnv(overrides map[string]string) []string {
	env := os.Environ()
	for key, value := range overrides {
		env = append(env, key+"="+value)
	}
	return env
}

package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/jamessawle/sbxflow/internal/domain/configuration"
	sandboxport "github.com/jamessawle/sbxflow/internal/ports/sandbox"
)

// ErrValidationFailed identifies a lifecycle request stopped by repository
// validation.
var ErrValidationFailed = errors.New("configuration validation failed")

// ErrRecreationCancelled identifies a running-sandbox recreation that was not
// explicitly approved.
var ErrRecreationCancelled = errors.New("running sandbox recreation cancelled")

// ErrForceRequiresRecreate identifies an invalid forced ordinary-up request.
var ErrForceRequiresRecreate = errors.New("force requires recreation")

// ValidationReport is the validated domain state returned by up.
type ValidationReport = configuration.Validation

// Validator runs the complete repository validation pipeline.
type Validator interface {
	Run(ctx context.Context, start string) configuration.Validation
}

// Streams are attached to the interactive Docker agent process.
type Streams struct {
	In  io.Reader
	Out io.Writer
	Err io.Writer
}

// UpOptions selects optional behavior for the up lifecycle.
type UpOptions struct {
	Recreate  bool
	Force     bool
	Confirmer RecreationConfirmer
}

// RecreationConfirmer obtains explicit approval before a running sandbox is
// permanently replaced.
type RecreationConfirmer interface {
	ConfirmRunningSandboxRecreation(name string, streams Streams) (bool, error)
}

// UpSandbox is the exact set of Docker Sandbox capabilities used by up.
type UpSandbox interface {
	sandboxport.StateInspector
	sandboxport.Creator
	sandboxport.Remover
	sandboxport.Runner
	sandboxport.CommandExecutor
	sandboxport.NetworkAllower
}

// UpRunner validates, inspects, and enters the declared sandbox.
type UpRunner struct {
	Validation Validator
	Sandboxes  UpSandbox
}

// AttachedProcessError identifies a failure already rendered by the attached
// Docker process on the CLI error stream.
type AttachedProcessError struct {
	Err error
}

func (e AttachedProcessError) Error() string { return e.Err.Error() }
func (e AttachedProcessError) Unwrap() error { return e.Err }

// attachedProcessError marks a Docker operation failure as already rendered,
// unless the adapter reports that no Docker process rendered it.
func attachedProcessError(err error) error {
	var unrendered sandboxport.UnrenderedError
	if errors.As(err, &unrendered) {
		return err
	}
	return AttachedProcessError{Err: err}
}

// Run validates the repository, chooses the creation or existing-sandbox
// invocation, and remains attached until Docker exits.
func (r UpRunner) Run(ctx context.Context, start string, options UpOptions, streams Streams) (ValidationReport, error) {
	if options.Force && !options.Recreate {
		return ValidationReport{}, ErrForceRequiresRecreate
	}
	report := r.Validation.Run(ctx, start)
	if streams.Err != nil {
		if report.Valid() {
			_, _ = fmt.Fprintf(streams.Err, "Configuration valid: %s\n", report.Declaration)
		}
		for _, warning := range report.Warnings {
			_, _ = fmt.Fprintf(streams.Err, "Warning: %s\n", warning)
		}
	}
	if !report.Valid() {
		return report, ErrValidationFailed
	}

	plan, err := NewPlan(report)
	if err != nil {
		return report, err
	}
	state, err := r.Sandboxes.Inspect(ctx, plan.Environment.Name)
	if err != nil {
		return report, err
	}
	exists := state != sandboxport.StateAbsent
	if state == sandboxport.StateRunning && options.Recreate && !options.Force {
		if options.Confirmer == nil {
			return report, fmt.Errorf("confirm recreation of running sandbox %q: confirmation is unavailable", plan.Environment.Name)
		}
		approved, confirmErr := options.Confirmer.ConfirmRunningSandboxRecreation(plan.Environment.Name, streams)
		if confirmErr != nil {
			return report, fmt.Errorf("confirm recreation of running sandbox %q: %w", plan.Environment.Name, confirmErr)
		}
		if !approved {
			return report, fmt.Errorf("%w: sandbox %q was not removed", ErrRecreationCancelled, plan.Environment.Name)
		}
	}
	if exists && options.Recreate {
		err = removeSandbox(ctx, r.Sandboxes, plan.Environment.Name, plan.Environment.Workspace, true, streams)
		if err != nil {
			return report, err
		}
		exists = false
	}
	if !exists {
		if err = r.create(ctx, plan, streams); err != nil {
			return report, err
		}
	}
	err = r.Sandboxes.RunSandbox(ctx, sandboxport.RunRequest{Environment: plan.Environment}, sandboxport.Streams{
		In: streams.In, Out: streams.Out, Err: streams.Err,
	})
	if err != nil {
		return report, attachedProcessError(err)
	}
	return report, nil
}

// create provisions the missing sandbox and then scopes its declared network
// resources to it. Docker Sandboxes accepts a sandbox-scoped rule only for a
// sandbox that already exists, so creation and attachment are separate
// invocations with the rule applied in between, before the agent starts. A rule
// that cannot be applied removes the new sandbox again so that up neither
// creates nor enters a sandbox without its declared network access.
func (r UpRunner) create(ctx context.Context, plan Plan, streams Streams) error {
	err := r.Sandboxes.CreateSandbox(ctx, sandboxport.CreateRequest{Environment: plan.Environment}, sandboxport.Streams{
		In: streams.In, Out: streams.Out, Err: streams.Err,
	})
	if err != nil {
		return attachedProcessError(err)
	}
	if len(plan.AllowedHosts) != 0 {
		err = r.Sandboxes.AllowNetwork(ctx, sandboxport.NetworkAllowRequest{Name: plan.Environment.Name, Resources: plan.AllowedHosts})
		if err != nil {
			return r.rollbackCreation(ctx, plan, streams, err)
		}
	}
	for index, command := range plan.Initialize {
		err = r.Sandboxes.ExecuteCommand(ctx, sandboxport.CommandRequest{Environment: plan.Environment, Command: command}, sandboxport.Streams{Out: streams.Out, Err: streams.Err})
		if err != nil {
			initializationErr := fmt.Errorf("initialize command %d %q: %w", index+1, command, err)
			return r.rollbackCreation(ctx, plan, streams, initializationErr)
		}
	}
	return nil
}

func (r UpRunner) rollbackCreation(ctx context.Context, plan Plan, streams Streams, primary error) error {
	// Cancellation stops the active initialization command but must not prevent
	// cleanup of the incomplete sandbox it created.
	cleanupContext := context.WithoutCancel(ctx)
	if rollback := removeSandbox(cleanupContext, r.Sandboxes, plan.Environment.Name, plan.Environment.Workspace, true, streams); rollback != nil {
		return fmt.Errorf("%w; the created sandbox %q could not be removed again: %v", primary, plan.Environment.Name, rollback)
	}
	return primary
}

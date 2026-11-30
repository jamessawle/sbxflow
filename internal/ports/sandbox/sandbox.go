// Package sandbox defines narrow ports for Docker Sandboxes capabilities.
package sandbox

import (
	"context"
	"io"
)

// Output preserves the observable result of one captured invocation.
type Output struct {
	Stdout   []byte
	Stderr   []byte
	ExitCode int
	Err      error
}

// Streams are attached directly to an interactive sandbox process.
type Streams struct {
	In  io.Reader
	Out io.Writer
	Err io.Writer
}

// Environment is a backend-neutral sandbox definition shared by lifecycle
// operations that may need to resolve its selected kits.
type Environment struct {
	Name  string
	Agent string
	// AgentKit is the kit reference that supplies the agent when Agent is not
	// a built-in agent name.
	AgentKit       string
	Workspace      string
	WorkspaceMode  WorkspaceMode
	Kits           []string
	AllowedSources []string
	AllowLocalKits bool
}

// WorkspaceMode selects the backend-neutral workspace behavior at creation.
type WorkspaceMode string

const (
	WorkspaceModeDirect WorkspaceMode = "direct"
	WorkspaceModeClone  WorkspaceMode = "clone"
)

// CreateRequest contains the environment to create without attaching to its
// agent session.
type CreateRequest struct {
	Environment Environment
}

// RunRequest contains the inputs needed to enter an existing sandbox.
type RunRequest struct {
	Environment Environment
}

// CommandRequest executes one literal command vector inside a sandbox workspace.
type CommandRequest struct {
	Environment Environment
	Command     []string
}

// UnrenderedError reports a failure that no attached Docker Sandboxes process
// has shown to the user, such as one that happened before sbx was invoked.
type UnrenderedError struct {
	Err error
}

func (e UnrenderedError) Error() string { return e.Err.Error() }
func (e UnrenderedError) Unwrap() error { return e.Err }

// RemoveRequest contains the safeguards and streams for sandbox removal.
// Workspace is the project directory whose environment identifies the sandbox.
type RemoveRequest struct {
	Name      string
	Workspace string
	Force     bool
	Streams   Streams
}

// NetworkAllowRequest adds ordered resources to one sandbox-scoped local rule.
type NetworkAllowRequest struct {
	Name      string
	Resources []string
}

// State is the normalized lifecycle state of an exact sandbox name.
type State string

const (
	StateAbsent  State = "absent"
	StateStopped State = "stopped"
	StateRunning State = "running"
)

// KitValidator validates canonical local-kit paths.
type KitValidator interface {
	ValidateKits(ctx context.Context, paths []string) ([]Output, error)
}

// Inspector exposes read-only system diagnostic operations.
type Inspector interface {
	Locate() (string, error)
	Version(context.Context, string) Output
	Diagnose(context.Context, string) Output
	GetKitAllowedSources(context.Context, string) Output
}

// ExistenceChecker checks whether an exact sandbox exists.
type ExistenceChecker interface {
	Exists(ctx context.Context, name string) (bool, error)
}

// StateInspector inspects the lifecycle state of an exact sandbox name.
type StateInspector interface {
	Inspect(ctx context.Context, name string) (State, error)
}

// Creator creates a sandbox without attaching to its agent session, so that
// sandbox-scoped policy can be applied before the agent starts.
type Creator interface {
	CreateSandbox(ctx context.Context, request CreateRequest, streams Streams) error
}

// Runner enters an existing sandbox.
type Runner interface {
	RunSandbox(ctx context.Context, request RunRequest, streams Streams) error
}

// CommandExecutor executes a non-interactive command with attached output.
type CommandExecutor interface {
	ExecuteCommand(ctx context.Context, request CommandRequest, streams Streams) error
}

// Stopper stops a sandbox without removing it.
type Stopper interface {
	StopSandbox(ctx context.Context, name string, streams Streams) error
}

// Remover permanently removes a sandbox.
type Remover interface {
	RemoveSandbox(ctx context.Context, request RemoveRequest) error
}

// NetworkAllower scopes local network allow resources to one sandbox. The
// sandbox must already exist before resources can be scoped to it. Removal is
// not a port capability: Docker Sandboxes discards a sandbox-scoped policy
// along with the environment that owns it.
type NetworkAllower interface {
	AllowNetwork(context.Context, NetworkAllowRequest) error
}

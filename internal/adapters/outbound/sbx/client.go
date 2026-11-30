// Package sbx adapts Docker Sandboxes subprocesses to sbxflow workflows.
package sbx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	sandboxport "github.com/jamessawle/sbxflow/internal/ports/sandbox"
)

const (
	allowedSourcesEnvironment = "DOCKER_SANDBOXES_KIT_ALLOWED_SOURCES"
	allowLocalEnvironment     = "DOCKER_SANDBOXES_KIT_ALLOW_LOCAL"
)

type Streams = sandboxport.Streams

// Client invokes Docker Sandboxes through injected captured and interactive
// process runners.
type Client struct {
	Commands    Runner
	Interactive InteractiveRunner
	// StateDirectory holds the per-project environment records. When empty,
	// it is the sbxflow/environments directory in the user's configuration
	// directory.
	StateDirectory string
}

var (
	_ sandboxport.KitValidator     = Client{}
	_ sandboxport.Inspector        = Client{}
	_ sandboxport.ExistenceChecker = Client{}
	_ sandboxport.StateInspector   = Client{}
	_ sandboxport.Creator          = Client{}
	_ sandboxport.Runner           = Client{}
	_ sandboxport.CommandExecutor  = Client{}
	_ sandboxport.Stopper          = Client{}
	_ sandboxport.Remover          = Client{}
	_ sandboxport.NetworkAllower   = Client{}
)

// NewClient constructs a production client with the supplied timeout for
// captured inspection commands. Interactive commands have no client timeout.
func NewClient(timeout time.Duration) Client {
	return Client{
		Commands:    ExecRunner{Timeout: timeout},
		Interactive: InteractiveExecRunner{},
	}
}

type CreateRequest = sandboxport.CreateRequest
type RunRequest = sandboxport.RunRequest
type CommandRequest = sandboxport.CommandRequest
type RemoveRequest = sandboxport.RemoveRequest
type NetworkAllowRequest = sandboxport.NetworkAllowRequest

// AllowNetwork adds ordered resources to a local rule scoped to one sandbox.
// Docker Sandboxes takes the resources as one comma-separated argument and
// requires the sandbox to already exist.
func (c Client) AllowNetwork(ctx context.Context, request NetworkAllowRequest) error {
	if len(request.Resources) == 0 {
		return nil
	}
	executable, err := c.Commands.LookPath("sbx")
	if err != nil {
		return fmt.Errorf("locate sbx for sandbox network allow: %w", err)
	}
	output := c.Commands.Run(ctx, executable, noInput, "policy", "allow", "network", "--sandbox", request.Name, strings.Join(request.Resources, ","))
	return capturedError(output, "allow network resources for Docker Sandbox %q", request.Name)
}

// capturedError formats a command error with the operation context and available diagnostics.
func capturedError(output sandboxport.Output, operation string, values ...any) error {
	if output.Err == nil {
		return nil
	}
	prefix := fmt.Sprintf(operation, values...)
	diagnostics := strings.TrimSpace(strings.Join(nonempty(string(output.Stderr), string(output.Stdout)), ": "))
	if diagnostics != "" {
		return fmt.Errorf("%s: %s: %w", prefix, diagnostics, output.Err)
	}
	return fmt.Errorf("%s: %w", prefix, output.Err)
}

// ValidateKits validates local kit paths sequentially. Validation is offline:
// it needs neither the Docker Sandboxes daemon nor a sign-in, and it does not
// apply persistent kit policy, which sbxflow derives per invocation instead.
func (c Client) ValidateKits(ctx context.Context, paths []string) ([]sandboxport.Output, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	executable, err := c.Commands.LookPath("sbx")
	if err != nil {
		return nil, err
	}
	outputs := make([]sandboxport.Output, 0, len(paths))
	for _, path := range paths {
		outputs = append(outputs, c.Commands.Run(ctx, executable, noInput, "kit", "validate", "--offline", path))
	}
	return outputs, nil
}

// Exists reports whether the exact sandbox name exists.
func (c Client) Exists(ctx context.Context, name string) (bool, error) {
	executable, err := c.Commands.LookPath("sbx")
	if err != nil {
		return false, fmt.Errorf("locate sbx for sandbox lookup: %w", err)
	}
	output := c.Commands.Run(ctx, executable, noInput, "ls", "--quiet")
	if output.Err != nil {
		diagnostics := strings.TrimSpace(strings.Join(nonempty(string(output.Stderr), string(output.Stdout)), ": "))
		if diagnostics != "" {
			return false, fmt.Errorf("list Docker Sandboxes with `sbx ls --quiet`: %s: %w", diagnostics, output.Err)
		}
		return false, fmt.Errorf("list Docker Sandboxes with `sbx ls --quiet`: %w", output.Err)
	}
	for _, existing := range strings.Split(string(output.Stdout), "\n") {
		if strings.TrimSpace(existing) != "" && existing == name {
			return true, nil
		}
	}
	return false, nil
}

// Inspect reports the normalized lifecycle state of an exact sandbox name from
// Docker's machine-readable listing.
func (c Client) Inspect(ctx context.Context, name string) (sandboxport.State, error) {
	executable, err := c.Commands.LookPath("sbx")
	if err != nil {
		return "", fmt.Errorf("locate sbx for sandbox state inspection: %w", err)
	}
	output := c.Commands.Run(ctx, executable, noInput, "ls", "--json")
	if output.Err != nil {
		diagnostics := strings.TrimSpace(strings.Join(nonempty(string(output.Stderr), string(output.Stdout)), ": "))
		if diagnostics != "" {
			return "", fmt.Errorf("inspect Docker Sandboxes with `sbx ls --json`: %s: %w", diagnostics, output.Err)
		}
		return "", fmt.Errorf("inspect Docker Sandboxes with `sbx ls --json`: %w", output.Err)
	}
	listing, err := decodeSandboxListing(output.Stdout)
	if err != nil {
		return "", fmt.Errorf("decode Docker Sandbox state from `sbx ls --json`: %w", err)
	}
	state := sandboxport.StateAbsent
	matches := 0
	// A Go client may encode an empty listing as null.
	var candidates []sandboxListingEntry
	if listing.Sandboxes != nil {
		candidates = *listing.Sandboxes
	}
	for _, candidate := range candidates {
		if candidate.Name != name {
			continue
		}
		matches++
		switch strings.ToLower(candidate.Status) {
		case string(sandboxport.StateRunning):
			state = sandboxport.StateRunning
		case string(sandboxport.StateStopped):
			state = sandboxport.StateStopped
		default:
			return "", fmt.Errorf("inspect Docker Sandbox %q: unrecognized lifecycle state %q", name, candidate.Status)
		}
	}
	if matches > 1 {
		return "", fmt.Errorf("inspect Docker Sandbox %q: machine-readable listing contained %d exact-name matches", name, matches)
	}
	return state, nil
}

// CreateSandbox provisions a sandbox without attaching to its agent, so a
// caller can scope policy to the new sandbox before entering it.
func (c Client) CreateSandbox(ctx context.Context, request CreateRequest, streams Streams) error {
	return c.runEnvironmentCommand(ctx, "sandbox creation", request.Environment, writeRecord,
		func(path string) []string { return []string{"env", "create", path} },
		InteractiveInvocation{Stdin: streams.In, Stdout: streams.Out, Stderr: streams.Err},
	)
}

// RunSandbox enters an existing sandbox and remains attached until sbx exits.
func (c Client) RunSandbox(ctx context.Context, request RunRequest, streams Streams) error {
	return c.runEnvironmentCommand(ctx, "sandbox execution", request.Environment, reuseRecord,
		func(path string) []string { return []string{"env", "run", path} },
		InteractiveInvocation{Stdin: streams.In, Stdout: streams.Out, Stderr: streams.Err},
	)
}

// ExecuteCommand runs a literal argument vector in the sandbox workspace. It
// deliberately leaves stdin detached while forwarding stdout and stderr.
func (c Client) ExecuteCommand(ctx context.Context, request CommandRequest, streams Streams) error {
	return c.runEnvironmentCommand(ctx, "sandbox command execution", request.Environment, reuseRecord,
		func(path string) []string {
			return append([]string{noInput, "env", "exec", path, "--"}, request.Command...)
		},
		InteractiveInvocation{Stdout: streams.Out, Stderr: streams.Err},
	)
}

// recordUse selects whether an environment command replaces the project's
// record or reuses the one that describes the existing sandbox.
type recordUse bool

const (
	writeRecord recordUse = false
	reuseRecord recordUse = true
)

// runEnvironmentCommand runs one `sbx env` subcommand against the project's
// stable record under the kit trust variables. Creation writes the record
// from the current environment. Commands for an existing sandbox reuse its
// record, so the sandbox is neither reconciled nor described by a document
// that Docker Sandboxes would no longer match on removal. When no record exists
// they write one, which resolves an agent kit once. The purpose names the
// operation in the lookup failure.
func (c Client) runEnvironmentCommand(
	ctx context.Context,
	purpose string,
	environment sandboxport.Environment,
	use recordUse,
	arguments func(path string) []string,
	invocation InteractiveInvocation,
) error {
	executable, err := c.Commands.LookPath("sbx")
	if err != nil {
		return sandboxport.UnrenderedError{Err: fmt.Errorf("locate sbx for %s: %w", purpose, err)}
	}
	trust, err := kitTrustEnvironment(environment.AllowedSources, environment.AllowLocalKits)
	if err != nil {
		return sandboxport.UnrenderedError{Err: err}
	}
	record, err := c.environmentRecord(ctx, executable, trust, environment, use)
	if err != nil {
		return sandboxport.UnrenderedError{Err: err}
	}
	invocation.Executable = executable
	invocation.Args = arguments(record.path)
	invocation.Environment = trust
	return c.Interactive.Run(ctx, invocation)
}

// environmentRecord returns the record for an environment command, writing it
// unless the command reuses an existing record for the same sandbox. Writing
// resolves an agent kit to the name that the environment's agent field needs.
func (c Client) environmentRecord(
	ctx context.Context,
	executable string,
	trust map[string]string,
	environment sandboxport.Environment,
	use recordUse,
) (environmentRecord, error) {
	if use == reuseRecord {
		record, err := c.readRecord(environment.Name, environment.Workspace)
		if err == nil {
			return record, nil
		}
		if !errors.Is(err, errNoRecord) {
			return environmentRecord{}, err
		}
	}
	if environment.AgentKit != "" {
		name, err := c.agentKitName(ctx, executable, trust, environment.AgentKit)
		if err != nil {
			return environmentRecord{}, err
		}
		environment.Agent = name
	}
	return c.writeRecord(environment)
}

// agentKitName returns the name of the sandbox kit that supplies the agent.
// An sbx 0.54 environment file lists such a kit under kits and names it in
// its agent field; sbx rejects a kit reference in the agent field itself.
func (c Client) agentKitName(ctx context.Context, executable string, trust map[string]string, reference string) (string, error) {
	var stdout, stderr bytes.Buffer
	err := c.Interactive.Run(ctx, InteractiveInvocation{
		Executable:  executable,
		Args:        []string{noInput, "kit", "inspect", reference, "--format", "json"},
		Environment: trust,
		Stdout:      &stdout,
		Stderr:      &stderr,
	})
	if err != nil {
		return "", capturedError(sandboxport.Output{Stdout: stdout.Bytes(), Stderr: stderr.Bytes(), Err: err}, "inspect sandbox.agent kit %q", reference)
	}
	var kit struct {
		Kind string `json:"kind"`
		Name string `json:"name"`
	}
	if err := json.NewDecoder(&stdout).Decode(&kit); err != nil {
		return "", fmt.Errorf("decode sandbox.agent kit %q from `sbx kit inspect`: %w", reference, err)
	}
	if kit.Kind != "sandbox" || kit.Name == "" {
		return "", fmt.Errorf("sandbox.agent kit %q is a %q kit named %q; it must be a named sandbox kit that supplies an agent", reference, kit.Kind, kit.Name)
	}
	return kit.Name, nil
}

// kitTrustEnvironment builds environment variables that configure trusted Docker kit sources and local-kit access.
// It returns an error if the allowed sources cannot be encoded.
func kitTrustEnvironment(allowedSources []string, allowLocalKits bool) (map[string]string, error) {
	encoded, err := json.Marshal(allowedSources)
	if err != nil {
		return nil, fmt.Errorf("encode Docker kit source trust: %w", err)
	}
	return map[string]string{
		allowedSourcesEnvironment: string(encoded),
		allowLocalEnvironment:     strconv.FormatBool(allowLocalKits),
	}, nil
}

// StopSandbox stops a sandbox with its output attached to the supplied streams.
func (c Client) StopSandbox(ctx context.Context, name string, streams Streams) error {
	executable, err := c.Commands.LookPath("sbx")
	if err != nil {
		return fmt.Errorf("locate sbx for sandbox stop: %w", err)
	}
	return c.Interactive.Run(ctx, InteractiveInvocation{
		Executable: executable,
		Args:       []string{noInput, "stop", name},
		Stdout:     streams.Out,
		Stderr:     streams.Err,
	})
}

// RemoveSandbox removes a sandbox with Docker's confirmation safeguards unless
// force is requested. It uses the project's environment record, because
// Docker Sandboxes removes only the sandbox that a document describes by name,
// agent, and workspace, and deletes the record once removal succeeds.
func (c Client) RemoveSandbox(ctx context.Context, request RemoveRequest) error {
	executable, err := c.Commands.LookPath("sbx")
	if err != nil {
		return sandboxport.UnrenderedError{Err: fmt.Errorf("locate sbx for sandbox removal: %w", err)}
	}
	record, err := c.readRecord(request.Name, request.Workspace)
	if err != nil {
		return sandboxport.UnrenderedError{Err: err}
	}
	args := []string{"env", "rm", record.path}
	if request.Force {
		args = []string{"env", "rm", "--force", record.path}
	}
	if err := c.Interactive.Run(ctx, InteractiveInvocation{
		Executable: executable, Args: args,
		Stdin: request.Streams.In, Stdout: request.Streams.Out, Stderr: request.Streams.Err,
	}); err != nil {
		return err
	}
	if err := record.remove(); err != nil {
		return sandboxport.UnrenderedError{Err: fmt.Errorf("sandbox %q was removed, but its sbxflow environment record could not be deleted: %w", request.Name, err)}
	}
	return nil
}

func nonempty(values ...string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			result = append(result, strings.TrimSpace(value))
		}
	}
	return result
}

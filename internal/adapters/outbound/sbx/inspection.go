package sbx

import "context"

// noInput is the global sbx flag that makes a command fail with guidance
// instead of prompting. sbxflow passes it to every captured or detached
// invocation, which has no terminal on which a prompt could be answered.
const noInput = "--no-input"

// Locate resolves the Docker Sandboxes executable on PATH.
func (c Client) Locate() (string, error) {
	return c.Commands.LookPath("sbx")
}

// Version returns the client version as machine-readable JSON. It does not
// require the Docker Sandboxes daemon.
func (c Client) Version(ctx context.Context, executable string) Output {
	return c.Commands.Run(ctx, executable, noInput, "version", "--json")
}

// Diagnose returns Docker's machine-readable diagnostics.
func (c Client) Diagnose(ctx context.Context, executable string) Output {
	return c.Commands.Run(ctx, executable, noInput, "diagnose", "--format", "json")
}

// GetKitAllowedSources returns the effective kit source setting as JSON.
func (c Client) GetKitAllowedSources(ctx context.Context, executable string) Output {
	return c.Commands.Run(ctx, executable, noInput, "settings", "get", "--json", "kit.allowedSources")
}

// Package declaration defines the port used to load and resolve repository
// declarations without coupling adapters to domain services.
package declaration

// SourceType identifies how a kit source is addressed.
type SourceType string

const (
	SourceGit   SourceType = "git"
	SourceOCI   SourceType = "oci"
	SourceLocal SourceType = "local"
)

// Configuration is the boundary representation of a version 1 declaration.
type Configuration struct {
	Version int     `json:"version" yaml:"version"`
	Sandbox Sandbox `json:"sandbox" yaml:"sandbox"`
}

// LifecycleTarget is the declaration identity needed by teardown operations.
type LifecycleTarget struct {
	Declaration  string
	Name         string
	AllowedHosts []string
}

// LocalKit identifies one safely resolved local kit selection.
type LocalKit struct {
	Index  int
	Source string
	Kit    string
	Path   string
}

// AgentKitIndex identifies the local kit that supplies the agent, rather than
// a sandbox.kits.use selection, in local kit requests and results.
const AgentKitIndex = -1

// LocalKitRequest describes one local kit path that an adapter must resolve.
type LocalKitRequest struct {
	Index  int
	Source string
	Root   string
	Kit    string
}

// Sandbox declares the sandbox identity and ordered kit configuration.
type Sandbox struct {
	Name      string     `json:"name" yaml:"name"`
	Agent     string     `json:"agent" yaml:"agent"`
	Workspace *Workspace `json:"workspace,omitempty" yaml:"workspace,omitempty"`
	Kits      Kits       `json:"kits" yaml:"kits"`
	Network   Network    `json:"network,omitempty" yaml:"network,omitempty"`
	Hooks     Hooks      `json:"hooks,omitempty" yaml:"hooks,omitempty"`
}

// WorkspaceMode selects how the repository is exposed inside the sandbox.
type WorkspaceMode string

const (
	WorkspaceModeDirect WorkspaceMode = "direct"
	WorkspaceModeClone  WorkspaceMode = "clone"
)

// Workspace contains creation-time workspace behavior. A nil Workspace on
// Sandbox preserves that the declaration omitted the setting.
type Workspace struct {
	Mode WorkspaceMode `json:"mode" yaml:"mode"`
}

// Hooks contains ordered commands run at defined sandbox lifecycle boundaries.
type Hooks struct {
	Initialize []Command `json:"initialize,omitempty" yaml:"initialize,omitempty"`
}

// Command is an executable and its arguments, preserved as a literal vector.
type Command struct {
	Command []string `json:"command" yaml:"command"`
}

// Network contains ordered sandbox-scoped network resources.
type Network struct {
	AllowedHosts []string `json:"allowedHosts,omitempty" yaml:"allowedHosts,omitempty"`
}

// Kits contains reusable named sources and their ordered selections.
type Kits struct {
	Sources map[string]Source `json:"sources" yaml:"sources"`
	Use     []Selection       `json:"use" yaml:"use"`
}

// Source is one schema-discriminated Git, OCI, or local source.
type Source struct {
	Type SourceType `json:"type" yaml:"type"`
	Repo string     `json:"repo,omitempty" yaml:"repo,omitempty"`
	Ref  string     `json:"ref,omitempty" yaml:"ref,omitempty"`
	Base string     `json:"base,omitempty" yaml:"base,omitempty"`
	Root string     `json:"root,omitempty" yaml:"root,omitempty"`
}

// Selection identifies a kit from a named source. Version is used by OCI.
type Selection struct {
	Source  string `json:"source" yaml:"source"`
	Kit     string `json:"kit" yaml:"kit"`
	Version string `json:"version,omitempty" yaml:"version,omitempty"`
}

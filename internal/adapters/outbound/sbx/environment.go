package sbx

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/goccy/go-yaml"
	sandboxport "github.com/jamessawle/sbxflow/internal/ports/sandbox"
)

const recordFilename = "sbxenv.yaml"

// errNoRecord identifies a project without an environment record for the
// requested sandbox.
var errNoRecord = errors.New("no sbxflow environment record")

// noRecordError explains how to remove a sandbox that sbxflow cannot remove
// because it has no matching environment record.
func noRecordError(name string) error {
	return fmt.Errorf("%w for sandbox %q in this project; it was created outside sbxflow or by an earlier version. Remove it with `sbx rm %s` if you intend to delete it", errNoRecord, name, name)
}

type environmentDocument struct {
	SchemaVersion string   `yaml:"schemaVersion"`
	Name          string   `yaml:"name"`
	Agent         string   `yaml:"agent"`
	Workspace     any      `yaml:"workspace"`
	Kits          []string `yaml:"kits,omitempty"`
}

type cloneWorkspaceDocument struct {
	Path  string `yaml:"path"`
	Clone bool   `yaml:"clone"`
}

// kitReferences lists the kits of an environment, starting with the kit that
// supplies the agent, if any.
func kitReferences(environment sandboxport.Environment) []string {
	var kits []string
	if environment.AgentKit != "" {
		kits = append(kits, environment.AgentKit)
	}
	return append(kits, environment.Kits...)
}

func fullEnvironmentDocument(environment sandboxport.Environment) environmentDocument {
	workspace := any(environment.Workspace)
	if environment.WorkspaceMode == sandboxport.WorkspaceModeClone {
		workspace = cloneWorkspaceDocument{Path: environment.Workspace, Clone: true}
	}
	return environmentDocument{
		SchemaVersion: "1",
		Name:          environment.Name,
		Agent:         environment.Agent,
		Workspace:     workspace,
		Kits:          kitReferences(environment),
	}
}

// environmentRecord locates the stable environment file for one project.
// Docker Sandboxes records plan approval per file path, so every command for a
// project must use the same path for an approval to persist. Removal matches a
// sandbox by name, agent, and workspace, so teardown reuses the same record.
type environmentRecord struct {
	path      string
	directory string
}

// recordFor returns the record location for one sandbox of a workspace without
// creating it. The location is keyed by the canonical workspace path and the
// sandbox name, so each checkout or worktree has its own record and approval,
// and commands for one sandbox never read another sandbox's document.
func (c Client) recordFor(workspace, name string) (environmentRecord, error) {
	root := c.StateDirectory
	if root == "" {
		configuration, err := os.UserConfigDir()
		if err != nil {
			return environmentRecord{}, fmt.Errorf("locate sbxflow environment records: %w", err)
		}
		root = filepath.Join(configuration, "sbxflow", "environments")
	}
	canonical, err := canonicalPath(workspace)
	if err != nil {
		return environmentRecord{}, fmt.Errorf("canonicalize workspace %q: %w", workspace, err)
	}
	digest := sha256.Sum256([]byte(canonical + "\x00" + name))
	directory := filepath.Join(root, hex.EncodeToString(digest[:]))
	return environmentRecord{directory: directory, path: filepath.Join(directory, recordFilename)}, nil
}

// writeRecord atomically replaces the project's environment record with the
// current document, in an owner-only directory outside the mounted workspace.
func (c Client) writeRecord(environment sandboxport.Environment) (environmentRecord, error) {
	record, err := c.recordFor(environment.Workspace, environment.Name)
	if err != nil {
		return environmentRecord{}, err
	}
	inside, err := pathWithin(environment.Workspace, record.directory)
	if err != nil {
		return environmentRecord{}, fmt.Errorf("verify Docker Sandbox environment placement: %w", err)
	}
	if inside {
		return environmentRecord{}, fmt.Errorf("refuse to write Docker Sandbox environment within mounted workspace %q", environment.Workspace)
	}
	data, err := yaml.Marshal(fullEnvironmentDocument(environment))
	if err != nil {
		return environmentRecord{}, fmt.Errorf("serialize Docker Sandbox environment: %w", err)
	}
	if err := os.MkdirAll(record.directory, 0o700); err != nil {
		return environmentRecord{}, fmt.Errorf("create Docker Sandbox environment directory: %w", err)
	}
	// A directory needs its search bit; 0700 keeps the record owner-only even
	// when the directory already existed with broader permissions.
	if err := os.Chmod(record.directory, 0o700); err != nil { //nolint:gosec // owner-only directory, see above

		return environmentRecord{}, fmt.Errorf("restrict Docker Sandbox environment directory: %w", err)
	}
	if err := writeFileAtomically(record.path, data); err != nil {
		return environmentRecord{}, fmt.Errorf("write Docker Sandbox environment: %w", err)
	}
	return record, nil
}

// readRecord returns the project's record when it describes the named sandbox.
func (c Client) readRecord(name, workspace string) (environmentRecord, error) {
	record, err := c.recordFor(workspace, name)
	if err != nil {
		return environmentRecord{}, err
	}
	data, err := os.ReadFile(record.path)
	if errors.Is(err, os.ErrNotExist) {
		return environmentRecord{}, noRecordError(name)
	}
	if err != nil {
		return environmentRecord{}, fmt.Errorf("read Docker Sandbox environment: %w", err)
	}
	var document struct {
		Name string `yaml:"name"`
	}
	if err := yaml.Unmarshal(data, &document); err != nil {
		return environmentRecord{}, fmt.Errorf("decode Docker Sandbox environment %q: %w", record.path, err)
	}
	if document.Name != name {
		return environmentRecord{}, noRecordError(name)
	}
	return record, nil
}

func (record environmentRecord) remove() error {
	if err := os.RemoveAll(record.directory); err != nil {
		return fmt.Errorf("remove Docker Sandbox environment record: %w", err)
	}
	return nil
}

// writeFileAtomically writes an owner-only file through a sibling temporary
// file so that a concurrent reader never sees a partial document.
func writeFileAtomically(path string, data []byte) (err error) {
	temporary, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(temporary.Name()))
		}
	}()
	if _, err = temporary.Write(data); err != nil {
		return errors.Join(err, temporary.Close())
	}
	if err = temporary.Chmod(0o600); err != nil {
		return errors.Join(err, temporary.Close())
	}
	if err = temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporary.Name(), path)
}

func pathWithin(parent, candidate string) (bool, error) {
	canonicalParent, err := canonicalPath(parent)
	if err != nil {
		return false, fmt.Errorf("canonicalize mounted workspace %q: %w", parent, err)
	}
	canonicalCandidate, err := canonicalPath(candidate)
	if err != nil {
		return false, fmt.Errorf("canonicalize environment directory %q: %w", candidate, err)
	}
	relative, err := filepath.Rel(canonicalParent, canonicalCandidate)
	if err != nil {
		return false, err
	}
	return relative == "." || relative != ".." && !filepath.IsAbs(relative) && !startsWithParent(relative), nil
}

// canonicalPath resolves symbolic links in the longest existing prefix of
// path, so a location that does not exist yet compares correctly with one that
// does.
func canonicalPath(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	canonical, err := filepath.EvalSymlinks(absolute)
	if err == nil {
		return canonical, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	parent := filepath.Dir(absolute)
	if parent == absolute {
		return absolute, nil
	}
	canonicalParent, err := canonicalPath(parent)
	if err != nil {
		return "", err
	}
	return filepath.Join(canonicalParent, filepath.Base(absolute)), nil
}

func startsWithParent(path string) bool {
	separator := string(filepath.Separator)
	return len(path) > 3 && path[:3] == ".."+separator
}

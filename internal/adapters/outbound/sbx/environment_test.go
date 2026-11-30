package sbx

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	sandboxport "github.com/jamessawle/sbxflow/internal/ports/sandbox"
)

func TestWriteRecordIsStablePrivateAndOutsideWorkspace(t *testing.T) {
	workspace := t.TempDir()
	client := Client{StateDirectory: t.TempDir()}
	environment := sandboxport.Environment{
		Name:      "project",
		Agent:     "codex",
		Workspace: workspace,
		Kits:      []string{"git+https://example.test/kits.git#ref=v1&dir=one", "/local kit"},
	}

	first, err := client.writeRecord(environment)
	if err != nil {
		t.Fatalf("writeRecord() error = %v", err)
	}
	environment.Kits = environment.Kits[:1]
	second, err := client.writeRecord(environment)
	if err != nil {
		t.Fatalf("second writeRecord() error = %v", err)
	}
	if first != second {
		t.Fatalf("record paths differ for one workspace: %q and %q", first, second)
	}

	data, err := os.ReadFile(second.path)
	if err != nil {
		t.Fatalf("read record: %v", err)
	}
	want := "schemaVersion: \"1\"\nname: project\nagent: codex\nworkspace: " + workspace + "\nkits:\n- \"git+https://example.test/kits.git#ref=v1&dir=one\"\n"
	if string(data) != want {
		t.Fatalf("record =\n%s\nwant the latest document:\n%s", data, want)
	}
	assertOwnerOnly(t, second.directory, 0o700)
	assertOwnerOnly(t, second.path, 0o600)
	entries, err := os.ReadDir(second.directory)
	if err != nil || len(entries) != 1 {
		t.Fatalf("record directory entries = %v, %v, want only the record", entries, err)
	}
	inside, err := pathWithin(workspace, second.path)
	if err != nil || inside {
		t.Fatalf("record within workspace = %v, %v", inside, err)
	}
}

func TestWriteRecordSeparatesWorkspaces(t *testing.T) {
	client := Client{StateDirectory: t.TempDir()}
	first, err := client.writeRecord(sandboxport.Environment{Name: "project", Agent: "codex", Workspace: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	second, err := client.writeRecord(sandboxport.Environment{Name: "project", Agent: "codex", Workspace: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if first.path == second.path {
		t.Fatalf("separate workspaces share record %q", first.path)
	}
}

func TestWriteRecordWritesCloneWorkspaceObject(t *testing.T) {
	workspace := t.TempDir()
	record, err := (Client{StateDirectory: t.TempDir()}).writeRecord(sandboxport.Environment{
		Name: "project", Agent: "codex", Workspace: workspace, WorkspaceMode: sandboxport.WorkspaceModeClone,
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(record.path)
	if err != nil {
		t.Fatal(err)
	}
	want := "schemaVersion: \"1\"\nname: project\nagent: codex\nworkspace:\n  path: " + workspace + "\n  clone: true\n"
	if string(data) != want {
		t.Fatalf("clone record =\n%s\nwant:\n%s", data, want)
	}
}

func TestWriteRecordRejectsLocationWithinWorkspace(t *testing.T) {
	workspace := t.TempDir()
	_, err := (Client{StateDirectory: workspace}).writeRecord(sandboxport.Environment{
		Name: "project", Agent: "codex", Workspace: workspace,
	})
	if err == nil || !strings.Contains(err.Error(), "within mounted workspace") {
		t.Fatalf("writeRecord() error = %v", err)
	}
	entries, readErr := os.ReadDir(workspace)
	if readErr != nil || len(entries) != 0 {
		t.Fatalf("workspace entries after rejected record = %#v, %v", entries, readErr)
	}
}

func TestDefaultRecordLocationIsUserConfiguration(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	configuration, err := os.UserConfigDir()
	if err != nil {
		t.Skipf("no user configuration directory: %v", err)
	}
	record, err := (Client{}).writeRecord(sandboxport.Environment{Name: "project", Agent: "codex", Workspace: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(configuration, "sbxflow", "environments")
	if filepath.Dir(record.directory) != root || filepath.Base(record.path) != "sbxenv.yaml" {
		t.Fatalf("record = %q, want a per-project sbxenv.yaml under %q", record.path, root)
	}
}

func TestEnvironmentCommandsKeepTheRecordAfterEveryResult(t *testing.T) {
	for _, test := range []struct {
		name      string
		result    error
		cancelled bool
	}{
		{name: "success"},
		{name: "failure", result: errors.New("exit 9")},
		{name: "cancellation", cancelled: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			interactive := &recordingInteractiveRunner{result: test.result}
			client := Client{Commands: fixedRunner{}, Interactive: interactive, StateDirectory: t.TempDir()}
			ctx := context.Background()
			if test.cancelled {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
				interactive.useContextError = true
			}
			err := client.CreateSandbox(ctx, sandboxport.CreateRequest{Environment: sandboxport.Environment{
				Name: "project", Agent: "codex", Workspace: t.TempDir(),
			}}, sandboxport.Streams{})
			if test.cancelled {
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("CreateSandbox() error = %v, want cancellation", err)
				}
			} else if !errors.Is(err, test.result) {
				t.Fatalf("CreateSandbox() error = %v, want %v", err, test.result)
			}
			if _, statErr := os.Stat(interactive.paths[0]); statErr != nil {
				t.Fatalf("record was not kept for later approval and removal: %v", statErr)
			}
		})
	}
}

func TestEnvironmentCommandsUseExactArgumentsStreamsAndScopedTrust(t *testing.T) {
	workspace := t.TempDir()
	interactive := &recordingInteractiveRunner{}
	client := Client{Commands: fixedRunner{}, Interactive: interactive, StateDirectory: t.TempDir()}
	environment := sandboxport.Environment{
		Name: "project", Agent: "codex", Workspace: workspace, Kits: []string{"first", "second"},
		AllowedSources: []string{"docker.io/", "github.com/example/"}, AllowLocalKits: true,
	}
	stdin := strings.NewReader("input")
	var stdout, stderr bytes.Buffer
	streams := sandboxport.Streams{In: stdin, Out: &stdout, Err: &stderr}

	if err := client.CreateSandbox(context.Background(), sandboxport.CreateRequest{Environment: environment}, streams); err != nil {
		t.Fatal(err)
	}
	if err := client.RunSandbox(context.Background(), sandboxport.RunRequest{Environment: environment}, streams); err != nil {
		t.Fatal(err)
	}
	command := []string{"printf", "%s", "$HOME; literal"}
	if err := client.ExecuteCommand(context.Background(), sandboxport.CommandRequest{Environment: environment, Command: command}, streams); err != nil {
		t.Fatal(err)
	}
	if err := client.RemoveSandbox(context.Background(), sandboxport.RemoveRequest{Name: "project", Workspace: workspace, Force: true, Streams: streams}); err != nil {
		t.Fatal(err)
	}

	assertArguments(t, interactive)
	assertScopedTrust(t, interactive)
	assertStreams(t, interactive, stdin, &stdout, &stderr)
	assertDocuments(t, interactive)
	if _, err := os.Stat(interactive.paths[0]); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("record still exists after successful removal or stat failed: %v", err)
	}
}

func TestRemoveSandboxKeepsRecordWhenRemovalFails(t *testing.T) {
	workspace := t.TempDir()
	interactive := &recordingInteractiveRunner{}
	client := Client{Commands: fixedRunner{}, Interactive: interactive, StateDirectory: t.TempDir()}
	if err := client.CreateSandbox(context.Background(), sandboxport.CreateRequest{Environment: sandboxport.Environment{
		Name: "project", Agent: "codex", Workspace: workspace,
	}}, sandboxport.Streams{}); err != nil {
		t.Fatal(err)
	}
	interactive.result = errors.New("exit 1")
	err := client.RemoveSandbox(context.Background(), sandboxport.RemoveRequest{Name: "project", Workspace: workspace})
	if !errors.Is(err, interactive.result) {
		t.Fatalf("RemoveSandbox() error = %v, want removal failure", err)
	}
	if _, statErr := os.Stat(interactive.paths[1]); statErr != nil {
		t.Fatalf("record removed after failed removal: %v", statErr)
	}
}

func TestRemoveSandboxRefusesWithoutMatchingRecord(t *testing.T) {
	for _, test := range []struct {
		name   string
		record string
	}{
		{name: "missing"},
		{name: "different sandbox", record: "other"},
	} {
		t.Run(test.name, func(t *testing.T) {
			workspace := t.TempDir()
			interactive := &recordingInteractiveRunner{}
			client := Client{Commands: fixedRunner{}, Interactive: interactive, StateDirectory: t.TempDir()}
			if test.record != "" {
				if _, err := client.writeRecord(sandboxport.Environment{Name: test.record, Agent: "codex", Workspace: workspace}); err != nil {
					t.Fatal(err)
				}
			}
			err := client.RemoveSandbox(context.Background(), sandboxport.RemoveRequest{Name: "project", Workspace: workspace, Force: true})
			if err == nil || !strings.Contains(err.Error(), "sbx rm project") {
				t.Fatalf("RemoveSandbox() error = %v, want guidance to remove it with sbx rm", err)
			}
			if len(interactive.invocations) != 0 {
				t.Fatalf("removal invoked sbx without a matching record: %#v", interactive.invocations)
			}
		})
	}
}

// assertArguments checks each recorded argument vector, with the record path
// replaced by a placeholder.
func assertArguments(t *testing.T, interactive *recordingInteractiveRunner) {
	t.Helper()
	wantArgs := [][]string{
		{"env", "create", "<file>"},
		{"env", "run", "<file>"},
		{"--no-input", "env", "exec", "<file>", "--", "printf", "%s", "$HOME; literal"},
		{"env", "rm", "--force", "<file>"},
	}
	gotArgs := make([][]string, len(interactive.invocations))
	for index, invocation := range interactive.invocations {
		gotArgs[index] = append([]string(nil), invocation.Args...)
		gotArgs[index][environmentPathIndex(invocation.Args)] = "<file>"
	}
	if !reflect.DeepEqual(gotArgs, wantArgs) {
		t.Fatalf("arguments = %#v, want %#v", gotArgs, wantArgs)
	}
}

// assertScopedTrust checks that kit trust reaches the kit-consuming commands
// and no other.
func assertScopedTrust(t *testing.T, interactive *recordingInteractiveRunner) {
	t.Helper()
	for index, invocation := range interactive.invocations[:3] {
		if invocation.Environment[allowedSourcesEnvironment] != `["docker.io/","github.com/example/"]` || invocation.Environment[allowLocalEnvironment] != "true" {
			t.Fatalf("invocation %d trust = %#v", index, invocation.Environment)
		}
	}
	if interactive.invocations[3].Environment != nil {
		t.Fatalf("removal trust = %#v, want none", interactive.invocations[3].Environment)
	}
}

// assertStreams checks stream attachment and that every command used the same
// stable record, so recorded approval applies to all of them.
func assertStreams(t *testing.T, interactive *recordingInteractiveRunner, stdin io.Reader, stdout, stderr io.Writer) {
	t.Helper()
	if interactive.invocations[0].Stdin != stdin || interactive.invocations[1].Stdin != stdin || interactive.invocations[2].Stdin != nil || interactive.invocations[3].Stdin != stdin {
		t.Fatalf("stdin attachments = %#v", interactive.invocations)
	}
	for index, invocation := range interactive.invocations {
		if invocation.Stdout != stdout || invocation.Stderr != stderr {
			t.Fatalf("invocation %d output streams = %#v", index, invocation)
		}
		if interactive.paths[index] != interactive.paths[0] {
			t.Fatalf("invocation %d used %q, want the stable record %q", index, interactive.paths[index], interactive.paths[0])
		}
	}
}

// assertDocuments checks that every command, including removal, uses the one
// full document, which identifies the sandbox by name, agent, and workspace.
func assertDocuments(t *testing.T, interactive *recordingInteractiveRunner) {
	t.Helper()
	if !bytes.Contains(interactive.documents[0], []byte("kits:\n- first\n- second\n")) {
		t.Fatalf("environment record lost kit order: %s", interactive.documents[0])
	}
	for index, document := range interactive.documents {
		if !bytes.Equal(document, interactive.documents[0]) {
			t.Fatalf("document %d differs from the record: %q", index, document)
		}
	}
}

func assertOwnerOnly(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %q: %v", path, err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Fatalf("mode for %q = %o, want %o", path, got, want)
	}
}

type fixedRunner struct{}

func (fixedRunner) LookPath(string) (string, error) { return "/bin/sbx", nil }
func (fixedRunner) Run(context.Context, string, ...string) Output {
	return Output{}
}

type recordingInteractiveRunner struct {
	result          error
	useContextError bool
	invocations     []InteractiveInvocation
	paths           []string
	documents       [][]byte
	// inspectOutput is written to stdout for `sbx kit inspect`, which is
	// recorded separately in inspections.
	inspectOutput string
	inspections   []InteractiveInvocation
}

func (runner *recordingInteractiveRunner) Run(ctx context.Context, invocation InteractiveInvocation) error {
	if len(invocation.Args) > 2 && invocation.Args[1] == "kit" && invocation.Args[2] == "inspect" {
		runner.inspections = append(runner.inspections, invocation)
		_, err := io.WriteString(invocation.Stdout, runner.inspectOutput)
		return err
	}
	path := invocation.Args[environmentPathIndex(invocation.Args)]
	document, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	runner.invocations = append(runner.invocations, invocation)
	runner.paths = append(runner.paths, path)
	runner.documents = append(runner.documents, document)
	if runner.useContextError {
		return ctx.Err()
	}
	return runner.result
}

func environmentPathIndex(args []string) int {
	for index, arg := range args {
		if strings.HasSuffix(arg, ".yaml") {
			return index
		}
	}
	return -1
}

func TestCommandsForExistingSandboxReuseItsRecord(t *testing.T) {
	workspace := t.TempDir()
	interactive := &recordingInteractiveRunner{}
	client := Client{Commands: fixedRunner{}, Interactive: interactive, StateDirectory: t.TempDir()}
	created := sandboxport.Environment{Name: "project", Agent: "codex", Workspace: workspace}
	if err := client.CreateSandbox(context.Background(), sandboxport.CreateRequest{Environment: created}, sandboxport.Streams{}); err != nil {
		t.Fatal(err)
	}
	changed := created
	changed.Agent = "claude"
	if err := client.RunSandbox(context.Background(), sandboxport.RunRequest{Environment: changed}, sandboxport.Streams{}); err != nil {
		t.Fatal(err)
	}
	if err := client.ExecuteCommand(context.Background(), sandboxport.CommandRequest{Environment: changed, Command: []string{"true"}}, sandboxport.Streams{}); err != nil {
		t.Fatal(err)
	}
	for index, document := range interactive.documents {
		if !bytes.Contains(document, []byte("agent: codex\n")) {
			t.Fatalf("document %d = %s, want the record of the created sandbox", index, document)
		}
	}
}

func TestRunWritesARecordWhenNoneExists(t *testing.T) {
	interactive := &recordingInteractiveRunner{}
	client := Client{Commands: fixedRunner{}, Interactive: interactive, StateDirectory: t.TempDir()}
	err := client.RunSandbox(context.Background(), sandboxport.RunRequest{Environment: sandboxport.Environment{
		Name: "project", Agent: "codex", Workspace: t.TempDir(),
	}}, sandboxport.Streams{})
	if err != nil || len(interactive.documents) != 1 || !bytes.Contains(interactive.documents[0], []byte("name: project\n")) {
		t.Fatalf("RunSandbox() = %v, documents %q, want a written record", err, interactive.documents)
	}
}

func TestEnvironmentFailuresBeforeSbxRunsAreUnrendered(t *testing.T) {
	client := Client{Commands: missingRunner{}, Interactive: &recordingInteractiveRunner{}, StateDirectory: t.TempDir()}
	err := client.CreateSandbox(context.Background(), sandboxport.CreateRequest{Environment: sandboxport.Environment{
		Name: "project", Agent: "codex", Workspace: t.TempDir(),
	}}, sandboxport.Streams{})
	var unrendered sandboxport.UnrenderedError
	if !errors.As(err, &unrendered) {
		t.Fatalf("CreateSandbox() error = %T %v, want an unrendered failure", err, err)
	}
	err = client.RemoveSandbox(context.Background(), sandboxport.RemoveRequest{Name: "project", Workspace: t.TempDir()})
	if !errors.As(err, &unrendered) {
		t.Fatalf("RemoveSandbox() error = %T %v, want an unrendered failure", err, err)
	}
}

type missingRunner struct{}

func (missingRunner) LookPath(string) (string, error) { return "", errors.New("sbx not found") }
func (missingRunner) Run(context.Context, string, ...string) Output {
	return Output{}
}

func TestAgentKitIsRenderedAsTheSandboxKitAndItsName(t *testing.T) {
	interactive := &recordingInteractiveRunner{inspectOutput: `{"schemaVersion":"3","kind":"sandbox","name":"codex"}` + "\n"}
	client := Client{Commands: fixedRunner{}, Interactive: interactive, StateDirectory: t.TempDir()}
	environment := sandboxport.Environment{
		Name: "project", AgentKit: "docker.io/sbx/codex:0.172.0", Workspace: t.TempDir(),
		Kits: []string{"docker.io/sbx/mise:2026.11.15-0"}, AllowedSources: []string{"docker.io/"},
	}
	if err := client.CreateSandbox(context.Background(), sandboxport.CreateRequest{Environment: environment}, sandboxport.Streams{}); err != nil {
		t.Fatalf("CreateSandbox() error = %v", err)
	}
	if len(interactive.inspections) != 1 {
		t.Fatalf("inspections = %d, want 1", len(interactive.inspections))
	}
	inspection := interactive.inspections[0]
	wantArgs := []string{"--no-input", "kit", "inspect", "docker.io/sbx/codex:0.172.0", "--format", "json"}
	if !reflect.DeepEqual(inspection.Args, wantArgs) || inspection.Environment[allowedSourcesEnvironment] != `["docker.io/"]` {
		t.Fatalf("inspection = %#v, want %#v under kit trust", inspection, wantArgs)
	}
	want := "agent: codex\n"
	if !bytes.Contains(interactive.documents[0], []byte(want)) || !bytes.Contains(interactive.documents[0], []byte("kits:\n- docker.io/sbx/codex:0.172.0\n- docker.io/sbx/mise:2026.11.15-0\n")) {
		t.Fatalf("document =\n%s\nwant the agent kit name and the kit listed first", interactive.documents[0])
	}

	// An existing sandbox reuses its record without resolving the kit again.
	if err := client.RunSandbox(context.Background(), sandboxport.RunRequest{Environment: environment}, sandboxport.Streams{}); err != nil {
		t.Fatal(err)
	}
	if len(interactive.inspections) != 1 {
		t.Fatalf("inspections = %d after run, want 1", len(interactive.inspections))
	}
}

func TestAgentKitMustBeASandboxKit(t *testing.T) {
	for name, output := range map[string]string{
		"mixin":     `{"kind":"mixin","name":"mise"}`,
		"no name":   `{"kind":"sandbox"}`,
		"malformed": `not json`,
	} {
		t.Run(name, func(t *testing.T) {
			interactive := &recordingInteractiveRunner{inspectOutput: output}
			client := Client{Commands: fixedRunner{}, Interactive: interactive, StateDirectory: t.TempDir()}
			err := client.CreateSandbox(context.Background(), sandboxport.CreateRequest{Environment: sandboxport.Environment{
				Name: "project", AgentKit: "docker.io/sbx/mise:2026.11.15-0", Workspace: t.TempDir(),
			}}, sandboxport.Streams{})
			var unrendered sandboxport.UnrenderedError
			if !errors.As(err, &unrendered) || !strings.Contains(err.Error(), "sandbox.agent") || len(interactive.invocations) != 0 {
				t.Fatalf("CreateSandbox() error = %T %v, env invocations = %d", err, err, len(interactive.invocations))
			}
		})
	}
}

func TestRecordsAreKeyedBySandboxWithinAProject(t *testing.T) {
	workspace := t.TempDir()
	interactive := &recordingInteractiveRunner{}
	client := Client{Commands: fixedRunner{}, Interactive: interactive, StateDirectory: t.TempDir()}
	first, err := client.writeRecord(sandboxport.Environment{Name: "first", Agent: "codex", Workspace: workspace})
	if err != nil {
		t.Fatal(err)
	}
	second, err := client.writeRecord(sandboxport.Environment{Name: "second", Agent: "claude", Workspace: workspace})
	if err != nil {
		t.Fatal(err)
	}
	if first.path == second.path || first.directory == second.directory {
		t.Fatalf("sandboxes in one project share record %q", first.path)
	}

	if err := client.RemoveSandbox(context.Background(), sandboxport.RemoveRequest{Name: "first", Workspace: workspace, Force: true}); err != nil {
		t.Fatalf("RemoveSandbox() error = %v", err)
	}
	if interactive.paths[0] != first.path || !bytes.Contains(interactive.documents[0], []byte("name: first\nagent: codex\n")) {
		t.Fatalf("removal used %q with\n%s\nwant the first sandbox's record", interactive.paths[0], interactive.documents[0])
	}
	if _, err := os.Stat(second.path); err != nil {
		t.Fatalf("removing the first sandbox affected the second record: %v", err)
	}
}

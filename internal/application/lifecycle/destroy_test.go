package lifecycle

import (
	"bytes"
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/jamessawle/sbxflow/internal/adapters/outbound/sbx"
	sandboxport "github.com/jamessawle/sbxflow/internal/ports/sandbox"
)

func TestDestroyRunnerResolutionFailurePreventsDockerLookup(t *testing.T) {
	commands := &fakeCommandRunner{}
	runner := DestroyRunner{
		Targets:   fakeTargetResolver{err: errors.New("no sbxflow.yaml found")},
		Sandboxes: sbx.Client{StateDirectory: t.TempDir(), Commands: commands, Interactive: &fakeInteractiveRunner{}},
	}
	err := runner.Run(context.Background(), "/repo", false, Streams{})
	if err == nil || commands.lookups != 0 || commands.runs != 0 {
		t.Fatalf("Run() error = %v, lookups = %d, runs = %d", err, commands.lookups, commands.runs)
	}
}

func TestDestroyRunnerReportsExecutableLookupFailure(t *testing.T) {
	want := errors.New("not installed")
	runner := DestroyRunner{
		Targets:   fakeTargetResolver{target: Target{Name: "project"}},
		Sandboxes: sbx.Client{StateDirectory: t.TempDir(), Commands: &fakeCommandRunner{pathErr: want}, Interactive: &fakeInteractiveRunner{}},
	}
	err := runner.Run(context.Background(), "/repo", false, Streams{})
	if !errors.Is(err, want) || !strings.Contains(err.Error(), "locate sbx") {
		t.Fatalf("Run() error = %v, want contextual executable failure", err)
	}
}

func TestDestroyRunnerAbsentAndSimilarNamesAreNoOps(t *testing.T) {
	for _, output := range []string{"", "other\n", "project-extra\nprefix-project\n"} {
		commands := &fakeCommandRunner{path: "/bin/sbx", output: sbx.Output{Stdout: []byte(output)}}
		interactive := &fakeInteractiveRunner{}
		runner := DestroyRunner{
			Targets:   fakeTargetResolver{target: Target{Name: "project"}},
			Sandboxes: sbx.Client{StateDirectory: t.TempDir(), Commands: commands, Interactive: interactive},
		}
		if err := runner.Run(context.Background(), "/repo", true, Streams{}); err != nil {
			t.Fatalf("Run() error = %v for list output %q", err, output)
		}
		if commands.runs != 1 || !reflect.DeepEqual(commands.args, []string{"--no-input", "ls", "--quiet"}) || interactive.calls != 0 {
			t.Fatalf("list output %q: commands = %#v, interactive calls = %d", output, commands, interactive.calls)
		}
	}
}

func TestDestroyRunnerRemovesExactSandboxWithSelectedSafeguardsAndAttachedStreams(t *testing.T) {
	for _, test := range []struct {
		name   string
		force  bool
		prefix []string
	}{
		{name: "confirmed", prefix: []string{"env", "rm"}},
		{name: "forced", force: true, prefix: []string{"env", "rm", "--force"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			commands := &fakeCommandRunner{path: "/bin/sbx", output: sbx.Output{Stdout: []byte("other\nproject\n")}}
			interactive := &fakeInteractiveRunner{checkContext: func(ctx context.Context) {
				if ctx.Value(destroyContextKey{}) != "preserved" {
					t.Fatal("remove invocation did not preserve lifecycle context")
				}
			}}
			var stdout, stderr bytes.Buffer
			stdin := strings.NewReader("yes\n")
			state := recordedEnvironment(t, "project", "/repo")
			runner := DestroyRunner{
				Targets:   fakeTargetResolver{target: Target{Declaration: "/repo/sbxflow.yaml", Name: "project"}},
				Sandboxes: sbx.Client{StateDirectory: state, Commands: commands, Interactive: interactive},
			}
			ctx := context.WithValue(context.Background(), destroyContextKey{}, "preserved")
			if err := runner.Run(ctx, "/repo/nested", test.force, Streams{In: stdin, Out: &stdout, Err: &stderr}); err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			invocation := interactive.invocation
			if invocation.Executable != "/bin/sbx" || len(invocation.Args) != len(test.prefix)+1 || !reflect.DeepEqual(invocation.Args[:len(test.prefix)], test.prefix) || invocation.Stdin != stdin || invocation.Stdout != &stdout || invocation.Stderr != &stderr {
				t.Fatalf("invocation = %#v, want prefix %#v and attached streams", invocation, test.prefix)
			}
			if _, err := os.Stat(invocation.Args[len(invocation.Args)-1]); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("environment record still exists after removal or stat failed: %v", err)
			}
		})
	}
}

func TestDestroyRunnerPreservesListFailureAndSkipsRemoval(t *testing.T) {
	interactive := &fakeInteractiveRunner{}
	runner := DestroyRunner{
		Targets: fakeTargetResolver{target: Target{Name: "project"}},
		Sandboxes: sbx.Client{
			Commands: &fakeCommandRunner{path: "/bin/sbx", output: sbx.Output{
				Stderr: []byte("daemon unavailable\n"), ExitCode: 7, Err: errors.New("exit 7"),
			}},
			Interactive: interactive,
		},
	}
	err := runner.Run(context.Background(), "/repo", false, Streams{})
	if err == nil || !strings.Contains(err.Error(), "daemon unavailable") || interactive.calls != 0 {
		t.Fatalf("Run() error = %v, remove calls = %d", err, interactive.calls)
	}
}

func TestDestroyRunnerMarksAttachedRemovalFailureAsRendered(t *testing.T) {
	want := errors.New("exit status 9")
	runner := DestroyRunner{
		Targets:   fakeTargetResolver{target: Target{Declaration: "/repo/sbxflow.yaml", Name: "project"}},
		Sandboxes: sbx.Client{StateDirectory: recordedEnvironment(t, "project", "/repo"), Commands: &fakeCommandRunner{path: "/bin/sbx", output: sbx.Output{Stdout: []byte("project\n")}}, Interactive: &fakeInteractiveRunner{err: want}},
	}
	err := runner.Run(context.Background(), "/repo", false, Streams{})
	var attached AttachedProcessError
	if !errors.As(err, &attached) || !errors.Is(err, want) {
		t.Fatalf("Run() error = %T %v, want attached process failure", err, err)
	}
}

func TestDestroyRunnerReportsExistingSandboxWithoutRecord(t *testing.T) {
	interactive := &fakeInteractiveRunner{}
	runner := DestroyRunner{
		Targets:   fakeTargetResolver{target: Target{Declaration: "/repo/sbxflow.yaml", Name: "project"}},
		Sandboxes: sbx.Client{StateDirectory: t.TempDir(), Commands: &fakeCommandRunner{path: "/bin/sbx", output: sbx.Output{Stdout: []byte("project\n")}}, Interactive: interactive},
	}
	err := runner.Run(context.Background(), "/repo", true, Streams{})
	var attached AttachedProcessError
	if err == nil || errors.As(err, &attached) || !strings.Contains(err.Error(), "sbx rm project") || interactive.calls != 0 {
		t.Fatalf("Run() error = %T %v, removal calls = %d, want visible guidance without removal", err, err, interactive.calls)
	}
}

// recordedEnvironment creates the environment record that creating the named
// sandbox for workspace leaves behind, and returns its state directory.
func recordedEnvironment(t *testing.T, name, workspace string) string {
	t.Helper()
	state := t.TempDir()
	client := sbx.Client{StateDirectory: state, Commands: &fakeCommandRunner{path: "/bin/sbx"}, Interactive: &fakeInteractiveRunner{}}
	err := client.CreateSandbox(context.Background(), sandboxport.CreateRequest{Environment: sandboxport.Environment{
		Name: name, Agent: "codex", Workspace: workspace,
	}}, sandboxport.Streams{})
	if err != nil {
		t.Fatalf("record environment: %v", err)
	}
	return state
}

type destroyContextKey struct{}

package sbx

import (
	"context"
	"reflect"
	"testing"
)

func TestInspectionQueriesNeverPromptAndUseMachineReadableOutput(t *testing.T) {
	commands := &recordingRunner{}
	client := Client{Commands: commands}
	ctx := context.Background()

	client.Version(ctx, "/bin/sbx")
	client.Diagnose(ctx, "/bin/sbx")
	client.GetKitAllowedSources(ctx, "/bin/sbx")

	want := [][]string{
		{"--no-input", "version", "--json"},
		{"--no-input", "diagnose", "--format", "json"},
		{"--no-input", "settings", "get", "--json", "kit.allowedSources"},
	}
	if !reflect.DeepEqual(commands.calls, want) {
		t.Fatalf("calls = %#v, want %#v", commands.calls, want)
	}
}

type recordingRunner struct {
	calls  [][]string
	output Output
}

func (*recordingRunner) LookPath(string) (string, error) { return "/bin/sbx", nil }
func (r *recordingRunner) Run(_ context.Context, _ string, args ...string) Output {
	r.calls = append(r.calls, append([]string(nil), args...))
	return r.output
}

func TestValidateKitsValidatesEachLocalKitOfflineWithoutPrompting(t *testing.T) {
	commands := &recordingRunner{}
	outputs, err := (Client{Commands: commands}).ValidateKits(context.Background(), []string{"/repo/kits/a", "/repo/kits/b"})
	if err != nil || len(outputs) != 2 {
		t.Fatalf("ValidateKits() = %d outputs, %v", len(outputs), err)
	}
	want := [][]string{
		{"--no-input", "kit", "validate", "--offline", "/repo/kits/a"},
		{"--no-input", "kit", "validate", "--offline", "/repo/kits/b"},
	}
	if !reflect.DeepEqual(commands.calls, want) {
		t.Fatalf("calls = %#v, want %#v", commands.calls, want)
	}
}

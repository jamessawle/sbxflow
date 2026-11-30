package doctor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCompatibilityCheck(t *testing.T) {
	tests := []struct {
		name       string
		lookupPath string
		lookupErr  error
		output     CommandOutput
		wantStatus Status
		wantText   string
	}{
		{name: "unavailable", lookupErr: errors.New("not found"), wantStatus: StatusFail, wantText: "not installed"},
		{name: "unexecutable", lookupPath: "/fake/sbx", output: CommandOutput{ExitCode: -1, Err: errors.New("permission denied")}, wantStatus: StatusFail, wantText: "could not be determined"},
		{name: "malformed", lookupPath: "/fake/sbx", output: successfulOutput("unexpected"), wantStatus: StatusFail, wantText: "unrecognized"},
		{name: "human-readable line is not accepted", lookupPath: "/fake/sbx", output: successfulOutput("sbx version v0.54.1 abc\n"), wantStatus: StatusFail, wantText: "unrecognized"},
		{name: "missing client version", lookupPath: "/fake/sbx", output: successfulOutput(`{"server":{"state":"running"}}`), wantStatus: StatusFail, wantText: "unrecognized"},
		{name: "recorded 0.54.1 output", lookupPath: "/fake/sbx", output: successfulOutput(fixture(t, "version.json")), wantStatus: StatusPass, wantText: "sbx v0.54.1 is compatible"},
		{name: "previous minor", lookupPath: "/fake/sbx", output: versionOutput("v0.53.9"), wantStatus: StatusFail, wantText: "unsupported"},
		{name: "previously supported line", lookupPath: "/fake/sbx", output: versionOutput("v0.39.0"), wantStatus: StatusFail, wantText: "unsupported"},
		{name: "lower boundary", lookupPath: "/fake/sbx", output: versionOutput("v0.54.0"), wantStatus: StatusPass, wantText: "compatible"},
		{name: "upper supported", lookupPath: "/fake/sbx", output: versionOutput("v0.54.99"), wantStatus: StatusPass, wantText: "compatible"},
		{name: "exclusive upper boundary", lookupPath: "/fake/sbx", output: versionOutput("v0.55.0"), wantStatus: StatusFail, wantText: "unsupported"},
		{name: "pre-release at lower boundary", lookupPath: "/fake/sbx", output: versionOutput("v0.54.0-rc.1"), wantStatus: StatusFail, wantText: "pre-release"},
		{name: "build metadata is released", lookupPath: "/fake/sbx", output: versionOutput("v0.54.0+build.7"), wantStatus: StatusPass, wantText: "compatible"},
		{name: "trailing text is rejected", lookupPath: "/fake/sbx", output: versionOutput("v0.54.0 extra"), wantStatus: StatusFail, wantText: "unrecognized"},
		{name: "update notice after version", lookupPath: "/fake/sbx", output: successfulOutput(fixture(t, "version.json") + "\nDocker Sandboxes Update Available\n"), wantStatus: StatusPass, wantText: "compatible"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			commands := &fakeCommandRunner{path: test.lookupPath, lookupErr: test.lookupErr, outputs: []CommandOutput{test.output}}
			result := compatibilityCheck{}.Run(context.Background(), Environment{Sandboxes: commands})
			if result.Status != test.wantStatus || !strings.Contains(result.Summary, test.wantText) {
				t.Fatalf("result = %#v, want status %s containing %q", result, test.wantStatus, test.wantText)
			}
			if result.Status == StatusPass && (result.Provides[FactSbxExecutable] == "" || result.Provides[FactSbxCompatible] == "") {
				t.Fatalf("pass result does not provide compatibility facts: %#v", result.Provides)
			}
		})
	}
}

func TestCompatibilityGuidanceNamesSupportedRange(t *testing.T) {
	commands := &fakeCommandRunner{path: "/fake/sbx", outputs: []CommandOutput{successfulOutput("sbx version: v0.39.0\n")}}
	result := compatibilityCheck{}.Run(context.Background(), Environment{Sandboxes: commands})
	if !strings.Contains(result.Guidance, "v0.54.0 to <v0.55.0") {
		t.Fatalf("guidance = %q, want the supported 0.54.x range", result.Guidance)
	}
}

func TestDiagnosticsCheckSummaries(t *testing.T) {
	tests := []struct {
		name       string
		stdout     string
		err        error
		wantStatus Status
		wantText   string
	}{
		{
			name:       "recorded 0.54.1 output excludes network policy from totals",
			stdout:     fixture(t, "diagnose.json"),
			wantStatus: StatusWarn,
			wantText:   "15 passed, 1 warned, 0 failed, 3 skipped",
		},
		{
			name:       "recorded 0.54.1 output with stopped daemon",
			stdout:     fixture(t, "diagnose-daemon-stopped.json"),
			err:        errors.New("exit status 1"),
			wantStatus: StatusFail,
			wantText:   "11 passed, 1 warned, 1 failed, 6 skipped",
		},
		{
			name:       "unknown fields ignored",
			stdout:     `{"version":"1.1","unknown":true,"checks":[{"id":"private","status":"pass","future":1},{"id":"other","status":"skip"}],"summary":{"pass":1,"warn":0,"fail":0,"skip":1}}`,
			wantStatus: StatusPass,
			wantText:   "1 passed, 0 warned, 0 failed, 1 skipped",
		},
		{
			name:       "failed network policy alone does not fail diagnostics",
			stdout:     `{"version":"1.1","checks":[{"id":"daemon","status":"pass"},{"id":"global-network-policy","status":"fail"}],"summary":{"pass":1,"warn":0,"fail":1,"skip":0}}`,
			err:        errors.New("exit status 1"),
			wantStatus: StatusPass,
			wantText:   "1 passed, 0 warned, 0 failed, 0 skipped",
		},
		{name: "malformed", stdout: `{`, wantStatus: StatusFail, wantText: "could not be summarized"},
		{name: "previous envelope", stdout: `{"version":"1.0","checks":[],"summary":{"pass":1,"warn":0,"fail":0,"skip":0}}`, wantStatus: StatusFail, wantText: "could not be summarized"},
		{name: "missing checks", stdout: `{"version":"1.1","summary":{"pass":1,"warn":0,"fail":0,"skip":0}}`, wantStatus: StatusFail, wantText: "could not be summarized"},
		{name: "unknown check status counts as a warning", stdout: `{"version":"1.1","checks":[{"id":"daemon","status":"info"}]}`, wantStatus: StatusWarn, wantText: "0 passed, 1 warned, 0 failed, 0 skipped"},
		{name: "update notice after envelope", stdout: `{"version":"1.1","checks":[{"id":"daemon","status":"pass"}]}` + "\nDocker Sandboxes Update Available\n", wantStatus: StatusPass, wantText: "1 passed"},
		{name: "check without id", stdout: `{"version":"1.1","checks":[{"status":"pass"}]}`, wantStatus: StatusFail, wantText: "could not be summarized"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			commands := &fakeCommandRunner{outputs: []CommandOutput{{Stdout: []byte(test.stdout), Err: test.err}}}
			result := diagnosticsCheck{}.Run(context.Background(), compatibleEnvironment(commands))
			if result.Status != test.wantStatus || !strings.Contains(result.Summary, test.wantText) {
				t.Fatalf("result = %#v, want status %s containing %q", result, test.wantStatus, test.wantText)
			}
			if strings.Contains(result.Summary, "private") {
				t.Fatalf("summary reproduces individual check: %q", result.Summary)
			}
		})
	}
}

func TestDiagnosticsCheckProvidesNetworkPolicyResult(t *testing.T) {
	commands := &fakeCommandRunner{outputs: []CommandOutput{successfulOutput(fixture(t, "diagnose.json"))}}
	result := diagnosticsCheck{}.Run(context.Background(), compatibleEnvironment(commands))
	if result.Provides[FactNetworkPolicyStatus] != "pass" || result.Provides[FactNetworkPolicyMessage] != "initialized" {
		t.Fatalf("provides = %#v, want the global network policy diagnostic", result.Provides)
	}
}

func TestNetworkPolicyCheck(t *testing.T) {
	tests := []struct {
		name       string
		facts      map[Fact]string
		wantStatus Status
		wantText   string
	}{
		{name: "initialized", facts: policyFacts("pass", "initialized"), wantStatus: StatusPass, wantText: "global network policy: initialized"},
		{name: "warning", facts: policyFacts("warn", "not initialized"), wantStatus: StatusWarn, wantText: "global network policy: not initialized"},
		{name: "failure is at most a warning", facts: policyFacts("fail", "not initialized"), wantStatus: StatusWarn, wantText: "global network policy: not initialized"},
		{name: "skipped", facts: policyFacts("skip", "Skipped: Daemon failed"), wantStatus: StatusWarn, wantText: "could not be checked"},
		{name: "empty message", facts: policyFacts("pass", ""), wantStatus: StatusPass, wantText: "global network policy: initialized"},
		{name: "missing", facts: nil, wantStatus: StatusWarn, wantText: "could not be checked"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			environment := compatibleEnvironment(&fakeCommandRunner{})
			for fact, value := range test.facts {
				environment.Facts[fact] = value
			}
			result := networkPolicyCheck{}.Run(context.Background(), environment)
			if result.Status != test.wantStatus || !strings.Contains(result.Summary, test.wantText) {
				t.Fatalf("result = %#v, want status %s containing %q", result, test.wantStatus, test.wantText)
			}
			if result.Status == StatusWarn && !strings.Contains(result.Guidance, "sbx diagnose") {
				t.Fatalf("guidance = %q, want direction to sbx diagnose", result.Guidance)
			}
			if (networkPolicyCheck{}).Grade() != GradeAdvisory {
				t.Fatal("network policy check must be advisory")
			}
		})
	}
}

func TestKitSourcesCheck(t *testing.T) {
	tests := []struct {
		name         string
		output       CommandOutput
		wantStatus   Status
		wantText     string
		wantGuidance string
	}{
		{name: "restricted prefixes", output: kitSetting(`["docker.io/","github.com/docker/"]`, "default"), wantStatus: StatusPass, wantText: "restricted"},
		{name: "wildcard mixed with prefixes", output: kitSetting(`["docker.io/","*"]`, "default"), wantStatus: StatusWarn, wantText: "unrestricted"},
		{name: "local override", output: kitSetting(`["*"]`, "override"), wantStatus: StatusWarn, wantText: "local override", wantGuidance: "local"},
		{name: "environment", output: kitSetting(`["*"]`, "env"), wantStatus: StatusWarn, wantText: "environment", wantGuidance: "DOCKER_SANDBOXES_KIT_ALLOWED_SOURCES"},
		{name: "organisation managed", output: kitSetting(`["*"]`, "org"), wantStatus: StatusWarn, wantText: "organisation-managed", wantGuidance: "administrator"},
		{name: "similar value is not wildcard", output: kitSetting(`["github.com/*"]`, "override"), wantStatus: StatusPass, wantText: "restricted"},
		{name: "unreadable", output: CommandOutput{Err: errors.New("unavailable")}, wantStatus: StatusWarn, wantText: "could not be inspected"},
		{name: "malformed", output: successfulOutput(`{"key":"kit.allowedSources","value":"*","source":"default"}`), wantStatus: StatusWarn, wantText: "could not be inspected"},
		{name: "null value", output: successfulOutput(`{"key":"kit.allowedSources","value":null,"source":"default"}`), wantStatus: StatusWarn, wantText: "could not be inspected"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			commands := &fakeCommandRunner{outputs: []CommandOutput{test.output}}
			result := kitSourcesCheck{}.Run(context.Background(), compatibleEnvironment(commands))
			if result.Status != test.wantStatus || !strings.Contains(result.Summary, test.wantText) || !strings.Contains(result.Guidance, test.wantGuidance) {
				t.Fatalf("result = %#v, want status %s, summary %q, guidance %q", result, test.wantStatus, test.wantText, test.wantGuidance)
			}
		})
	}
}

func TestDefaultChecksAreInspectionOnly(t *testing.T) {
	commands := &fakeCommandRunner{
		path: "/fake/sbx",
		outputs: []CommandOutput{
			successfulOutput(fixture(t, "version.json")),
			successfulOutput(`{"version":"1.1","checks":[{"id":"daemon","status":"pass"},{"id":"global-network-policy","status":"pass","message":"initialized"}],"summary":{"pass":2,"warn":0,"fail":0,"skip":0}}`),
			kitSetting(`["docker.io/"]`, "default"),
		},
	}

	report := NewRunner(commands, compatibilityCheck{}, diagnosticsCheck{}, networkPolicyCheck{}, kitSourcesCheck{}).Run(context.Background())
	if report.Failed() {
		t.Fatalf("report unexpectedly failed: %#v", report)
	}

	want := [][]string{
		{"version", "--json"},
		{"diagnose", "--format", "json"},
		{"settings", "get", "--json", "kit.allowedSources"},
	}
	if !reflect.DeepEqual(commands.calls, want) {
		t.Fatalf("calls = %#v, want inspection-only calls %#v", commands.calls, want)
	}
	for _, call := range commands.calls {
		joined := strings.Join(call, " ")
		for _, mutation := range []string{" set ", " init ", " reset ", " start ", " setup ", " allow ", " deny "} {
			if strings.Contains(" "+joined+" ", mutation) {
				t.Fatalf("check invoked mutation command %q", joined)
			}
		}
	}
}

type fakeCommandRunner struct {
	path      string
	lookupErr error
	outputs   []CommandOutput
	calls     [][]string
}

func (r *fakeCommandRunner) Locate() (string, error) { return r.path, r.lookupErr }
func (r *fakeCommandRunner) Version(context.Context, string) CommandOutput {
	return r.run("version", "--json")
}
func (r *fakeCommandRunner) Diagnose(context.Context, string) CommandOutput {
	return r.run("diagnose", "--format", "json")
}
func (r *fakeCommandRunner) GetKitAllowedSources(context.Context, string) CommandOutput {
	return r.run("settings", "get", "--json", "kit.allowedSources")
}
func (r *fakeCommandRunner) run(args ...string) CommandOutput {
	r.calls = append(r.calls, append([]string(nil), args...))
	if len(r.outputs) == 0 {
		return CommandOutput{ExitCode: -1, Err: errors.New("unexpected command")}
	}
	output := r.outputs[0]
	r.outputs = r.outputs[1:]
	return output
}

func successfulOutput(stdout string) CommandOutput {
	return CommandOutput{Stdout: []byte(stdout), ExitCode: 0}
}

func compatibleEnvironment(sandboxes Inspector) Environment {
	return Environment{
		Sandboxes: sandboxes,
		Facts: map[Fact]string{
			FactSbxExecutable: "/fake/sbx",
			FactSbxCompatible: SupportedSbxMinimum,
		},
	}
}

func kitSetting(value, source string) CommandOutput {
	return successfulOutput(fmt.Sprintf(`{"key":"kit.allowedSources","value":%s,"type":"json","source":%q}`, value, source))
}

func versionOutput(version string) CommandOutput {
	return successfulOutput(fmt.Sprintf(`{"client":{"version":%q,"revision":"abc"},"server":{"state":"unavailable"}}`, version))
}

func policyFacts(status, message string) map[Fact]string {
	return map[Fact]string{FactNetworkPolicyStatus: status, FactNetworkPolicyMessage: message}
}

// fixture returns output recorded from sbx v0.54.1, with local paths redacted.
func fixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "sbx-0.54.1", name))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	return string(data)
}

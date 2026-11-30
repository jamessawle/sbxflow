package doctor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

const (
	// sbxflow supports exactly one Docker Sandboxes minor line so that it can
	// rely on that release's experimental environment interface. Widening the
	// range requires re-verifying the commands and outputs sbxflow depends on.
	SupportedSbxMinimum          = "v0.54.0"
	SupportedSbxMaximumExclusive = "v0.55.0"

	// globalNetworkPolicyDiagnostic is reported by its own advisory check
	// rather than in the aggregate diagnostic totals.
	globalNetworkPolicyDiagnostic = "global-network-policy"
)

var sbxVersionPattern = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)(-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)

type compatibilityCheck struct{}

func (compatibilityCheck) ID() string       { return "sbx-compatibility" }
func (compatibilityCheck) Grade() Grade     { return GradeRequired }
func (compatibilityCheck) Requires() []Fact { return nil }
func (compatibilityCheck) Run(ctx context.Context, environment Environment) Result {
	executable, err := environment.Sandboxes.Locate()
	if err != nil {
		return Result{
			Status:   StatusFail,
			Summary:  "sbx is not installed or is not executable",
			Guidance: "Install Docker Sandboxes and ensure `sbx` is available on PATH.",
		}
	}

	output := environment.Sandboxes.Version(ctx, executable)
	if output.Err != nil {
		return Result{
			Status:   StatusFail,
			Summary:  "sbx version could not be determined",
			Guidance: "Run `sbx version --json` and resolve the reported error.",
		}
	}

	version, ok := parseSbxVersion(string(output.Stdout))
	if !ok {
		return Result{
			Status:   StatusFail,
			Summary:  "sbx returned an unrecognized version",
			Guidance: fmt.Sprintf("Install a supported sbx version (%s to <%s).", SupportedSbxMinimum, SupportedSbxMaximumExclusive),
		}
	}

	if version.prerelease != "" {
		return Result{
			Status:   StatusFail,
			Summary:  fmt.Sprintf("sbx %s is a pre-release and is unsupported", version),
			Guidance: fmt.Sprintf("Install a released sbx version (%s to <%s).", SupportedSbxMinimum, SupportedSbxMaximumExclusive),
		}
	}

	if compareVersions(version, supportedMinimum()) < 0 || compareVersions(version, supportedMaximum()) >= 0 {
		return Result{
			Status: StatusFail,
			Summary: fmt.Sprintf(
				"sbx %s is unsupported; supported range is %s to <%s",
				version,
				SupportedSbxMinimum,
				SupportedSbxMaximumExclusive,
			),
			Guidance: "Install a supported Docker Sandboxes release.",
		}
	}

	return Result{
		Status:  StatusPass,
		Summary: fmt.Sprintf("sbx %s is compatible", version),
		Provides: map[Fact]string{
			FactSbxExecutable: executable,
			FactSbxCompatible: version.String(),
		},
	}
}

type diagnosticsCheck struct{}

func (diagnosticsCheck) ID() string   { return "docker-diagnostics" }
func (diagnosticsCheck) Grade() Grade { return GradeRequired }
func (diagnosticsCheck) Requires() []Fact {
	return []Fact{FactSbxExecutable, FactSbxCompatible}
}
func (diagnosticsCheck) Run(ctx context.Context, environment Environment) Result {
	output := environment.Sandboxes.Diagnose(ctx, environment.Facts[FactSbxExecutable])

	summary, err := decodeDiagnosticSummary(output.Stdout)
	if err != nil {
		return Result{
			Status:   StatusFail,
			Summary:  "Docker diagnostics could not be summarized",
			Guidance: "Run `sbx diagnose` for detailed results.",
		}
	}

	result := Result{
		Status: StatusPass,
		Summary: fmt.Sprintf(
			"%d passed, %d warned, %d failed, %d skipped",
			summary.Pass,
			summary.Warn,
			summary.Fail,
			summary.Skip,
		),
		Guidance: "Run `sbx diagnose` for detailed results.",
	}
	if summary.NetworkPolicy != nil {
		result.Provides = map[Fact]string{
			FactNetworkPolicyStatus:  summary.NetworkPolicy.Status,
			FactNetworkPolicyMessage: summary.NetworkPolicy.Message,
		}
	}
	if summary.Fail > 0 {
		result.Status = StatusFail
	} else if summary.Warn > 0 {
		result.Status = StatusWarn
	}
	return result
}

type diagnosticSummary struct {
	Pass int
	Warn int
	Fail int
	Skip int
	// NetworkPolicy is Docker's global network policy check, if reported.
	NetworkPolicy *diagnosticCheck
}

type diagnosticCheck struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

// decodeDiagnosticSummary totals the individual checks of the sbx 0.54
// diagnostic envelope, excluding the global network policy check, which is
// returned separately.
func decodeDiagnosticSummary(data []byte) (diagnosticSummary, error) {
	var envelope struct {
		Version string             `json:"version"`
		Checks  *[]diagnosticCheck `json:"checks"`
	}
	if err := decodeLeadingJSON(data, &envelope); err != nil {
		return diagnosticSummary{}, err
	}
	if envelope.Version != "1.1" || envelope.Checks == nil {
		return diagnosticSummary{}, fmt.Errorf("unsupported diagnostic envelope")
	}
	var summary diagnosticSummary
	for _, check := range *envelope.Checks {
		if check.ID == "" {
			return diagnosticSummary{}, fmt.Errorf("diagnostic check without id")
		}
		if check.ID == globalNetworkPolicyDiagnostic {
			policy := check
			summary.NetworkPolicy = &policy
			continue
		}
		switch check.Status {
		case "pass":
			summary.Pass++
		case "warn":
			summary.Warn++
		case "fail":
			summary.Fail++
		case "skip":
			summary.Skip++
		default:
			// A status this release does not know is not a failure, but it
			// deserves the user's attention.
			summary.Warn++
		}
	}
	return summary, nil
}

type networkPolicyCheck struct{}

func (networkPolicyCheck) ID() string   { return "network-policy" }
func (networkPolicyCheck) Grade() Grade { return GradeAdvisory }
func (networkPolicyCheck) Requires() []Fact {
	return []Fact{FactSbxExecutable, FactSbxCompatible}
}

// Run reports Docker's own global network policy diagnostic, supplied by the
// diagnostics check. Whatever Docker reports, the result is at most a warning.
func (networkPolicyCheck) Run(_ context.Context, environment Environment) Result {
	status, reported := environment.Facts[FactNetworkPolicyStatus]
	message := environment.Facts[FactNetworkPolicyMessage]
	if message == "" {
		message = "needs attention"
		if status == "pass" {
			message = "initialized"
		}
	}
	switch {
	case reported && status == "pass":
		return Result{Status: StatusPass, Summary: "global network policy: " + message}
	case reported && (status == "warn" || status == "fail"):
		return Result{
			Status:   StatusWarn,
			Summary:  "global network policy: " + message,
			Guidance: "Run `sbx diagnose` for details and remediation.",
		}
	default:
		return Result{
			Status:   StatusWarn,
			Summary:  "global network policy could not be checked",
			Guidance: "Run `sbx diagnose` to inspect global network policy state.",
		}
	}
}

type kitSourcesCheck struct{}

func (kitSourcesCheck) ID() string   { return "kit-sources" }
func (kitSourcesCheck) Grade() Grade { return GradeAdvisory }
func (kitSourcesCheck) Requires() []Fact {
	return []Fact{FactSbxExecutable, FactSbxCompatible}
}
func (kitSourcesCheck) Run(ctx context.Context, environment Environment) Result {
	output := environment.Sandboxes.GetKitAllowedSources(ctx, environment.Facts[FactSbxExecutable])
	if output.Err != nil {
		return kitSourcesInspectionWarning()
	}

	setting, err := decodeKitSources(output.Stdout)
	if err != nil {
		return kitSourcesInspectionWarning()
	}

	source := describeSettingSource(setting.Source)
	for _, value := range setting.Value {
		if value == "*" {
			return Result{
				Status:   StatusWarn,
				Summary:  fmt.Sprintf("remote kit sources are unrestricted (source: %s)", source),
				Guidance: kitSourcesGuidance(setting.Source),
			}
		}
	}

	return Result{
		Status:  StatusPass,
		Summary: fmt.Sprintf("remote kit sources are restricted (source: %s)", source),
	}
}

type kitSourcesSetting struct {
	Value  []string
	Source string
}

func decodeKitSources(data []byte) (kitSourcesSetting, error) {
	var envelope struct {
		Key    string          `json:"key"`
		Value  json.RawMessage `json:"value"`
		Source string          `json:"source"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return kitSourcesSetting{}, err
	}
	if envelope.Key != "kit.allowedSources" || len(envelope.Value) == 0 || envelope.Source == "" {
		return kitSourcesSetting{}, fmt.Errorf("unsupported kit source setting")
	}
	var value []string
	if err := json.Unmarshal(envelope.Value, &value); err != nil {
		return kitSourcesSetting{}, err
	}
	if value == nil {
		return kitSourcesSetting{}, fmt.Errorf("missing kit source value")
	}
	return kitSourcesSetting{Value: value, Source: envelope.Source}, nil
}

func kitSourcesInspectionWarning() Result {
	return Result{
		Status:   StatusWarn,
		Summary:  "remote kit source restrictions could not be inspected",
		Guidance: "Run `sbx settings get --json kit.allowedSources` to inspect the effective value.",
	}
}

func describeSettingSource(source string) string {
	switch strings.ToLower(source) {
	case "override", "local":
		return "local override"
	case "env", "environment":
		return "environment"
	case "org", "organization", "organisation", "remote", "managed":
		return "organisation-managed"
	case "default":
		return "default"
	default:
		return source
	}
}

func kitSourcesGuidance(source string) string {
	switch describeSettingSource(source) {
	case "local override":
		return "Narrow or unset the local `kit.allowedSources` override."
	case "environment":
		return "Narrow or unset `DOCKER_SANDBOXES_KIT_ALLOWED_SOURCES`."
	case "organisation-managed":
		return "Ask your Docker Sandboxes administrator to restrict the allowed sources."
	default:
		return "Restrict `kit.allowedSources` to trusted publisher prefixes."
	}
}

type semanticVersion struct {
	major int
	minor int
	patch int
	// prerelease keeps the leading hyphen, and is empty for a released
	// version. Build metadata is discarded because it carries no precedence.
	prerelease string
}

func (v semanticVersion) String() string {
	return fmt.Sprintf("v%d.%d.%d%s", v.major, v.minor, v.patch, v.prerelease)
}

func parseSbxVersion(output string) (semanticVersion, bool) {
	var envelope struct {
		Client struct {
			Version string `json:"version"`
		} `json:"client"`
	}
	if err := decodeLeadingJSON([]byte(output), &envelope); err != nil {
		return semanticVersion{}, false
	}
	matches := sbxVersionPattern.FindStringSubmatch(envelope.Client.Version)
	if len(matches) != 5 {
		return semanticVersion{}, false
	}
	components := make([]int, 3)
	for index, match := range matches[1:4] {
		component, err := strconv.Atoi(match)
		if err != nil {
			return semanticVersion{}, false
		}
		components[index] = component
	}
	return semanticVersion{major: components[0], minor: components[1], patch: components[2], prerelease: matches[4]}, true
}

func compareVersions(left, right semanticVersion) int {
	leftComponents := []int{left.major, left.minor, left.patch}
	rightComponents := []int{right.major, right.minor, right.patch}
	for index := range leftComponents {
		if leftComponents[index] < rightComponents[index] {
			return -1
		}
		if leftComponents[index] > rightComponents[index] {
			return 1
		}
	}
	return 0
}

func supportedMinimum() semanticVersion { return semanticVersion{major: 0, minor: 54, patch: 0} }
func supportedMaximum() semanticVersion { return semanticVersion{major: 0, minor: 55, patch: 0} }

// decodeLeadingJSON decodes the first JSON document in data. Docker Sandboxes
// may print an update notice after machine-readable output, so trailing text
// is ignored.
func decodeLeadingJSON(data []byte, value any) error {
	return json.NewDecoder(bytes.NewReader(data)).Decode(value)
}

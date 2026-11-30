## MODIFIED Requirements

### Requirement: Doctor checks sbx compatibility

The `doctor` command SHALL identify whether `sbx` is executable and whether its
version falls within the range supported by sbxflow. The supported range SHALL
be exactly one Docker Sandboxes minor release line, and the version SHALL be
read from Docker Sandboxes' machine-readable version output rather than from
its human-readable version line.

#### Scenario: sbx is unavailable

- **WHEN** `sbx` cannot be found or executed
- **THEN** the command reports the unavailable installation as a failure
- **AND** exits with a non-zero status

#### Scenario: sbx version is unsupported

- **WHEN** the installed `sbx` version is outside sbxflow's supported range
- **THEN** the command reports the installed and supported versions
- **AND** exits with a non-zero status

#### Scenario: sbx version is compatible

- **WHEN** the installed `sbx` version is within sbxflow's supported range
- **THEN** the command reports the installation as compatible

#### Scenario: Version is read without the daemon

- **WHEN** the Docker Sandboxes daemon is not running
- **THEN** the command still determines the installed client version from the
  machine-readable version output

#### Scenario: Supported range is a single minor line

- **WHEN** the installed `sbx` version has the supported major and minor
  version with any patch version
- **THEN** the command reports the installation as compatible
- **AND** any other minor version is reported as unsupported

### Requirement: Docker diagnostics are summarized

The `doctor` command SHALL run Docker Sandboxes' machine-readable diagnostics
and report only their aggregate passed, warned, failed, and skipped totals.
Docker's individual check names, details, and remediation messages SHALL NOT be
reproduced by sbxflow. The totals SHALL exclude Docker's global network policy
check, which `doctor` reports separately as an advisory result.

#### Scenario: Diagnostics complete successfully

- **WHEN** `sbx diagnose` returns a supported summary with no failed checks
- **THEN** the command reports the aggregate totals
- **AND** directs the user to `sbx diagnose` for detailed results

#### Scenario: Docker diagnostics contain failures

- **WHEN** the diagnostic summary contains one or more failed checks
- **THEN** the command reports the aggregate totals without reproducing the
  individual failures
- **AND** exits with a non-zero status

#### Scenario: Only the global network policy check fails

- **WHEN** the global network policy check is the only failed diagnostic check
- **THEN** the aggregate totals exclude it
- **AND** the command does not exit with a non-zero status because of it

#### Scenario: Diagnostic output cannot be summarized

- **WHEN** `sbx diagnose` cannot be executed or its output does not contain a
  supported summary
- **THEN** the command reports that Docker diagnostics could not be summarized
- **AND** directs the user to run `sbx diagnose`
- **AND** exits with a non-zero status

## ADDED Requirements

### Requirement: Global network policy diagnostic is advisory

The `doctor` command SHALL report Docker Sandboxes' own global network policy
diagnostic as an advisory result. The result SHALL never be more severe than a
warning, whatever status Docker reports, and `doctor` SHALL NOT query policy
listings that require a Docker sign-in.

#### Scenario: Global policy is initialized

- **WHEN** Docker's global network policy diagnostic passes
- **THEN** the command reports the policy check as passed

#### Scenario: Global policy diagnostic reports a problem

- **WHEN** Docker's global network policy diagnostic warns or fails
- **THEN** the command reports a warning that directs the user to
  `sbx diagnose`
- **AND** the warning does not cause a non-zero exit status

#### Scenario: Global policy cannot be checked

- **WHEN** Docker's global network policy diagnostic is skipped, missing, or
  the diagnostic output cannot be decoded
- **THEN** the command warns that the global network policy could not be
  checked

## REMOVED Requirements

### Requirement: Global network policy initialization is checked

**Reason**: Docker Sandboxes 0.54 diagnoses global network policy
initialization itself, and the policy listing that sbxflow parsed requires a
Docker sign-in.

**Migration**: `doctor` reports Docker's global network policy diagnostic
through the advisory requirement "Global network policy diagnostic is
advisory". Organisation-managed policy is no longer identified separately.

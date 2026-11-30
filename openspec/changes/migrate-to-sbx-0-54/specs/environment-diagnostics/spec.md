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

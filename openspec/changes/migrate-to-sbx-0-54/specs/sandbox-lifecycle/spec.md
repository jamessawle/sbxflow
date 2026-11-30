## ADDED Requirements

### Requirement: Environment records are stable per project and sandbox

sbxflow SHALL write the Docker Sandboxes environment document that it
generates to one stable, owner-only location per project directory and
sandbox name, so that commands for one sandbox never read another sandbox's
document. The
location SHALL be in the user's configuration directory, outside the
repository and every mounted workspace, so that Docker Sandboxes' recorded plan
approval persists across lifecycle commands. Teardown SHALL remove a sandbox
using the recorded document for its project, and SHALL delete the record after
successful removal.

#### Scenario: Repeated up reuses the approved environment

- **WHEN** a user runs `up` again for a project whose environment plan was
  already approved and whose generated document is unchanged
- **THEN** sbxflow passes Docker Sandboxes the same environment file path
- **AND** Docker Sandboxes does not ask for approval again

#### Scenario: Sandboxes in one project have separate records

- **WHEN** environment records exist for two sandbox names in one project
  directory
- **THEN** removing one sandbox uses only that sandbox's record
- **AND** the other sandbox's record is unchanged

#### Scenario: Renamed sandbox needs a fresh approval

- **WHEN** a user renames `sandbox.name` and runs `up`
- **THEN** sbxflow uses a new record for the new name
- **AND** Docker Sandboxes asks for approval of that record

#### Scenario: Worktrees have separate records

- **WHEN** the same repository is checked out in two directories
- **THEN** each directory uses its own environment record and approval

#### Scenario: Destroy removes using the record

- **WHEN** `destroy` targets an existing sandbox whose project has an
  environment record with the declared name
- **THEN** sbxflow asks Docker Sandboxes to remove the environment described by
  that record
- **AND** deletes the record after the removal succeeds

#### Scenario: Existing sandbox has no record

- **WHEN** removal targets an existing sandbox but its project has no
  environment record, or the record describes a different sandbox name
- **THEN** sbxflow does not remove the sandbox
- **AND** reports that it can be removed with `sbx rm <name>`
- **AND** exits with a non-zero status

#### Scenario: Record location is inside the workspace

- **WHEN** the record location resolves inside the mounted workspace
- **THEN** sbxflow refuses to write the record and reports the placement error

### Requirement: Agent kits supply the sandbox agent

When `sandbox.agent` is a kit reference, sbxflow SHALL resolve the kit through
Docker Sandboxes when it creates the sandbox, SHALL require it to be a named
sandbox kit, and SHALL declare it first among the environment's kits, with the
environment's agent set to that kit's name. Commands for an existing sandbox
SHALL reuse its environment record and SHALL NOT resolve the kit again. When no
record exists for that sandbox, the command SHALL resolve the kit once to write
the record.

#### Scenario: Agent kit is a sandbox kit

- **WHEN** `up` creates a sandbox whose agent is a sandbox kit reference
- **THEN** the environment lists the kit before the selected kits
- **AND** names the kit's agent in its agent field

#### Scenario: Agent kit is not a sandbox kit

- **WHEN** the agent reference resolves to a mixin or an unnamed kit
- **THEN** `up` reports the invalid `sandbox.agent` kit
- **AND** does not create a sandbox

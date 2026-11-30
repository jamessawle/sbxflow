## ADDED Requirements

### Requirement: Agent may be a pinned sandbox kit reference

`sandbox.agent` SHALL accept either a built-in Docker Sandboxes agent name or a
pinned reference to the sandbox kit that supplies the agent. A reference SHALL
be an OCI reference pinned to a tag other than `latest` or to a `sha256`
digest, a `git+https://` or `git+ssh://` reference with a `#ref=` fragment, or
a clean absolute local path. The reference's source SHALL contribute to the
derived kit-source trust exactly as a selected kit from that kind of source
does.

#### Scenario: Pinned OCI agent kit

- **WHEN** a declaration sets `sandbox.agent` to `docker.io/sbx/codex:0.172.0`
- **THEN** validation accepts the agent
- **AND** the derived allowed sources trust it through `docker.io/`

#### Scenario: Git agent kit

- **WHEN** a declaration sets `sandbox.agent` to a `git+https://` reference
  with a `#ref=` fragment
- **THEN** validation accepts the agent
- **AND** the derived allowed sources include its repository

#### Scenario: Local agent kit

- **WHEN** a declaration sets `sandbox.agent` to a clean absolute path
- **THEN** validation accepts the agent
- **AND** the derived trust allows local kits

#### Scenario: Unpinned agent kit

- **WHEN** a declaration sets `sandbox.agent` to an OCI reference without a
  tag, with the `latest` tag, or to a Git reference without `#ref=`
- **THEN** validation reports the invalid `sandbox.agent` value

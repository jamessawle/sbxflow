## Why

sbxflow pins exactly one Docker Sandboxes minor line so it can use as much of
the platform as possible. It currently accepts only `sbx` 0.39.x, while the
current release is v0.54.1, so `sbxflow doctor` fails for anyone on a current
install (#114). Between 0.39 and 0.54 several commands, flags, and
machine-readable outputs that sbxflow depends on changed. Environment
approval is now recorded per env-file path, and environment removal now
matches the sandbox by name, agent, and workspace. Together these break
sbxflow's temporary env files and its name-only teardown.

## What Changes

- **BREAKING**: require Docker Sandboxes 0.54.x (v0.54.0 inclusive to v0.55.0
  exclusive) and stop accepting 0.39.x. There is no version range and no
  branching on the `sbx` version.
- Read the `sbx` version from `sbx version --json` (`client.version`).
- Invoke `sbx diagnose --format json` and accept its `1.1` envelope.
- Report diagnose's `global-network-policy` check as doctor's advisory
  `network-policy` result. It is never worse than a warning, and it is
  excluded from the `docker-diagnostics` totals. Doctor no longer queries
  `sbx policy ls`, which requires sign-in.
- Decode the 0.54 `sbx ls --json` listing, which is a top-level array.
- Validate local kits with `sbx kit validate --offline`.
- Pass the global `--no-input` flag to every `sbx` invocation that does not
  use the user's terminal. Never pass `--force` to `env create` or `env run`.
- Write the generated environment document to a stable, owner-only,
  per-project path in the user's configuration directory, outside the
  repository. Docker's plan approval therefore persists across `up`
  invocations. Teardown removes the sandbox using the same recorded document.
- **BREAKING**: remove `gemini` from the `sandbox.agent` enumeration, because
  Docker Sandboxes 0.53 retired that agent.
- **BREAKING**: `destroy` and `up --recreate` cannot remove an existing sandbox
  that has no sbxflow environment record, such as one created by an earlier
  sbxflow. They report how to remove it with `sbx rm`.
- Let `sandbox.agent` be a pinned sandbox kit reference, such as
  `docker.io/sbx/codex:0.172.0`, as well as a built-in name. This is how to
  pin an agent version on 0.54, and it replaces the removed `harness/codex`
  kit.
- Move the repository and its examples to v3 kits (`docker.io/sbx/mise` and
  `sbx-kits` v2026.11.01). 0.54 cannot mix v3 built-in agents with v1/v2 kits.
- Keep sbxflow's own in-sandbox `hooks.initialize`, sandbox-scoped
  `network.allowedHosts`, and process-scoped kit-source trust. 0.54 has no
  native equivalent with the same semantics.
- Record native 0.54 capabilities as follow-up issues, including `sbx env plan`
  for drift detection (#39, #40) and compute resources (#100).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `environment-diagnostics`: The compatibility check reads the machine-readable
  version and accepts exactly one minor line. Network policy is reported from
  Docker's diagnostics and is always advisory.
- `sandbox-lifecycle`: Generated environment records are stable per project
  and sandbox
  and are used for teardown.
- `configuration-validation`: `sandbox.agent` may be a pinned sandbox kit
  reference.

## Impact

- `internal/application/doctor`: version parsing, range, diagnostic decoding,
  and the network-policy check.
- `internal/ports/sandbox`: removal requests carry the workspace, and the
  Inspector port no longer lists policies.
- `internal/adapters/outbound/sbx`: the listing decoder, `--no-input`,
  offline kit validation, and stable environment records.
- `schema/sbxflow.schema.json`, the README, and the specs.
- Users must upgrade to `sbx` 0.54.x, and they should destroy sandboxes created
  by an earlier sbxflow before upgrading.

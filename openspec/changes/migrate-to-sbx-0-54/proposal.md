## Why

sbxflow pins exactly one Docker Sandboxes minor line so it can use as much of
the platform as possible. It currently accepts only `sbx` 0.39.x, while the
current release is v0.54.1, so `sbxflow doctor` fails for anyone on a current
install (#114). Between 0.39 and 0.54 several commands, flags, and
machine-readable outputs that sbxflow depends on changed, and Docker
Sandboxes gained native environment-file features that overlap with work
sbxflow does itself.

## What Changes

- **BREAKING**: require Docker Sandboxes 0.54.x (v0.54.0 inclusive to v0.55.0
  exclusive) and stop accepting 0.39.x. There is no version range and no
  branching on the `sbx` version.
- Read the `sbx` version from `sbx version --json` (`client.version`) instead
  of matching the human-readable line, whose format changed from
  `sbx version: v0.39.0` to `sbx version v0.54.1 <commit>`.
- Invoke `sbx diagnose --format json`, because the `--output` flag was removed
  in 0.48, and accept the 0.54 diagnostic envelope (`"version": "1.1"`).
- Decode the 0.48+ `sbx ls --json` listing, which is now a top-level array
  rather than a `{"sandboxes": [...]}` object.
- Run `sbx kit validate --offline` for local kit validation, so validation does
  not depend on the daemon, a sign-in, or persistent kit policy that sbxflow
  already derives itself.
- Make the non-prompting contract explicit: commands that sbxflow runs without
  a terminal (`env exec`, inspection, doctor queries) pass the global
  `--no-input` flag so that they fail with guidance instead of waiting for an
  answer. Commands that sbxflow attaches to the user's terminal (`env create`,
  `env run`, and `env rm` without `--force`) keep Docker's interactive plan and
  removal approval.
- Replace doctor's own global network-policy query with the native
  `global-network-policy` check reported by `sbx diagnose`, provided the
  verification spike confirms that it grades an uninitialised policy as a
  warning.
- **BREAKING**: remove `gemini` from the `sandbox.agent` enumeration, because
  Docker Sandboxes 0.53 retired that agent.
- Keep sbxflow's own implementations where 0.54 has no equivalent native
  feature with the same semantics: in-sandbox `hooks.initialize`, sandbox-scoped
  `network.allowedHosts`, process-scoped kit-source trust, and identity-only
  teardown.
- Record the native 0.54 capabilities that sbxflow does not use yet as
  follow-up issues, including `sbx env plan` for drift detection (#39, #40)
  and compute resources (#100).
- Update the README compatibility statement, doctor guidance, and the
  repository's kit pins if the spike shows they are incompatible.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `environment-diagnostics`: The compatibility check reads the machine-readable
  `sbx` version and accepts exactly one supported minor line.

## Impact

- `internal/application/doctor`: version parsing, compatibility constants,
  diagnostic envelope decoding, and possibly removing the network-policy check.
- `internal/adapters/outbound/sbx`: version, diagnose, listing, kit validation,
  and `--no-input` invocation changes.
- `schema/sbxflow.schema.json` and the declaration tests: the agent enumeration.
- README, the `environment-diagnostics` spec, and executable tests.
- Requires Docker Sandboxes 0.54.x. Users on 0.39.x must upgrade `sbx`, and
  existing sandboxes may need recreation if the spike shows that 0.39-created
  environments are not adopted.

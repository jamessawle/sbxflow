## Context

See [proposal.md](proposal.md) for the motivation. The previous backend change
(`archive/2026-08-28-use-sbx-environments-backend`) moved lifecycle commands
onto `sbx env` for 0.39.x. It also kept three controls that 0.39 could not
express natively: standalone sandbox-scoped network rules, process-scoped
kit-source trust, and identity-only teardown.

This design lists every place sbxflow touches `sbx` and records the 0.54
evidence for each one. Each item gets a recommendation:

- **migrate**: move to the native 0.54 feature or the new interface.
- **keep**: the current approach still works and 0.54 offers no native
  equivalent with the same semantics.
- **drop**: remove the sbxflow feature.

The work stays inside the existing architecture, so no new package or
dependency direction is introduced.

## Goals / Non-Goals

**Goals:**

- Support Docker Sandboxes 0.54.x only, with no version range or version
  branching.
- Move sbxflow-owned behavior onto native 0.54 features when their scope,
  persistence, approval, and failure semantics match.
- Never leave a subprocess waiting for input that sbxflow cannot provide.

**Non-Goals:**

- Adopting new native capabilities that sbxflow does not offer today. These are
  listed as follow-up issues below.
- Exposing `sbxenv.yaml` as a second public declaration format.
- Supporting 0.39.x and 0.54.x simultaneously.

## Evidence sources

| Key      | Source                                                                                                                                                                                                                                       |
| -------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `[L]`    | Read-only run against local `sbx` v0.54.1 (`version`, `version --json`, `diagnose --format json`, `diagnose --output json`, `env plan`). The daemon was stopped and no user was signed in, so `ls` and `policy ls` returned `not signed in`. |
| `[H]`    | `sbx <command> --help` on v0.54.1                                                                                                                                                                                                            |
| `[D]`    | <https://docs.docker.com/ai/sandboxes/configuration/environment-files/> and <https://docs.docker.com/reference/cli/sbx/>                                                                                                                     |
| `[RN x]` | Release notes for version x: <https://docs.docker.com/ai/sandboxes/release-notes/> (0.51–0.54) and <https://github.com/docker/sbx-releases/releases> (0.42–0.50; no stable 0.40, 0.41, or 0.44 releases were published)                      |
| `[B]`    | String present in the v0.54.1 `sbx` binary. This shows that a name still exists, not how it behaves.                                                                                                                                         |

## Migration table

| #   | Touchpoint                                                                 | sbxflow today                                                                                                                 | Breaks on 0.54?                                                                                                                                                                                                                                                              | Native 0.54 alternative                                                                                                                         | Same semantics?                                                                                                                                                                                                                                                            | Recommendation                                                                                              | Source                                          |
| --- | -------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------- | ----------------------------------------------- |
| 1   | Version detection (`doctor` sbx-compatibility)                             | `sbx version`; regex `^sbx version:\s*v…`                                                                                     | **Yes.** Output is `sbx version v0.54.1 3df896d…`, with no colon and a trailing commit                                                                                                                                                                                       | `sbx version --json` returns `{"client":{"version":"v0.54.1","revision":…},"server":{…}}` and exits 0 when the daemon is stopped                | Yes. It is client-only and reports the daemon as `server.state`                                                                                                                                                                                                            | **Migrate** to `version --json` and `client.version`                                                        | `[L]`, `[RN 0.42]`                              |
| 2   | Supported range                                                            | `v0.39.0` to `<v0.40.0`                                                                                                       | **Yes.** v0.54.1 is rejected                                                                                                                                                                                                                                                 | Not applicable                                                                                                                                  | Not applicable                                                                                                                                                                                                                                                             | **Migrate** to `v0.54.0` to `<v0.55.0`                                                                      | `[L]`, issue #114                               |
| 3   | `sbx env create <file>` (stdin attached)                                   | Renders a private `.sbxenv.yaml` and runs it interactively                                                                    | The command still exists. Plan approval is new: since 0.42 the first apply asks once, and later applies are silent until the plan changes. Since 0.48 a prompt without a TTY exits 1 instead of hanging                                                                      | `--force` approves for that invocation without recording consent. `--no-input` fails and prints the command to run                              | Docker owns consent, as it already does for `destroy`                                                                                                                                                                                                                      | **Keep** interactive. Do not pass `--force`                                                                 | `[H]`, `[L]` env plan, `[D]`, `[RN 0.42, 0.48]` |
| 4   | `sbx env run <file>` (stdin attached)                                      | Interactive entry                                                                                                             | Not broken. It now adopts a matching sandbox (0.51). A detached run does not start `cmd`                                                                                                                                                                                     | Same command                                                                                                                                    | Yes                                                                                                                                                                                                                                                                        | **Keep**                                                                                                    | `[H]`, `[RN 0.51]`                              |
| 5   | `sbx env exec <file> -- <argv>` (stdin detached)                           | Runs `hooks.initialize` commands inside the sandbox                                                                           | Syntax unchanged (`[PATH...] -- COMMAND`). Exits 125 if it cannot run. It prompts to create a missing sandbox, but only on a TTY                                                                                                                                             | `--no-input` guarantees that it never prompts                                                                                                   | Yes                                                                                                                                                                                                                                                                        | **Keep**, and add global `--no-input`                                                                       | `[H]`, `[RN 0.50, 0.51]`                        |
| 6   | `sbx env rm [--force] <identity file>`                                     | Removal and rollback use a name-only document (agent `shell` and a private empty workspace)                                   | Without `--force` it confirms, since 0.45, which matches the README's statement that Docker owns confirmation. Since 0.43 it detects name conflicts with sandboxes created outside `sbx env`. Whether a mismatched identity document still removes by name is **unverified** | `--prune-bindings` and the `preRemove` lifecycle are not used                                                                                   | Unknown until the spike                                                                                                                                                                                                                                                    | **Keep**, then confirm in the spike                                                                         | `[H]`, `[RN 0.43, 0.45]`                        |
| 7   | Rendered file path                                                         | Explicit file path `<tmp>/.sbxenv.yaml`                                                                                       | Not broken. A file path selects that file, and explicit paths skip `~/.sbxenv.yaml` defaults. Since 0.42 only directory paths look for `sbxenv.yaml`                                                                                                                         | Not applicable                                                                                                                                  | Yes. User defaults cannot leak into sbxflow sandboxes                                                                                                                                                                                                                      | **Keep**. The spike must confirm that approval is keyed by environment name, not by the temporary file path | `[H]`, `[RN 0.42]`                              |
| 8   | Kit-source trust (`DOCKER_SANDBOXES_KIT_ALLOWED_SOURCES`, `…_ALLOW_LOCAL`) | Process-scoped environment overrides on create, run, and exec                                                                 | Both names are still in the binary. Since 0.51 built-in agents resolve to `docker.io/sbx/<agent>:latest` kits, and whether a restrictive allow list must include them is **unverified**                                                                                      | None. The env-file schema has no allowed-sources field                                                                                          | Not applicable                                                                                                                                                                                                                                                             | **Keep**. The spike checks built-in agent kits                                                              | `[B]`, `[D]`, `[RN 0.51]`                       |
| 9   | State inspection `sbx ls --json`                                           | Decodes `{"sandboxes":[{name,status}]}`                                                                                       | **Yes.** Since 0.48 the output is a top-level array with snake_case fields, and the old envelope fails decoding. This was not observed live because no user was signed in                                                                                                    | `sbx inspect NAME --json` (0.53 adds ID and creation time)                                                                                      | `inspect` behaviour for a missing name is undocumented                                                                                                                                                                                                                     | **Migrate** the decoder to the array and keep `ls`                                                          | `[RN 0.48]`, `[H]`                              |
| 10  | Existence `sbx ls --quiet`                                                 | Name-per-line                                                                                                                 | No. `-q` still prints names only                                                                                                                                                                                                                                             | Not applicable                                                                                                                                  | Yes                                                                                                                                                                                                                                                                        | **Keep**, and add `--no-input`                                                                              | `[H]`                                           |
| 11  | `sbx stop NAME`                                                            | `down`                                                                                                                        | No                                                                                                                                                                                                                                                                           | Not applicable                                                                                                                                  | Yes                                                                                                                                                                                                                                                                        | **Keep**                                                                                                    | `[H]`                                           |
| 12  | `network.allowedHosts` → `sbx policy allow network --sandbox NAME`         | Runs after create and before initialization. Failure rolls back                                                               | No. Syntax unchanged. Rules are global by default and sandbox-scoped with `--sandbox`. An opposite decision in the same scope is refused                                                                                                                                     | None for allow rules. The env file has no network field. `sbx create --deny-network` is deny-only. Kits can declare allow lists                 | Not applicable                                                                                                                                                                                                                                                             | **Keep**                                                                                                    | `[H]`, `[D]`                                    |
| 13  | `hooks.initialize`                                                         | Commands run **inside the sandbox** through `env exec`, once after creation. Failure removes the sandbox                      | No                                                                                                                                                                                                                                                                           | Env-file `lifecycle.initialize` / `postCreate`                                                                                                  | **No.** Lifecycle commands run **on the host** with the user's privileges. `initialize` runs on every create _and_ run. Host commands need approval on every invocation unless `env.rememberHostCommands` is set. A failure stops the phase, and no rollback is documented | **Keep**                                                                                                    | `[D]`, `[H]` env, `[RN 0.42]`                   |
| 14  | `workspace.mode: direct \| clone`                                          | Rendered as `workspace: path` or `{path, clone: true}`                                                                        | Not broken. Since 0.54 clone-mode Git uses the daemon socket, and `sbx setup ssh` must be rerun. The `clone.legacyTcpRemote` setting exists                                                                                                                                  | `--clone` flag on env commands                                                                                                                  | Same field                                                                                                                                                                                                                                                                 | **Keep**. The spike checks the `git fetch sandbox-<name>` workflow                                          | `[D]`, `[RN 0.54]`                              |
| 15  | `kits` (git, oci, local sources) rendered to `kits:`                       | Ordered references                                                                                                            | Format not broken. Since 0.45, V3 kits cannot be combined with V1 or V2 kits. Whether the repository pins (`sbx-kits` v2026.08.03, contrib v0.16.0) work on 0.54 is **unverified**                                                                                           | `kits[].args` and `--kit-arg`                                                                                                                   | Not applicable                                                                                                                                                                                                                                                             | **Keep**. The spike checks the pins                                                                         | `[D]`, `[RN 0.45]`                              |
| 16  | `sandbox.agent` enum                                                       | Includes `gemini`                                                                                                             | **Yes.** `gemini` was retired in 0.53 and does not appear in `sbx create --help`. `devin` was added                                                                                                                                                                          | Not applicable                                                                                                                                  | Not applicable                                                                                                                                                                                                                                                             | **Drop** `gemini` (breaking for the schema). `devin` becomes a follow-up issue                              | `[H]` create, `[RN 0.53]`                       |
| 17  | `validate` → `sbx kit validate PATH`                                       | Local kits are validated through the daemon                                                                                   | Not broken. Since 0.49 `--offline` skips the daemon-backed policy (`allowedSources`, `allowLocalKits`, `requireSignature`)                                                                                                                                                   | `kit validate --offline`                                                                                                                        | Validation stops enforcing persistent policy, which sbxflow derives and passes per process anyway                                                                                                                                                                          | **Migrate** to `--offline`                                                                                  | `[H]`, `[RN 0.49]`                              |
| 18  | `doctor` docker-diagnostics: `sbx diagnose --output json`                  | Requires `"version":"1.0"` and `summary.{pass,warn,fail,skip}`                                                                | **Yes, twice.** `--output` is an unknown flag (renamed `--format` in 0.48), and the envelope is now `"version":"1.1"`. The summary shape is unchanged. The command exits 1 when a check fails but still writes JSON                                                          | Same command                                                                                                                                    | Yes                                                                                                                                                                                                                                                                        | **Migrate** to `--format json` and accept `1.1` only                                                        | `[L]`, `[RN 0.48]`                              |
| 19  | `doctor` network-policy: `sbx policy ls --json --include-inactive`         | Parses `rules[]` (`policy_id`, `scope`, `resource_type`, `origin`, `status`) and reports org-managed, initialised, or warning | The flags still exist. The JSON shape is **unverified** live (no user was signed in), but its field names are still in the binary                                                                                                                                            | `sbx diagnose` check `global-network-policy` (0.49.1). The id appears in `[L]` output, but the check was skipped because the daemon was stopped | Partly. Diagnose reports it inside the aggregate, but does not separate org-managed from local policy, and its grade is **unverified**                                                                                                                                     | **Migrate** (drop sbxflow's check) if the spike shows a warning grade. Otherwise keep                       | `[H]`, `[L]`, `[B]`, `[RN 0.49]`                |
| 20  | `doctor` kit-sources: `sbx settings get --json kit.allowedSources`         | Parses `{key, value, source}`                                                                                                 | `--json` still returns "the complete setting record, including its source". The exact shape is **unverified**, because `settings get` is outside the permitted read-only command set for this analysis                                                                       | None. Diagnose has no kit-source check (`[L]` check list)                                                                                       | Not applicable                                                                                                                                                                                                                                                             | **Keep**                                                                                                    | `[H]`, `[L]`                                    |

### Non-hanging invocation contract

sbxflow invokes `sbx` in two ways, and 0.54 handles each one predictably:

- **Attached to the user's terminal** (`env create`, `env run`, `env rm` without
  `--force`): Docker's plan and removal prompts are shown to the user, and the
  user's answer becomes the recorded consent. sbxflow does not pass `--force`,
  except where it already does for recreation and rollback. Since 0.48 a
  prompt with a non-terminal stdin exits 1 instead of waiting, so piped or CI
  use fails fast with Docker's guidance.
- **Captured or detached** (`env exec`, `ls`, `stop`, `policy allow`, `kit
validate`, doctor queries): sbxflow passes the global `--no-input` flag, so a
  command that would need an answer fails and prints the command to run.

## Decisions

### Pin exactly 0.54.x and read the machine-readable version

Doctor accepts `v0.54.0` inclusive to `v0.55.0` exclusive. It reads
`client.version` from `sbx version --json` instead of matching the human line,
which has already changed format once. Pre-release rejection is kept. Reading
JSON was chosen over a second regex because the JSON field is a documented
machine interface. `sbx --version` was rejected because it prints the same
human line.

### Keep sbxflow-owned behavior where native semantics differ

`hooks.initialize`, `network.allowedHosts`, and kit-source trust stay sbxflow
features. The native alternatives either run in a different place (host
lifecycle commands), have different approval behavior (prompting on every
invocation), or do not exist (env-file network allow rules, allowed sources).
Moving them would change the user-facing contract without adding anything.

### Let diagnose own the global network-policy signal

`sbx diagnose` now checks for an uninitialised global network policy. If the
spike confirms that the check grades an uninitialised policy as a warning,
doctor removes its own `network-policy` check and relies on the aggregate
`docker-diagnostics` summary. This reduces the number of Docker output formats
sbxflow parses. The trade-off is that doctor no longer says whether the policy
is organisation-managed. If diagnose grades the condition as a failure, doctor
keeps its advisory check, because turning a warning into a failure would make
doctor stricter than today.

## Follow-up issues (native capabilities not used today)

File these after this change lands. None of them belong in this migration.

1. **Drift detection with `sbx env plan`** (#39, #40). `env plan` compares the
   rendered environment with what was last applied on this machine and
   applies nothing (`[H]`, `[L]`). It could replace fingerprinting the
   declaration. Its exit codes and output format are undocumented, and no
   `--json` flag exists, so the issue should start with a spike.
2. **Compute resources** (#100). Use `sandboxOptions.cpus` / `memory`
   (`[D]`), or the `rootSize` / `dockerSize` / `clonedWorkspaceSize` options
   added in 0.51.
3. **Port publishing**: env-file `ports` or `sbx port publish`, both added in
   0.54.
4. **MCP servers**: env-file `mcp.servers`. Command-backed servers require
   host-command approval.
5. **Environment variables, secrets, and credential bindings**: env-file
   `env`, `secrets`, `bindings`, and `registries`.
6. **Additional workspaces and mounts**: `additionalWorkspaces` and
   `mounts`.
7. **Kit arguments**: `kits[].args` and `--kit-arg`.
8. **`devin` agent** support in the `sandbox.agent` enumeration.
9. **Allowed-host verification** with `sbx policy check network` (added in
   0.54), in `validate` or `doctor`.
10. **Per-sandbox deny rules**: `sbx create --deny-network`.

## Risks / Trade-offs

- [`sbx env` is still marked experimental] → Keep the single-minor pin and the
  adapter isolation from the previous change.
- [Several rows are unverified because the local daemon was stopped and no user
  was signed in] → Task 1 is a disposable smoke-test spike that must pass
  before implementation starts.
- [Removing `gemini` breaks declarations that use it] → Validation reports the
  unsupported agent. Note the change in the release notes.
- [Approval is keyed by an unknown identity] → If approval is keyed by file
  path, every `up` will prompt again. The spike checks this before choosing a
  stable render location.

## Migration Plan

1. Run the verification spike (tasks section 1). If a row's outcome changes,
   update this table before implementing it.
2. Make the doctor changes: version source, range, diagnose flag and envelope,
   and network-policy outcome.
3. Make the adapter changes: listing decoder, `--no-input`, and
   `kit validate --offline`.
4. Remove `gemini` from the schema, and update the README and the repository
   pins.
5. Run `mise run validate` and smoke-test `doctor`, `validate`, `up`, `down`,
   and `destroy` against 0.54.

Rollback is a source revert. Users would have to reinstall `sbx` 0.39.x.

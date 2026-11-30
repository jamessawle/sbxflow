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
- Ask the user to approve an environment plan once per project, not on every
  `up`.

**Non-Goals:**

- Adopting new native capabilities that sbxflow does not offer today. These are
  listed as follow-up issues below.
- Exposing `sbxenv.yaml` as a second public declaration format.
- Supporting 0.39.x and 0.54.x simultaneously.

## Evidence sources

| Key      | Source                                                                                                                                                                                                                                                                     |
| -------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `[L]`    | Read-only run against local `sbx` v0.54.1, with the daemon stopped and no user signed in                                                                                                                                                                                   |
| `[S]`    | Spike against `sbx` v0.54.1, with the daemon running and the user signed in. It used the disposable sandbox `sbxflow-spike-a`, created from an environment file that the user approved interactively in a real terminal. The sandbox and its rules were removed afterwards |
| `[H]`    | `sbx <command> --help` on v0.54.1                                                                                                                                                                                                                                          |
| `[D]`    | <https://docs.docker.com/ai/sandboxes/configuration/environment-files/> and <https://docs.docker.com/reference/cli/sbx/>                                                                                                                                                   |
| `[B]`    | String present in the v0.54.1 `sbx` binary. This shows that a name or message exists, not how it behaves                                                                                                                                                                   |
| `[RN x]` | Release notes for version x: <https://docs.docker.com/ai/sandboxes/release-notes/> (0.51–0.54) and <https://github.com/docker/sbx-releases/releases> (0.42–0.50; no stable 0.40, 0.41, or 0.44 releases were published)                                                    |

## Migration table

| #   | Touchpoint                                             | sbxflow today                                                                              | 0.54 finding                                                                                                                                                                                                                                                                                                                                                                   | Native alternative and semantics                                                                                                                                                                                               | Decision                                                                                                               | Source                            |
| --- | ------------------------------------------------------ | ------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------- | --------------------------------- |
| 1   | Version detection                                      | `sbx version`; regex `^sbx version:\s*v…`                                                  | **Breaks.** Output is `sbx version v0.54.1 <commit>`                                                                                                                                                                                                                                                                                                                           | `sbx version --json` returns `client.version`. It is client-only and exits 0 with the daemon stopped                                                                                                                           | **Migrate**                                                                                                            | `[L]`, `[RN 0.42]`                |
| 2   | Supported range                                        | `v0.39.0` to `<v0.40.0`                                                                    | **Breaks.** v0.54.1 is rejected                                                                                                                                                                                                                                                                                                                                                | Not applicable                                                                                                                                                                                                                 | **Migrate** to `v0.54.0` to `<v0.55.0`                                                                                 | `[L]`                             |
| 3   | `env create` / `env run` (stdin attached)              | Rendered with stdin attached, no `--force`                                                 | Plan approval since 0.42. Without a TTY, or with `--no-input`, the command prints the plan and exits 1 with "changes things outside the sandbox that have not been approved". It does not hang                                                                                                                                                                                 | `--force` approves one invocation without recording consent                                                                                                                                                                    | **Keep** interactive. Never pass `--force` (decision 4)                                                                | `[S]`, `[H]`, `[RN 0.42, 0.48]`   |
| 4   | **Env-file location**                                  | New private temporary file for every call                                                  | **Breaks the approval model.** Approval is recorded per env-file **path**. After approving `envA/.sbxenv.yaml`, the identical document at `envB/.sbxenv.yaml` showed the sandbox and the workspace as "present, not recorded as applied, needs your approval" and "not approved yet — applying asks once". The approved path showed "already approved — applying asks nothing" | None                                                                                                                                                                                                                           | **Migrate** to a stable path per project (decision 5)                                                                  | `[S]`                             |
| 5   | `env exec <file> -- <argv>` (stdin detached)           | Runs `hooks.initialize`                                                                    | Works with `--no-input` and exit 0. The exit status is the command's own. It needs no approval for an existing sandbox, even from an unapproved path                                                                                                                                                                                                                           | Same command                                                                                                                                                                                                                   | **Keep** and add `--no-input`                                                                                          | `[S]`, `[H]`                      |
| 6   | `env rm` with the name-only teardown file              | Agent `shell` and a private empty workspace                                                | **Breaks, even with `--force`:** "the sandbox named … is not the one this environment describes … nothing was removed", exit 1. Removal matches on **name, agent, and workspace path**. A different `clone` flag or extra kits still match, and so does a different file path                                                                                                  | Remove using the recorded environment file                                                                                                                                                                                     | **Migrate** teardown to the stable recorded file (decision 5)                                                          | `[S]`                             |
| 7   | Sandbox-scoped cleanup                                 | `env rm` owns cleanup                                                                      | `env rm --force` with the applied document removed the sandbox and both of its `policy allow network --sandbox` rules. Removing an absent sandbox prints `sandbox … not found` and exits 0                                                                                                                                                                                     | Not applicable                                                                                                                                                                                                                 | **Keep**, with the existence check first                                                                               | `[S]`                             |
| 8   | Kit-source trust                                       | Process-scoped `DOCKER_SANDBOXES_KIT_ALLOWED_SOURCES` / `…_ALLOW_LOCAL` overrides          | Still the documented overrides (`env_var` in `sbx settings get --json`). Built-in agents now resolve to `docker.io/sbx/<agent>:latest` ("shell — now ships as a kit"), and sbxflow always includes `docker.io/`                                                                                                                                                                | None. The env-file schema has no allowed-sources field                                                                                                                                                                         | **Keep**                                                                                                               | `[S]`, `[D]`, `[RN 0.51]`         |
| 9   | `sbx ls --json`                                        | Decodes `{"sandboxes":[…]}`                                                                | **Breaks.** It is now a top-level array of `{name, id, agent, status, …}`                                                                                                                                                                                                                                                                                                      | Not applicable                                                                                                                                                                                                                 | **Migrate** the decoder                                                                                                | `[S]`, `[RN 0.48]`                |
| 10  | `ls --quiet`, `stop`, `policy allow network --sandbox` | Unchanged commands                                                                         | They work. `policy allow` is sandbox-scoped with `--sandbox`. The env file has no network field                                                                                                                                                                                                                                                                                | `create --deny-network` is deny-only                                                                                                                                                                                           | **Keep**, and add `--no-input`                                                                                         | `[S]`, `[H]`, `[D]`               |
| 11  | `hooks.initialize`                                     | Runs inside the sandbox through `env exec`, once after creation, and rolls back on failure | Not broken                                                                                                                                                                                                                                                                                                                                                                     | Env-file `lifecycle` commands are **not equivalent**. They run on the host, `initialize` runs on every create and run, and they need approval on every invocation by default                                                   | **Keep**                                                                                                               | `[D]`, `[H]`                      |
| 12  | `workspace.mode: clone`                                | `{path, clone: true}`                                                                      | Works. `git fetch sandbox-<name>` fetched a commit made inside the sandbox, and fetched branches are mirrored into `refs/sandboxes/<name>/*`                                                                                                                                                                                                                                   | Not applicable                                                                                                                                                                                                                 | **Keep**                                                                                                               | `[S]`, `[RN 0.54]`                |
| 13  | Repository kit pins                                    | `sbx-kits` v2026.08.03, contrib v0.16.0                                                    | All five selected kits pass `sbx kit validate` on 0.54. `contrib/mise` warns that `network.allowedDomains` is deprecated. They were **not** tested composed into a sandbox, because that needs another interactive approval                                                                                                                                                    | Not applicable                                                                                                                                                                                                                 | **Keep**                                                                                                               | `[S]`                             |
| 14  | `validate` → `sbx kit validate PATH`                   | Daemon-backed                                                                              | Without the daemon, online validation **starts the daemon** itself (state went from `unavailable` to `running`). `--offline` validated without it                                                                                                                                                                                                                              | `--offline` skips persistent kit policy, which sbxflow derives itself                                                                                                                                                          | **Migrate** to `--offline` (decision 3)                                                                                | `[S]`, `[H]`                      |
| 15  | Doctor docker-diagnostics                              | `diagnose --output json`, envelope `1.0`                                                   | **Breaks.** `--output` is an unknown flag, and the envelope is `1.1` with `checks[]{id,status,…}` and `summary`                                                                                                                                                                                                                                                                | `diagnose --format json`                                                                                                                                                                                                       | **Migrate**                                                                                                            | `[L]`, `[S]`                      |
| 16  | Doctor network-policy                                  | `policy ls --json --include-inactive`                                                      | The shape is unchanged (`{"rules":[{policy_id, scope, resource_type, origin, status, …}]}`), but it requires sign-in. Diagnose reports `{"id":"global-network-policy","status":"pass","message":"initialized"}` even when the user is signed out                                                                                                                               | Diagnose's `global-network-policy` check                                                                                                                                                                                       | **Migrate**. Always advisory, never worse than a warning, and the organisation-managed wording is dropped (decision 2) | `[S]`, user spike                 |
| 17  | Doctor kit-sources                                     | `settings get --json kit.allowedSources`                                                   | Unchanged `{key, value, source, default, env_var, …}`                                                                                                                                                                                                                                                                                                                          | None in diagnose                                                                                                                                                                                                               | **Keep**                                                                                                               | `[S]`                             |
| 18  | `sandbox.agent: gemini`                                | Accepted                                                                                   | **Breaks.** Retired in 0.53 and missing from `sbx create --help`                                                                                                                                                                                                                                                                                                               | Not applicable                                                                                                                                                                                                                 | **Drop** (decision 1)                                                                                                  | `[H]`, `[RN 0.53]`                |
| 19  | Kit format                                             | v1/v2 kits (contrib `mise`, `sbx-kits` v2026.08.03, `kits/harness/codex`)                  | **Breaks at create.** Built-in agents are v3 kits, and a sandbox cannot mix formats: "cannot mix v3 kits with v1/v2 kits in one sandbox; compositions are single-format"                                                                                                                                                                                                       | v3 kits: `docker.io/sbx/mise:2026.11.15-0` and `sbx-kits` v2026.11.01 (`kits/mise/network-*`, `kits/language/*`). `sbx-kits-contrib` is still v2 up to v0.19.1                                                                 | **Migrate** the repository and examples. Document it for users                                                         | User smoke run, `[RN 0.45, 0.51]` |
| 20  | Pinned agent                                           | Built-in name only. Codex harness kit from `sbx-kits`                                      | Not broken, but `kits/harness/codex` was removed in v2026.11.01                                                                                                                                                                                                                                                                                                                | Agent kits are versioned OCI images (decision 6). An env file rejects a kit reference in `agent:`: "is a kit reference, but `agent:` takes an agent name; add the kit to `kits:`, then set `agent:` to its name (sandbox kit)" | **Migrate** to `sandbox.agent` kit references (decision 6)                                                             | `[S]`, `[B]`, `[D]`               |

## Decisions

1. **Drop `gemini`** from `sandbox.agent`. This is a breaking schema change,
   accepted for a pre-1.0 minor release.
2. **Doctor's network-policy check reads diagnose.** `docker-diagnostics`
   summarises every diagnose check except `global-network-policy`. The
   advisory `network-policy` check reports that one check: `pass` stays a
   pass, and every other status (warn, fail, skip, or missing) becomes at most
   a warning. sbxflow no longer queries `sbx policy ls` or distinguishes
   organisation-managed policy.
3. **Use `sbx kit validate --offline`**, because online validation needs (and
   starts) the daemon.
4. **Never pass `--force` to `env create` or `env run`.** Docker's plan
   approval is shown on the user's terminal, and the answer is recorded as
   consent.
5. **Use a stable env-file path per project and sandbox.** The adapter writes
   the generated document to
   `<os.UserConfigDir()>/sbxflow/environments/<sha256 of the canonical project
directory and the sandbox name>/sbxenv.yaml`. On macOS that is `~/Library/Application Support/…`,
   and on Linux it is `$XDG_CONFIG_HOME` or `~/.config`. The directory is
   owner-only, and the file is mode 0600. Creation rewrites the file
   atomically from the current declaration. Run and exec reuse the record of
   the existing sandbox, and write one only if none exists. That keeps the
   record matching the sandbox that Docker removes, and matches sbxflow's rule
   of not reconciling existing sandboxes. The path must never resolve inside the
   workspace. Each worktree is a different directory, so it gets its own
   record and its own approval. The file persists between commands, so an
   approved plan stays approved until its content changes. Teardown uses the
   same recorded file, which matches the sandbox by name, agent, and
   workspace. This keeps teardown independent of the rest of the
   declaration. The file is deleted after successful removal. If a sandbox
   exists but no record does (for example, it was created by an older sbxflow
   or outside sbxflow), `destroy` and recreation fail with guidance to remove
   it with `sbx rm <name>`, instead of guessing at a matching document.
   Removal also refuses a record whose name differs from the declared name.

   Keying by sandbox name as well as project means that commands for
   different sandboxes never share a document. A `destroy` of sandbox A
   therefore cannot read a document that a concurrent `up` has just rewritten
   for sandbox B (CodeRabbit review). sbxflow takes no cross-process lock: two
   commands for the same sandbox can still race, but they target the same
   sandbox. Renaming `sandbox.name` selects a new record, so the renamed
   sandbox needs a fresh approval. The old sandbox and its record remain
   until the sandbox is removed, by `sbxflow destroy` before the rename or by
   `sbx rm` after it; pruning orphaned records is a follow-up.

6. **`sandbox.agent` accepts a pinned sandbox kit reference** as well as a
   built-in name. This is the platform's own way to pin an agent version, and
   it replaces the removed `harness/codex` kit. Accepted references are an OCI
   reference with a tag other than `latest` or a `sha256` digest, a
   `git+https://` / `git+ssh://` reference with `#ref=`, or a clean absolute
   path. The reference's source is trusted in the same way as a mixin kit from
   that source; a reference under `docker.io/` adds nothing new.

   `sbx env plan` accepts any `agent:` string, even `not-an-agent`, so it
   cannot verify this. The sbx binary rejects a kit reference in an env
   file's `agent:` field, and requires the kit under `kits:` with `agent:`
   set to the kit's name ("agent %q does not match agent kit name %q"). When
   it creates a sandbox, the adapter therefore runs
   `sbx --no-input kit inspect <ref> --format json` under the derived kit
   trust. It requires `kind: sandbox` and a `name`, and writes `agent: <name>`
   with the reference first in `kits:`. `[S]`: `docker.io/sbx/codex:0.172.0`
   is `kind: sandbox`, `name: codex`; `docker.io/sbx/mise:2026.11.15-0` is a
   `mixin` named `mise`. Run and exec reuse the stored env file, so they never
   resolve the kit again.

   Docker Hub tags for `docker.io/sbx/<agent>` (2026-11-30, newest first):

   | Agent        | Versioned tags                                 |
   | ------------ | ---------------------------------------------- |
   | claude       | `2.1.332`, `2.1.331`, `2.1.330` (16 tags)      |
   | codex        | `0.172.0`, `0.171.0`, `0.170.0` (9 tags)       |
   | copilot      | `1.0.117`, `1.0.116`, `1.0.115` (11 tags)      |
   | cursor       | `2026.11.22-e9042b2`, `2026.11.19-f005e9d` (8) |
   | devin        | `3000.15.14`, `3000.14.30821` (7 tags)         |
   | docker-agent | `1.167.0`, `1.166.0`, `1.165.0` (11 tags)      |
   | droid        | `1.23.0`, `1.21.1`, `1.21.0` (17 tags)         |
   | kiro         | `3.7.1`, `3.7.0`, `3.6.2` (13 tags)            |
   | opencode     | `2.4.3`, `2.4.2`, `2.4.1` (9 tags)             |
   | shell        | `1.1.0`, `1.0.3`, `1.0.0` (6 tags)             |

   Every agent publishes version tags alongside `latest`, so every built-in
   agent can be pinned this way.

### Non-hanging invocation contract

- **Attached to the user's terminal** (`env create`, `env run`, `env rm`
  without `--force`): Docker's prompts reach the user. Without a terminal they
  fail with exit 1 instead of waiting `[S]`.
- **Captured or detached** (`version`, `diagnose`, `settings get`, `ls`,
  `stop`, `policy allow`, `kit validate`, `env exec`): sbxflow passes the
  global `--no-input` flag.

## Follow-up issues (native capabilities not used today)

File these after this change lands. None of them belong in this migration.

1. **Drift detection with `sbx env plan`** (#39, #40). The stable record makes
   `sbx env plan <record>` report only what moved since the last apply
   (`[S]`: "0 to add · 0 to change · 0 to destroy"). No `--json` flag is
   documented.
2. **Compute resources** (#100): `sandboxOptions.cpus` / `memory`, and the
   `rootSize` / `dockerSize` / `clonedWorkspaceSize` options.
3. **Port publishing**: env-file `ports` or `sbx port publish`.
4. **MCP servers**: env-file `mcp.servers`.
5. **Environment variables, secrets, and credential bindings**: `env`,
   `secrets`, `bindings`, and `registries`.
6. **Additional workspaces and mounts**: `additionalWorkspaces` and `mounts`.
7. **Kit arguments**: `kits[].args` and `--kit-arg`.
8. **`devin` agent** support.
9. **Allowed-host verification** with `sbx policy check network`.
10. **Per-sandbox deny rules**: `sbx create --deny-network`.
11. **Pruning stale environment records** for projects that have been deleted.
12. **Detecting mixed kit formats in `sbxflow validate`.** Remote kits are
    checked offline and never downloaded, so their format is unknown until
    `up` creates the sandbox. Detecting a v1/v2 kit next to a v3 agent needs
    a network fetch, or `sbx kit inspect` with the daemon, so it is not cheap
    enough for offline validation.

## Risks / Trade-offs

- [`sbx env` is experimental] → Keep the single-minor pin and the adapter
  isolation.
- [Sandboxes created before this change have no record] → `destroy` and
  `up --recreate` explain how to remove them with `sbx rm`. The release notes
  ask users to destroy sandboxes before upgrading.
- [Records outlive deleted projects] → Each record is small and owner-only.
  Pruning is a follow-up issue.
- [Kit pins were not exercised in a composed sandbox] → Covered by the manual
  lifecycle smoke test.

## Migration Plan

1. Make the doctor changes: version JSON, range, diagnose flag and envelope,
   and the diagnose-derived network policy.
2. Make the adapter changes: listing decoder, `--no-input`,
   `kit validate --offline`, and the stable environment record used for
   lifecycle and teardown.
3. Remove `gemini` from the schema, and update the README and the specs.
4. Run `mise run validate`, then smoke-test against 0.54.1.

Rollback is a source revert. Users would have to reinstall `sbx` 0.39.x and
remove sandboxes created under 0.54.

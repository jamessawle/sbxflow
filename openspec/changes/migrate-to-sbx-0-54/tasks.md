## 1. Verification Spike (sbx 0.54.1, disposable sandboxes)

- [x] 1.1 Confirm the shapes of `sbx ls --json` and `sbx ls --quiet`.
- [x] 1.2 Check whether approval is recorded per env-file path. It is, which
      led to decision 5.
- [x] 1.3 Check whether the identity-only removal document matches. It does
      not, because removal matches on name, agent, and workspace.
- [x] 1.4 Confirm process-scoped kit trust and built-in agent kits.
- [x] 1.5 Validate the repository kit pins on 0.54. Composing them into a
      sandbox was not tested.
- [x] 1.6 Confirm the JSON shapes of `policy ls` and `settings get`.
- [x] 1.7 Record diagnose's `global-network-policy` result.
- [x] 1.8 Confirm that sandbox-scoped rules are removed with `env rm`.
- [x] 1.9 Confirm clone-mode `git fetch sandbox-<name>`.

## 2. Doctor

- [ ] 2.1 Read the version from `sbx version --json` and pin `v0.54.0` to
      `<v0.55.0`.
- [ ] 2.2 Invoke `sbx diagnose --format json`, accept envelope `1.1`, and
      exclude `global-network-policy` from the totals.
- [ ] 2.3 Report `global-network-policy` as the advisory `network-policy`
      check, and remove the policy-listing query.

## 3. Adapter

- [ ] 3.1 Decode the top-level array returned by `sbx ls --json`.
- [ ] 3.2 Pass `--no-input` to captured and detached invocations.
- [ ] 3.3 Use `sbx kit validate --offline`.
- [ ] 3.4 Write stable, owner-only per-project environment records, and use
      them for removal.

## 4. Declaration, Documentation, and Release

- [ ] 4.1 Remove `gemini` from the `sandbox.agent` enumeration.
- [ ] 4.2 Update the README for compatibility, environment records, and the
      upgrade path.
- [ ] 4.3 Run `mise run validate` and smoke-test against `sbx` 0.54.1.
- [ ] 4.4 File the follow-up issues listed in design.md after merge.

## 1. Verification Spike (sbx 0.54.x, disposable sandboxes)

- [ ] 1.1 Confirm the shape of `sbx ls --json` and `sbx ls --quiet`, both with
      the daemon running and while signed in.
- [ ] 1.2 Confirm that `env create` / `env run` approval is recorded per
      environment name rather than per temporary file path, and that a second
      `up` does not prompt again.
- [ ] 1.3 Confirm that the identity-only `env rm` document removes a sandbox
      created from the full document, both with and without `--force`.
- [ ] 1.4 Confirm that process-scoped kit trust still applies, and whether
      built-in agent kits (`docker.io/sbx/<agent>`) must be in the derived
      allowed sources.
- [ ] 1.5 Confirm that the repository kit pins compose on 0.54, and update them
      if they do not.
- [ ] 1.6 Confirm the JSON shapes of `sbx policy ls --json --include-inactive`
      and `sbx settings get --json kit.allowedSources`.
- [ ] 1.7 Record how `sbx diagnose` grades `global-network-policy` when no
      policy is initialised.
- [ ] 1.8 Confirm that sandbox-scoped `policy allow network` rules are removed
      together with `env rm`.
- [ ] 1.9 Confirm that host `git fetch sandbox-<name>` works for clone mode
      after `sbx setup ssh`.

## 2. Doctor

- [ ] 2.1 Read the version from `sbx version --json` `client.version` and pin
      `v0.54.0` to `<v0.55.0`, with boundary tests.
- [ ] 2.2 Invoke `sbx diagnose --format json` and accept envelope version
      `1.1`.
- [ ] 2.3 Depending on the result of task 1.7, either remove the
      `network-policy` check and its spec requirement, or update its decoder.

## 3. Adapter

- [ ] 3.1 Decode the top-level array returned by `sbx ls --json`, keeping the
      update-notice tolerance.
- [ ] 3.2 Pass the global `--no-input` flag to captured and detached
      invocations.
- [ ] 3.3 Use `sbx kit validate --offline` for local kits.

## 4. Declaration, Documentation, and Release

- [ ] 4.1 Remove `gemini` from the `sandbox.agent` enumeration and update the
      declaration tests.
- [ ] 4.2 Update the README compatibility statement to 0.54.x.
- [ ] 4.3 Run `mise run validate`, then smoke-test `doctor`, `validate`, `up`,
      `up --recreate`, `down`, and `destroy` against `sbx` 0.54.
- [ ] 4.4 File the follow-up issues listed in design.md.

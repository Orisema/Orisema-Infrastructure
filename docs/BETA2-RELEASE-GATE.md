# Beta 2 release criteria

Historical checklist for [v0.1.0-beta.2](https://github.com/Orisema/Orisema-Infrastructure/releases/tag/v0.1.0-beta.2) under
[#183](https://github.com/Orisema/Orisema-Infrastructure/issues/183).
Publication and verification are [complete](BETA2-AUDIT.md). Do not repeat
the publish operation for this tag. Technical checks alone cannot authorize a release.

## Before selecting a candidate

- [x] Verify the [single binding scope](BETA2-AUDIT.md#single-binding-scope) on the candidate. Require the race lab to reject an unchanged second binding without an intent or runtime mutation.
- [x] Review the [store downgrade constraints](COMPATIBILITY.md#beta-2-store-compatibility). Keep a compatible CLI for every v4 store.
- [x] Review the [release workflow](../.github/workflows/release.yml) and
  protect main, release tags and workflow dispatch access. Direct Beta 2 tag
  pushes and issue closures do not publish Beta 2 under this workflow.

## Beta 2.9 automation

Run **Release binaries** manually on main with the full lowercase
`candidate_sha` and the default `verify` operation. The read-only job runs
the source gate on Ubuntu 26.04 with rootless Podman and authenticates the
published Beta 1 installer baseline at `f78cc1d218a3fe3b148263419db1d88d6b2b809c`.
Review the six evidence files retained for 30 days and the CI for that SHA.
Use `bash scripts/beta2-release-test.sh` on Linux AMD64 for offline regression
tests. The fixtures simulate downloads, signatures and attestations.

Only after the independent checks and recorded authorization below, dispatch
again with the same SHA and `publish-v0.1.0-beta.2`. Dispatch is a maintainer
action. The workflow cannot establish that a separate human reviewed the
evidence. It repeats the gate, compares rebuilt checksum metadata to that run,
checks remote main and creates a new tag. An existing tag blocks creation.
A failure after tag creation or publication requires manual investigation.
Do not retry by overwriting a release. The full authenticated installer
cycle runs after publication, including both commit checks and a byte
comparison after rejected downgrade and re-upgrade.

## Verify the exact candidate

Use a clean, disposable Linux AMD64 checkout as an unprivileged user with
Git, Bash, Go 1.23 or later, a C toolchain for race tests, GNU utilities,
the installer fixture prerequisites and [rootless Podman](BETA2-ROTATION-LAB.md).
Ensure enough space for two builds and five private lab directories. Set
COMMIT to the independently reviewed full lowercase SHA on main. Use a
fresh directory outside the checkout with a private parent.

```bash
export VERSION=v0.1.0-beta.2
export COMMIT="<reviewed-full-sha>"
export EVIDENCE_DIR="$HOME/beta2-evidence-$COMMIT"
bash scripts/beta2-release-gate.sh
```

The [script](../scripts/beta2-release-gate.sh) checks HEAD and cleanliness
before and after, uses a fresh detached checkout to retain Go VCS metadata, verifies
modules, runs vet, uncached tests, the race detector and all five real Podman
modes. It builds Linux AMD64 and ARM64 archives twice, compares checksums,
checks archive layout and embedded metadata, runs the AMD64 version command
and exercises the user installer fixture. ARM64 is cross-built only.

The gate sets GOENV=off, clears GOFLAGS and disables workspace overrides
before invoking Go. It enumerates packages with `go list ./...` and runs
each uncached suite with JSON events. Every listed package must finish
successfully and report at least one top-level test that ran and passed.
Empty, missing, skipped-only or incomplete package results block the gate.
A new package without tests therefore needs coverage before release.
Only aggregate counts are retained in tests.txt and race.txt. Keep raw
JSON and stderr private.

- [x] Require exit zero, the matching SHA in result.txt, all checks in
  checks.txt, counts in tests.txt and race.txt, environment.txt and checksums.txt. A partial directory or a
  different commit requires a fresh run. Keep temporary logs, manifests,
  storage and labs private. Dispose of the isolated host after investigation.
- [x] Confirm remote CI on that SHA, including quickstarts, installer and
  Podman jobs. Review the actual checks, limitations and sanitized evidence.
- [x] Obtain explicit human approval naming version and SHA. Record the
  decision separately from review of the implementation PR.

## Distribution and post-publication checks

Only after authorization, verify the tag resolves to the approved SHA.
Use the same Go patch version and build environment. Require the published archive hashes to match the candidate, verify the release
signing identity, checksum signature and artifact attestations, and recheck
fresh downloads. Reject altered archives and checksum metadata. In isolation,
exercise authenticated upgrade from Beta 1, reject implicit downgrade,
test explicit binary downgrade and re-upgrade, then uninstall. Keep real
v4 journals away from older readers. Record URLs, hashes, platform coverage,
failures and the maintainer decision before closing the release audit.
On mismatch stop distribution and preserve evidence. Never move a published
tag or silently replace artifacts.

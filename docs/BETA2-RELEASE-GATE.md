# Beta 2 release criteria

Proposed experimental target `v0.1.0-beta.2` for
[#183](https://github.com/Orisema/Orisema-Infrastructure/issues/183).
**Hold publication.** A passing technical check alone cannot authorize a tag.

## Before selecting a candidate

- [ ] Verify the [single binding scope](BETA2-AUDIT.md#single-binding-scope) on the candidate. Require the race lab to reject an unchanged second binding without an intent or runtime mutation.
- [ ] Review the [store downgrade constraints](COMPATIBILITY.md#beta-2-store-compatibility). Keep a compatible CLI for every v4 store.
- [ ] Review distribution automation before pushing any tag. The current
  [release workflow](../.github/workflows/release.yml) accepts version tags,
  has no Beta 2 issue mapping or Beta 2 source check and falls back to Alpha 9
  for the previous version on a Beta 2 tag. Require the Beta 2 checks before
  publication and select Beta 1 as the previous release in a separately
  reviewed workflow change. Closing an incremental issue is insufficient.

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

- [ ] Require exit zero, the matching SHA in result.txt, all checks in
  checks.txt, counts in tests.txt and race.txt, environment.txt and checksums.txt. A partial directory or a
  different commit requires a fresh run. Keep temporary logs, manifests,
  storage and labs private. Dispose of the isolated host after investigation.
- [ ] Confirm remote CI on that SHA, including quickstarts, installer and
  Podman jobs. Review the actual checks, limitations and sanitized evidence.
- [ ] Obtain explicit human approval naming version and SHA. Record the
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

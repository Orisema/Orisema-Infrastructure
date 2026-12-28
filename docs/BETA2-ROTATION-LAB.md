# Beta 2.6 Podman rotation laboratory

This matrix exercises the single-binding subset approved in
[issue #183](https://github.com/Orisema/Orisema-Infrastructure/issues/183#issuecomment-6855320248).
See [RFC-0009](RFC-0009-secret-reference-rotation.md) and the
[operator procedure](CLI.md#podman-rotation-apply).

## Run on disposable Linux

Use an unprivileged account with Bash, Go, GNU coreutils, GNU grep and
rootless Podman supporting secret IDs, healthcheck updates and manual probes.
Use a private, writable home with no group- or world-writable parent.
Run from the repository root with Go dependencies available locally.

```bash
go vet ./...
go test -count=1 ./...
go test -count=1 -race ./...
for mode in healthy rollback race interrupt replace; do
  bash scripts/beta2-rotation-apply-lab.sh "$mode" || exit 1
done
```

Each invocation builds the CLI and a static local probe. Each uses its own
private temporary directory, Podman root and runroot, VFS storage, disabled
container networking and cgroups, and manually triggered healthchecks.
The wrapper injects faults only inside the lab. Never use it against an
operator's store. The test creates synthetic inputs and disposable resources.

## Required observations

| Mode | Evidence required for exit zero |
| --- | --- |
| healthy | A substituted probe is rejected without journal changes. The declared healthy probe permits COMPLETED. |
| rollback | Terminal failure requires manual recovery. Wrong confirmation changes nothing. The failed candidate survives and the original ID returns. A substituted probe blocks ROLLED_BACK until the declared probe succeeds. |
| race | A separate two-mount deployment initially reports NOOP. Changing only one identity yields DRIFT and BLOCKED. Preparation leaves the original running without a new intent. A file source, unsafe file permissions and a different target are rejected before creating an update. Two apply processes sharing one authorization produce exactly one successful stop, rename and run sequence. |
| interrupt | Podman renames the old unit but the wrapper reports failure. Diagnosis retains pending rename-previous and the original ID under the backup name. |
| replace | After rename, the wrapper replaces the desired synthetic secret under its original name. Its new ID blocks candidate creation with create-candidate pending. |

All modes test an image tag change before admission. In both interrupted
states the only unit is the stopped original. Diagnosis, a rejected replay
and a rejected verify leave the journal byte-for-byte unchanged. The
interruption models a lost acknowledgement, not a host crash. The Go tests
also race two independent journal handles at decision, rollback admission
and rollback completion. Each must produce a single durable event.

## Evidence handling

Both CLI streams are checked before forwarding. The lab also scans journal
records, snapshots, output files and container labels for the random synthetic
value marker and test locators. A match or scan error fails the run. This
checks literal disclosure within the sampled surfaces. Keep the printed
directory private. Never upload the directory, manifests, synthetic inputs
or Podman storage. Record the tested commit, tool versions, mode, exit status
and sanitized PASS lines only.

Teardown of the isolated Podman resources occurs after assertions pass.
Failures retain the isolated runtime for diagnosis. The temporary file
provider input is removed on shell exit. Dispose of the lab host after
inspection. Production recovery, cleanup, file rotation and release approval
remain outside this matrix.

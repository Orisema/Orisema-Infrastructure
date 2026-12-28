# Compatibility matrix

This document distinguishes an artifact that is produced from an environment
that is actually exercised. Orisema Infrastructure remains **experimental and
is not recommended for production**.

## Distribution and runtime claim matrix

| Environment | Evidence class | Artifact/execution | Runtime coverage |
| --- | --- | --- | --- |
| Ubuntu 24.04 AMD64 runner | Continuous CI | Native AMD64 CLI, packaging, quickstart, installer and extended Podman laboratory | Rootful Podman package installed by each run; exact version is in its artifact |
| Ubuntu 22.04 AMD64 runner | Continuous CI | Native AMD64 CLI, quickstart and installer | Rootless quickstart; exact Podman version is in its artifact |
| Fedora 43/45 AMD64 container | Continuous distribution CI | User/system install, upgrade rollback, explicit downgrade and uninstall fixtures | No Podman runtime claim; container is not a native host |
| Fedora 45 AMD64 | Historical native laboratory | Release-shaped AMD64 CLI, deploy, configured update, verify and rollback | Podman 6.1.3 rootless, SELinux enforcing, overlay/crun |
| Fedora 43 AMD64 | Historical nested laboratory | Native AMD64 CLI in privileged disposable userspace | Podman 5.8.9 rootful with vfs; not native-host evidence |
| Linux ARM64 | Cross-build only | Archive build and Go binary metadata inspection | Native execution not validated |
| Other Linux distributions | Architecture-dependent | Not continuously tested | Not established |
| macOS | None | Not tested | Not supported |
| Windows | None | Not tested | Not supported |

The Ubuntu rows are continuously exercised by the CI quick-start matrix. The
matrix uses fresh, independent GitHub-hosted runners and records
`/etc/os-release`, kernel architecture and the exact Podman version as workflow
artifacts. Package versions can change when runner images or Ubuntu repositories
change; the workflow evidence for a commit is authoritative. These observations
are not minimum-version guarantees.

The evidence classes, reproducible commands and post-publication checks are
defined by the [Alpha 10 release gate](ALPHA10-RELEASE-GATE.md) and the
[Beta 1 release gate](BETA1-RELEASE-GATE.md). A compiled
artifact, a container lab and a native runtime test are deliberately not
treated as interchangeable evidence.

The local development laboratory has also exercised Ubuntu 24.04.5 LTS AMD64,
Linux kernel 6.8 and rootless Podman 4.9.3. On 2026-10-31 an isolated rootless
deploy, explicit health probe, status, `NOOP` plan and removal passed; an initial
occupied-port attempt failed and removed its partial container safely. This is
evidence from one environment, not a minimum-version guarantee.

On 2026-11-04 the isolated MixIdentity topology on that host also completed a
configured web image update, forced candidate failure, durable
`RECOVERY_REQUIRED`, manual restoration of the exact previous container and
healthy `ROLLED_BACK`. Its artificial PostgreSQL and Keycloak dependencies and
external network remained outside the update lifecycle; all scoped resources
and the temporary image tag were removed afterward.

On 2026-11-04 a separate disposable Fedora 43 AMD64 userspace laboratory ran
Podman 5.8.9 rootful with `vfs`. The CLI smoke test and the Alpha 8 configured
update through `apply` passed, preserving public configuration, external-network
attachment and the stopped previous container. This nested privileged test is
not evidence for a native Fedora host, SELinux enforcing or Fedora rootless;
see the [Fedora laboratory record](ALPHA8-FEDORA-LAB.md).

On the same date, a native Fedora 45 AMD64 VM completed the stronger gate with
SELinux enforcing and Podman 6.1.3 rootless on overlay/crun. A configured update
through `apply` preserved a validated `file` secret mount, public environment,
external-network identity and the stopped previous container. Transient secrets
and every scoped lab resource were absent after cleanup. A subsequent forced
candidate failure produced `RECOVERY_REQUIRED`; configured rollback restored
the exact previous container, passed health verification and persisted
`ROLLED_BACK`. A final audit again found no scoped resource. This remains one
observed environment rather than a minimum-version guarantee.

## Runtime support

- Podman on Linux is the only supported runtime family.
- Rootful and rootless Podman are separate environments; consistent invocation
  is required.
- Docker CLI/Engine compatibility is not implemented or claimed.
- Healthcheck inspect fields and scheduling can vary between Podman versions;
  conservative parsing may report an observation as unavailable.
- Host firewall, SELinux/AppArmor policy, cgroups configuration and registry
  access remain operator responsibilities.

## Command support

| Command | Reads Podman | May change Podman | Notes |
| --- | --- | --- | --- |
| `help` | No | No | Canonical public command-path list; checked against the operational inventory |
| `version` | No | No | Uses only embedded build and Go runtime information |
| `validate` | No | No | Validates the current manifest contract |
| `doctor` | Yes | No | Reads an explicit journal and runtime; stable PASS/WARN/BLOCK cause codes |
| `operation init` | No | Journal only | Explicitly initializes or validates a private operation store; never repairs unsafe state |
| `operation diagnose` | No | No | Reads incomplete operation evidence; never authorizes automatic resume |
| `plan` | Yes | No | Compares only supported declared fields |
| `update plan` | Yes | No | Image, public configuration or SECRET_ROTATION_PLAN guidance only |
| `update prepare` | Yes | Journal only | Persists one plan-bound intent; never changes Podman |
| `update authorize` | Yes | Journal only | Confirms and revalidates intent; never changes Podman |
| `update close-rotation` | No | Journal only | Confirm closure of an unexecuted v4 review, including expired reviews |
| `update apply` | Yes | Yes | Revalidates, preserves the stopped previous container and creates one unverified candidate |
| `update verify` | Yes | Journal only | Records at most one observation and durably decides only terminal health evidence |
| `update rollback`, `rollback-verify` | Yes | Yes / journal only | Explicitly restores the preserved container, then verifies it; no data rollback |
| `status`, `diagnose` | Yes | No | Present distinct runtime and health observations |
| `logs` | Yes | No | Returns the last 100 lines; does not follow |
| `deploy` | Yes | Yes | Requires explicit journal; records each `CREATE` boundary and verifies created identities |
| `start`, `stop` | Yes | Yes | Require explicit journal, atomic admission, ownership, exact confirmation and final-state verification |
| `secret create`, `remove` | Yes | Yes | Owned Podman secret lifecycle; values enter only through bounded stdin and are never returned |
| `secret list`, `inspect` | Yes | No | Managed metadata and consumers only; never secret values |
| `recover plan`, `history`, `verify` | Some | No | History commands can require local history access; verify appends an observation only |
| `recover prepare` | Yes | Journal only | Reserves an eligible START; does not start it |
| `recover apply` | Yes | Yes | Consumes a prepared token and performs only START |
| `recover reconcile`, `record` | Some / No | Journal only | Explicit operator-supplied evidence; never infers or performs runtime mutation |
| `recover operation` | Yes | Yes | Image or public configuration recovery only. For v4 use `update rollback` |
| `backup create`, `verify` | No | Files only | Private, bounded configuration artifact with SHA-256 integrity |
| `backup restore` | No | Files only | Exact confirmation; publishes only into an absent destination |
| `host check` | Remote | No | Fixed SSH `true`; strict keys, host identity and timeouts |
| `remote status` | Remote | No | Fixed, bounded inspect for manifest-derived container names |
| `remote logs` | Remote | No | Revalidates ownership; fixed 100-line, 1 MiB-bounded tail |

Exact syntax, exit semantics, failure handling and evidence for every public
path are maintained in [CLI-INVENTORY.md](CLI-INVENTORY.md).

Backup/restore commands are available experimentally on Linux and cover only
validated configuration plus optional read-only operation history. Atomic
no-replace publication uses the Linux kernel. The commands explicitly exclude
volumes, application data, secrets and credentials; see the
[design](BACKUP-RESTORE-DESIGN.md).

`host check` uses the installed OpenSSH client on Linux. A real local `sshd`
laboratory validates key authentication and strict host-key rejection on Ubuntu
24.04. A second real-`sshd` laboratory validates audited read-only status and
bounded logs against a constrained Podman fixture. It does not claim a real
remote Podman host. A local two-`sshd` topology validates a real ProxyJump,
distinct credentials and host keys for both hops, direct pre-existing private
reachability, read-only inspection through the jump, unknown/changed-key
rejection and target loss. Real CGNAT, external
bastions and specific VPN products are not claimed as validated.

The public Alpha 5 flow now reaches a durable post-update health decision, but
data rollback remains unavailable. The Alpha 5 manual application rollback
preserves both exact container identities. Its laboratory proves that an
unrelated container and named volume retain their identity. It does not promise
data rollback or restoration.
See [the controlled update laboratory](CONTROLLED-UPDATE-LAB.md).

## Manifest compatibility

- `orisema.dev/v1alpha1` remains readable with its legacy all-interface port
  behavior; it cannot use `kind` or `hostIP`.
- `orisema.dev/v1alpha2` requires `kind: Application` and an explicit loopback
  `hostIP` for every port.
- `orisema.dev/v1alpha3` additionally validates external secret references.
  Local Podman and validated `file` references support metadata-only planning
  and file delivery; managed Podman lifecycle is supported. A Alpha 8 permite
  o fluxo completo de update de imagem, verify e rollback manual com bindings
  preservados e revalidados. See
  [the Alpha 6 contract](MANIFEST-V1ALPHA3.md).
- `orisema.dev/v1alpha4` additionally validates explicitly public environment
  entries and references to pre-existing external Podman networks. Planner and
  CREATE, update, verify e rollback resolvem, comparam e revalidam identidades
  sem assumir lifecycle de rede. See
  [the Alpha 7 contract](MANIFEST-V1ALPHA4.md).
- Secret values in environment variables, volumes, custom permissions and JSON
  output are not supported and fail closed. See
  [the Alpha 2 contract](MANIFEST-V1ALPHA2.md).

## Meaning of `NOOP`

`NOOP` confirms only matching ownership labels, configured image reference, TCP
port mappings, declared healthcheck command/timing/retries, restart policy,
resolved secret metadata, declared public configuration and network bindings.
It does **not** confirm:

- that the container is running or healthy;
- image digest, freshness or registry identity;
- undeclared or image-inherited settings outside the supported comparison;
- volumes, undeclared or unsupported secrets, undeclared environment entries,
  undeclared networks or security context;
- firewall exposure, dependencies or application-level reachability;
- production readiness.

A stopped or unhealthy container can correctly remain `NOOP`. Orisema keeps
declarative comparison, operational diagnosis and recovery evidence separate.

## Beta 2.2 — read-only secret rotation (#186)

New deployments and update candidates add a label for each declared mount,
`dev.orisema.secret-binding.<target>=<provider>:<logical-name>`. The existing
`dev.orisema.secret.<target>` identity label remains unchanged. Neither label
stores a locator or a secret value. Legacy containers keep their existing
identity comparison. Missing binding evidence prevents rotation planning.
There is no automatic backfill or relabeling.

Both `plan` and `update plan` report `SECRET_ROTATION_PLAN` for a single
managed service with a declared healthcheck and a single secret mount in
total. Its Podman identity must change while its logical name, target and
provider stay the same. Other managed fields must match under the NOOP comparison above.
For rotation, each declared network attachment must also report the full
resolved `NetworkID`. A missing or different ID adds network drift even when
the name and label match. Image-only updates retain the existing checks
of network labels, attachment names and resolved identities.
Missing or inconsistent evidence, file mounts, added or removed bindings,
multiple changes and combined drift are ineligible.

The diagnostic fingerprint binds the changed identities to the managed
container, application, service and binding. It grants no authority. The
underlying action remains DRIFT. Plain `update prepare` rejects the rotation.

## Beta 2.3 — optional review journal

Only `update prepare ... --secret-rotation` creates
`orisema-update-intent-v4-secret-rotation`. No manifest change or conversion of
v2/v3 records is required. Older binaries cannot read a store containing v4,
including closed reviews. Keep a compatible binary for the entire store.
Authorization is valid only for the prepared evidence. A review can end in
`REVIEW_CLOSED`, which records no execution or health result. See [CLI](CLI.md#secret-rotation-review).

## Beta 2.4 — Podman rotation apply

A fresh authorized v4 intent requires a separate operation-specific apply
confirmation. The journal stores the exact previous ID, rollback slot,
ordered pending steps and, on successful creation, the candidate ID.
No transient staging or file provider is supported. The old unit must be
running and expose its mounted secret IDs. Missing evidence blocks admission.
The full local image ID must match the previous container and is bound into
the configuration and plan fingerprints. Older v4 reviews without an image ID
can be inspected and closed. Close and prepare a new review before proceeding.
They cannot be authorized or applied. After admission, keep a Beta 2.4
or newer compatible binary. Beta 2.3 rejects execution evidence in v4 records.

## Beta 2.5 — Podman rotation outcomes

Use Beta 2.5 or newer for a store once v4 health observations, decisions or
rollback steps are recorded. Beta 2.4 rejects these records. No conversion
of an intact applied v4 candidate is required. Partial runtime mutations
cannot be replayed. See the [lab-only procedure](CLI.md#podman-rotation-verification-and-manual-rollback).

## Beta 2 store compatibility

Use one compatible CLI across the entire journal directory. These are
source milestones, not separate binary releases.

| Store contents | Reader and operator action |
| --- | --- |
| Image v2 or public configuration v3 | Existing contracts remain supported. No automatic conversion to v4. |
| Any v4 history, including REVIEW_CLOSED | Pre-v4 readers reject the shared store. Keep a v4-capable binary even after closure. |
| Legacy v4 review without immutable image ID | Inspect and close the review, then prepare again. Authorization and apply are blocked. |
| Admitted v4 execution | Use the current Beta 2 source. Beta 2.3 rejects execution evidence. A pending mutation requires diagnosis. |
| Health, decision or rollback evidence | Beta 2.4 rejects these snapshots. Use the current source including probe validation. |

Beta 2.6 and the source audit add no schema. For a binary downgrade,
retain a compatible recovery binary and preserve the original journal
directory. Never edit, remove or split records to bypass validation.
Installer version selection does not migrate journals or restore application
data. See the [audit](BETA2-AUDIT.md) and [release criteria](BETA2-RELEASE-GATE.md).

## Beta 2.8 single binding rotation

A second secret binding, even unchanged, leaves a secret identity change
as DRIFT in plan and BLOCKED in update plan. Rotation preparation cannot
reserve the application. This restriction does not change deploy, NOOP
comparison, image-only updates or public environment and network checks.

The v4 format and fingerprint remain unchanged. Earlier multi-binding
records retain these boundaries:

| Recorded state | Supported action |
| --- | --- |
| PENDING or PREPARING | Close with `update close-rotation`. Authorization and apply are blocked even with a matching old fingerprint. |
| Pending runtime mutation or no recorded candidate after admission | Preserve both slots and diagnose. Do not replay apply or edit the journal. |
| Candidate already recorded with no pending mutation | Continue verification or manual rollback only when the state allows it. Every binding must still match the original evidence. |
| Terminal history | Read normally. No conversion or new execution. |

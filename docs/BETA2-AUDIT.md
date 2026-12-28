# Beta 2 source audit

Scope: [#183](https://github.com/Orisema/Orisema-Infrastructure/issues/183)
originally through [#195](https://github.com/Orisema/Orisema-Infrastructure/pull/195)
at [2d1abaf](https://github.com/Orisema/Orisema-Infrastructure/commit/2d1abaf76a8e1d3be8895071ed58b8e58c525ade).
Updated for the Beta 2.9 [release automation](BETA2-RELEASE-GATE.md#beta-29-automation). **Release authorization is pending.**

## Single binding scope

The [maintainer decision](https://github.com/Orisema/Orisema-Infrastructure/issues/183#issuecomment-6855320248)
and [RFC-0009](RFC-0009-secret-reference-rotation.md) exclude multiple
secrets. The earlier planner accepted an unchanged second binding. Beta 2.8
counts every secret binding on the service. Exactly one existing Podman
binding may be present, and only its external identity may change. Unused
provider declarations do not count as mounts.

The [planner](../internal/planner/rotation.go) keeps multi-binding changes
as ordinary drift. The [update plan](../internal/updateplan/plan.go) blocks
even stale rotation evidence from an earlier planner. The [journal](../internal/operation/rotation.go)
rejects new multi-binding intents, authorization and apply. Existing v4
history remains readable. See [legacy reviews and candidates](COMPATIBILITY.md#beta-28-single-binding-rotation).

Regression evidence includes the [eligibility matrix](../internal/planner/rotation_test.go),
[legacy journal cases](../internal/operation/rotation_test.go) and the
two-mount negative case in the [race laboratory](BETA2-ROTATION-LAB.md).
Recheck the matrix on the release candidate.

## Operator contract

The [inventory](CLI-INVENTORY.md) covers 40 public paths. The help test
checks path membership, matching headings and rotation terms. Review
semantics against the [CLI](../cmd/orisema/main.go) and
[rotation continuation](../cmd/orisema/rotation_outcome.go) as well.

| Action | Boundary and durable outcome |
| --- | --- |
| plan, update plan | SECRET_ROTATION_PLAN describes drift. No lock reservation, write or permission to deploy. |
| update prepare with --secret-rotation | One pending v4 intent reserves the application. Plain prepare rejects rotation. |
| update authorize | Revalidate and confirm within five minutes of preparation. PREPARING authorizes no implicit mutation. |
| update close-rotation | Application name and service, no manifest or Podman. Explicit closure releases an unexecuted review even after expiry. |
| update apply | Separate confirmation within five minutes of authorization. Pin the image ID and secret identities. Preserve the previous ID. Candidate creation ends in APPLYING. |
| update verify | At most one observation. WAIT keeps VERIFYING. A terminal decision persists COMPLETED or RECOVERY_REQUIRED. Check the state even on exit zero. |
| update rollback | Only from intact RECOVERY_REQUIRED with explicit confirmation. Preserve the failed candidate and start the previous ID. |
| update rollback-verify | Only the running restored unit with matching probe and positive health can reach ROLLED_BACK. |

Use the [operator procedure](CLI.md#secret-rotation-review) for exact syntax.
The legacy recover operation handler uses the image/public configuration
fingerprint path. Use update rollback for v4. If a runtime step is pending,
preserve the journal, both units and external resources. Diagnose without
replaying the mutation. There is no automatic cleanup or data recovery.

## Evidence against the exit criteria

| Criterion | Evidence and limit |
| --- | --- |
| Prior human scope review | One binding in total. Check the unchanged second binding regression on the candidate. |
| Value and locator exclusion | The [laboratory](BETA2-ROTATION-LAB.md) checks literal markers in CLI streams, journal, snapshots and labels. Keep raw laboratory files private. |
| Identity, provider, target, permissions and timing | Negative cases include an image tag change, probe substitution, rejected file permissions and replacement under the same secret name after rename. File rotation remains unsupported. |
| Previous unit recoverable | Lost acknowledgement and replacement preserve the stopped ID. Manual rollback restores the same ID. Neither a host crash nor data restoration is covered. |
| Concurrent transitions and isolated runs | [Journal tests](../internal/operation/rotation_test.go) and five rootless modes must pass on the exact candidate. [PR #195 CI](https://github.com/Orisema/Orisema-Infrastructure/actions/runs/52309621671) covered the earlier PR head. The ordinary workflow does not run this entire matrix. |
| Documentation and compatibility | Review [store compatibility](COMPATIBILITY.md#beta-2-store-compatibility), the inventory and the downgrade procedure at candidate freeze. |
| Release decision | Record explicit maintainer authorization for the version and full SHA after the [release checks](BETA2-RELEASE-GATE.md). |

The audit adds no runtime command, manifest schema, journal migration,
provider or release trigger.

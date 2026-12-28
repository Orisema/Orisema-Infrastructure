#!/usr/bin/env bash
# Copyright 2026 Orisema contributors
# SPDX-License-Identifier: Apache-2.0
# Run on disposable Linux as an unprivileged user. No registry access.
set -euo pipefail
[[ $EUID != 0 && $(uname -s) == Linux ]] || exit 2
cd "$(dirname "$0")/.."
mode=${1:-healthy}
case "$mode" in
 healthy|rollback|race|interrupt|replace) ;;
 *) exit 2 ;;
esac
umask 077
lab=$(mktemp -d /tmp/orisema-rotation.XXXXXXXX)
echo "Isolated laboratory: $lab"
export ORISEMA_LAB_ROOT="$lab" XDG_RUNTIME_DIR="$lab" DISABLE_HC_SYSTEMD=true
export ORISEMA_LAB_PODMAN
ORISEMA_LAB_PODMAN=$(command -v podman)
unset CONTAINER_HOST CONTAINER_CONNECTION
go build -o "$lab/orisema" ./cmd/orisema
cd "$lab"
mkdir image
cat > probe.go <<'GO'
package main
import ("os"; "time")
func main() {
 if len(os.Args)>1 {
  if os.Args[1]=="fail" {if os.WriteFile("/fail",nil,0600)!=nil {os.Exit(2)};return}
  if _,err:=os.Stat("/fail");err==nil {os.Exit(1)}
  return
 }
 for { time.Sleep(time.Hour) }
}
GO
CGO_ENABLED=0 go build -o image/probe probe.go
mkdir image/bin
ln -s /probe image/bin/sh
tar -cf probe.tar -C image probe bin
cat > podman <<'SH'
#!/bin/sh
set -eu
if [ "$1" = run ]; then
 shift
 set -- run --network=none --cgroups=disabled "$@"
fi
# Record verbs only. Inject faults in the isolated client, never in Orisema.
case "$1" in
 stop|rename|run|start) echo "$1" >> "$ORISEMA_LAB_ROOT/effects" ;;
esac
if [ "$1" = rename ] && [ -f "$ORISEMA_LAB_ROOT/fault" ]; then
 read -r fault < "$ORISEMA_LAB_ROOT/fault"
 "$ORISEMA_LAB_PODMAN" --remote=false --root "$ORISEMA_LAB_ROOT/root" \
  --runroot "$ORISEMA_LAB_ROOT/storage" --storage-driver vfs --cgroup-manager cgroupfs "$@"
 case "$fault" in
  interrupt) exit 91 ;; # Rename succeeded but the acknowledgement was lost.
  replace)
   "$0" secret rm lab-new >/dev/null
   # Podman 5.7 rejects "-" when stdin is a redirected regular file.
   "$0" secret create lab-new "$ORISEMA_LAB_ROOT/replacement" >/dev/null
   exit 0 ;;
 esac
fi
exec "$ORISEMA_LAB_PODMAN" --remote=false --root "$ORISEMA_LAB_ROOT/root" \
 --runroot "$ORISEMA_LAB_ROOT/storage" --storage-driver vfs --cgroup-manager cgroupfs "$@"
SH
chmod 700 podman
export PATH="$lab:$PATH"
podman import --change 'CMD ["/probe"]' probe.tar localhost/rotation:lab >/dev/null
# Keep synthetic inputs separate from operator-visible evidence.
canary=$(od -An -N24 -tx1 /dev/urandom | tr -d ' \n')
[[ ${#canary} == 48 ]]
mkdir evidence
assert_redacted() {
 local status=0
 printf '%s\n' "$canary" lab-old lab-new lab-fixed private-source- | LC_ALL=C grep -aF -f - -- "$@" >/dev/null || status=$?
 if [[ $status != 1 ]]; then
  echo "Evidence contains a canary or could not be checked" >&2
  return 1
 fi
}
# Check both streams before forwarding any CLI output, including failures.
orisema() {
 local output rc=0
 output=$(mktemp "$lab/evidence/cli.XXXXXXXX") || exit 1
 "$lab/orisema" "$@" >"$output" 2>"$output.err" || rc=$?
 assert_redacted "$output" "$output.err" || exit 1
 cat "$output"
 cat "$output.err" >&2
 return "$rc"
}
for phase in old new; do
 printf '%s-%s' "$canary" "$phase" | podman secret create "lab-$phase" - >/dev/null
 cat > "$phase.yaml" <<YAML
apiVersion: orisema.dev/v1alpha3
kind: Application
name: demo
secrets:
  - name: token
    source:
      podman:
        name: lab-$phase
services:
  - name: web
    image: localhost/rotation:lab
    secrets:
      - name: token
        target: key
    healthcheck:
      command: "/probe check"
      interval: 30s
      timeout: 5s
      retries: 1
YAML
done
j="$lab/journal"
orisema operation init --journal "$j"
echo DEPLOY | orisema deploy --journal "$j" old.yaml
previous=$(podman inspect orisema-demo-web --format '{{.Id}}')
if [[ $mode == race ]]; then
 # A second, unchanged mount must not be confused with a single mount
 # whose external identity changes. Ordinary deploy and NOOP still work.
 printf '%s-fixed' "$canary" | podman secret create lab-fixed - >/dev/null
 for phase in old new; do
  awk '
   /^name: demo$/ {print "name: pair"; next}
   /^services:/ {
    print "  - name: fixed"
    print "    source:"
    print "      podman:"
    print "        name: lab-fixed"
   }
   /^    healthcheck:/ {
    print "      - name: fixed"
    print "        target: second"
   }
   {print}
  ' "$phase.yaml" >"pair-$phase.yaml"
 done
 echo DEPLOY | orisema deploy --journal "$j" pair-old.yaml >pair-deploy.txt
 pair=$(podman inspect orisema-pair-web --format '{{.Id}}')
 podman inspect "$pair" --format '{{json .Config.Labels}}' >evidence/pair.labels
 orisema plan pair-old.yaml >pair-noop.txt
 grep -Fq '[NOOP]' pair-noop.txt
 cp effects pair-effects.txt
 orisema plan pair-new.yaml >pair-plan.txt
 orisema update plan pair-new.yaml >pair-update.txt
 grep -Fq '[DRIFT]' pair-plan.txt
 grep -Fq '[BLOCKED]' pair-update.txt
 if grep -Fq SECRET_ROTATION_PLAN pair-plan.txt pair-update.txt; then exit 1; fi
 if orisema update prepare pair-new.yaml web --journal "$j" --secret-rotation >pair-prepare.txt 2>&1; then exit 1; fi
 grep -Fq 'secret rotation requires exclusive eligible drift' pair-prepare.txt
 cmp effects pair-effects.txt
 [[ $(podman inspect orisema-pair-web --format '{{.Id}} {{.State.Running}}') == "$pair true" ]]
 ! compgen -G "$j/update-*.json" >/dev/null || exit 1
 echo "PASS: unchanged second binding blocked rotation before intent or mutation"

 # A private parent under HOME allows testing the file mode independently
 # of the world-writable /tmp parent. File rotation is deliberately unsupported.
 source_dir=$(mktemp -d "$HOME/.orisema-rotation.XXXXXXXX")
 source_file="$source_dir/private-source-token"
 trap 'rm -f -- "$source_file"; rmdir -- "$source_dir"' EXIT
 printf '%s-file' "$canary" > "$source_file"
 sed -e 's/podman:/file:/' -e "s|name: lab-new|path: $source_file|" new.yaml > file.yaml
 sed 's/target: key/target: other/' new.yaml > target.yaml
 for scenario in file permissions target; do
  manifest=file.yaml
  reason='secret rotation requires exclusive eligible drift'
  case "$scenario" in
   permissions) chmod 0644 "$source_file"; reason='secret resolution failed' ;;
   target) manifest=target.yaml ;;
  esac
  if orisema update prepare "$manifest" web --journal "$j" --secret-rotation >"$scenario.txt" 2>&1; then exit 1; fi
  grep -Fq "$reason" "$scenario.txt"
  ! compgen -G "$j/update-*.json" >/dev/null || exit 1
 done
 [[ $(podman inspect orisema-demo-web --format '{{.Id}} {{.State.Running}}') == "$previous true" ]]
 echo "PASS: unsupported provider, unsafe permissions and target drift rejected"
fi
orisema update plan new.yaml >plan.txt
orisema update prepare new.yaml web --journal "$j" --secret-rotation >prepare.txt
id=$(awk '/^Update intent persisted:/ {print $4}' prepare.txt)
[[ $id =~ ^update-[a-f0-9]{24}$ ]]
args=(new.yaml web --journal "$j" --operation "$id")
echo "AUTHORIZE SECRET ROTATION demo/web $id" | orisema update authorize "${args[@]}"
# Repoint the same tag after authorization. Admission must leave the
# original running and the PREPARING journal byte-for-byte unchanged.
original_image=$(podman inspect orisema-demo-web --format '{{.Image}}')
echo revision-2 > image/revision
tar -cf changed.tar -C image probe bin revision
podman import --change 'CMD ["/probe"]' changed.tar localhost/rotation:lab >/dev/null
other_image=$(podman image inspect --format '{{.Id}}' localhost/rotation:lab)
[[ $other_image != "$original_image" ]]
cp "$j/$id.json" before-apply.json
if echo "APPLY SECRET ROTATION demo/web $id" | orisema update apply "${args[@]}" >blocked.txt 2>&1; then
 echo "Unexpected admission after image tag change" >&2
 exit 1
fi
grep -Fq 'rotation admission blocked' blocked.txt
cmp before-apply.json "$j/$id.json"
[[ $(podman inspect orisema-demo-web --format '{{.Id}} {{.State.Running}}') == "$previous true" ]]
podman untag "$other_image" localhost/rotation:lab
podman tag "$original_image" localhost/rotation:lab
echo "PASS: changed tag rejected before stop"
backup=orisema-rollback-${id#update-}
apply_rotation() {
 orisema update apply "${args[@]}" <<<"APPLY SECRET ROTATION demo/web $id"
}
check_evidence() {
 local container
 for container in "$@"; do
  podman inspect "$container" --format '{{json .Config.Labels}}' >"evidence/$container.labels"
 done
 assert_redacted evidence/* "$j"/*.json ./*.txt ./*.json
 echo "PASS: CLI streams, journal, snapshots and labels checked for canaries"
}
: > effects
if [[ $mode == interrupt || $mode == replace ]]; then
 expected=rename-previous
 original_secret=$(podman secret inspect lab-new --format '{{.ID}}')
 printf '%s-replacement' "$canary" > replacement
 echo "$mode" > fault
 if apply_rotation >interrupted.txt 2>&1; then exit 1; fi
 grep -q 'rotation interrupted' interrupted.txt
 if [[ $mode == replace ]]; then
  expected=create-candidate
  replacement_secret=$(podman secret inspect lab-new --format '{{.ID}}')
  [[ -n $original_secret && -n $replacement_secret && $replacement_secret != "$original_secret" ]]
 fi
 cp "$j/$id.json" interrupted.json
 orisema operation diagnose --journal "$j" >diagnosis.txt
 grep -Fq "pending runtime step: $expected" diagnosis.txt
 grep -Fq 'automatic resume safe: false' diagnosis.txt
 grep -Fq "previous=$previous backup=$backup" diagnosis.txt
 if apply_rotation >replay.txt 2>&1; then exit 1; fi
 if orisema update verify "${args[@]}" >verify.txt 2>&1; then exit 1; fi
 cmp interrupted.json "$j/$id.json"
 [[ $(cat effects) == $'stop\nrename' ]]
 [[ $(podman inspect "$backup" --format '{{.Id}} {{.State.Running}}') == "$previous false" ]]
 [[ $(podman ps -aq --no-trunc) == "$previous" ]]
 check_evidence "$previous"
 echo "PASS: $mode preserved previous ID, pending $expected and blocked replay"
 podman rm "$previous" >/dev/null
 podman secret rm lab-old lab-new >/dev/null
 podman rmi localhost/rotation:lab "$other_image" >/dev/null
 exit 0
fi
if [[ $mode == race ]]; then
 apply_rotation >first.txt 2>&1 & first=$!
 apply_rotation >second.txt 2>&1 & second=$!
 a=0; b=0
 wait "$first" || a=$?
 wait "$second" || b=$?
 [[ $a:$b == 0:1 || $a:$b == 1:0 ]]
 [[ $(cat effects) == $'stop\nrename\nrun' ]]
 cat first.txt second.txt >apply.txt
 echo "PASS: two apply processes, one successful mutation sequence"
else
 apply_rotation >apply.txt
fi
candidate=$(podman inspect orisema-demo-web --format '{{.Id}}')
[[ $(podman inspect orisema-demo-web --format '{{.Image}}') == "$original_image" ]]
[[ $candidate != "$previous" && $previous == "$(podman inspect "$backup" --format '{{.Id}}')" ]]
[[ $(podman inspect "$backup" --format '{{.State.Running}}') == false ]]
[[ $(podman inspect orisema-demo-web --format '{{.State.Running}}') == true ]]
[[ $(podman inspect orisema-demo-web --format '{{(index .Config.Secrets 0).ID}}') == "$(podman secret inspect lab-new --format '{{.ID}}')" ]]
[[ $(podman inspect "$backup" --format '{{(index .Config.Secrets 0).ID}}') == "$(podman secret inspect lab-old --format '{{.ID}}')" ]]
grep -Fq "Rotation candidate created: $candidate state=APPLYING" apply.txt
grep -Fq "\"candidateId\": \"$candidate\"" "$j/$id.json"
if grep -Eq 'lab-old|lab-new' prepare.txt apply.txt "$j/$id.json"; then exit 1; fi
echo "PASS: candidate and preserved unit have the expected IDs and mounts"
cp "$j/$id.json" before-verify.json
sed 's/interval: 30s/interval: 45s/' new.yaml > drift.yaml
if orisema update verify drift.yaml "${args[@]:1}" >drift.txt 2>&1; then exit 1; fi
cmp before-verify.json "$j/$id.json"
grep -q 'rotation blocked' drift.txt
echo "PASS: service drift blocked without recording health"
# A replacement probe can report healthy under the very same container ID.
check_probe_drift() {
 local container=$1 command=$2
 cp "$j/$id.json" before-probe.json
 podman update --health-cmd "/probe other" "$container" >/dev/null
 podman healthcheck run "$container"
 [[ $(podman inspect "$container" --format '{{.Config.Healthcheck.Test}}') == '[CMD-SHELL /probe other]' ]]
 if orisema update "$command" "${args[@]}" >probe-drift.txt 2>&1; then exit 1; fi
 grep -q 'rotation blocked' probe-drift.txt
 cmp before-probe.json "$j/$id.json"
 podman update --health-cmd "/probe check" "$container" >/dev/null
 echo "PASS: $command rejected a substituted probe without changing the journal"
}
if [[ $mode != rollback ]]; then
 check_probe_drift "$candidate" verify
 podman healthcheck run "$candidate"
 orisema update verify "${args[@]}" | tee outcome.txt
 grep -q 'state=COMPLETED' outcome.txt
else
 podman exec "$candidate" /probe fail
 if podman healthcheck run "$candidate"; then exit 1; fi
 orisema update verify "${args[@]}" | tee outcome.txt
 grep -q 'state=RECOVERY_REQUIRED' outcome.txt
 cp "$j/$id.json" before-rollback.json
 if echo NO | orisema update rollback "${args[@]}" >cancel.txt 2>&1; then exit 1; fi
 cmp before-rollback.json "$j/$id.json"
 echo "ROLLBACK UPDATE demo/web $id" | orisema update rollback "${args[@]}" | tee -a outcome.txt
 [[ $(podman inspect orisema-demo-web --format '{{.Id}} {{.State.Running}}') == "$previous true" ]]
 [[ $(podman inspect "orisema-failed-${id#update-}" --format '{{.Id}} {{.State.Running}}') == "$candidate false" ]]
 check_probe_drift "$previous" rollback-verify
 podman healthcheck run "$previous"
 orisema update rollback-verify "${args[@]}" | tee -a outcome.txt
 grep -q 'state=ROLLED_BACK' outcome.txt
fi
if grep -Eq 'lab-old|lab-new' outcome.txt "$j/$id.json"; then exit 1; fi
check_evidence "$previous" "$candidate"
# Explicit teardown only after every assertion succeeds. Preserve on failure.
podman rm -f "$candidate" "$previous" >/dev/null
if [[ $mode == race ]]; then
 podman rm -f "$pair" >/dev/null
 podman secret rm lab-fixed >/dev/null
fi
podman secret rm lab-old lab-new >/dev/null
podman rmi localhost/rotation:lab "$other_image" >/dev/null

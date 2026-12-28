#!/usr/bin/env bash
# Copyright 2026 Orisema contributors
# SPDX-License-Identifier: Apache-2.0
# Run on disposable Linux as an unprivileged user. No registry access.
set -euo pipefail
[[ $EUID != 0 && $(uname -s) == Linux ]] || exit 2
cd "$(dirname "$0")/.."
mode=${1:-healthy}
[[ $mode == healthy || $mode == rollback ]] || exit 2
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
exec "$ORISEMA_LAB_PODMAN" --remote=false --root "$ORISEMA_LAB_ROOT/root" \
 --runroot "$ORISEMA_LAB_ROOT/storage" --storage-driver vfs --cgroup-manager cgroupfs "$@"
SH
chmod 700 podman
export PATH="$lab:$PATH"
podman import --change 'CMD ["/probe"]' probe.tar localhost/rotation:lab >/dev/null
for phase in old new; do
 head -c 32 /dev/urandom | podman secret create "lab-$phase" - >/dev/null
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
echo "APPLY SECRET ROTATION demo/web $id" | orisema update apply "${args[@]}" >apply.txt
backup=orisema-rollback-${id#update-}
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
if [[ $mode == healthy ]]; then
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
# Explicit teardown only after every assertion succeeds. Preserve on failure.
podman rm -f "$candidate" "$previous" >/dev/null
podman secret rm lab-old lab-new >/dev/null
podman rmi localhost/rotation:lab "$other_image" >/dev/null

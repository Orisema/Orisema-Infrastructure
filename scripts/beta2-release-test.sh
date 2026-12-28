#!/usr/bin/env bash
# Copyright 2026 Orisema contributors
# SPDX-License-Identifier: Apache-2.0
# Offline regression tests. Optional arguments are two local build directories.
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
export VERSION=v0.1.0-beta.2 PREVIOUS_VERSION=v0.1.0-beta.1
export COMMIT=${COMMIT:-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa}
export EVIDENCE_DIR="$work" FIXTURES="$work"
reject() {
  if "$@" >/dev/null 2>&1; then
    echo "unexpected success: $*" >&2
    exit 1
  fi
}
printf 'version=%s\ncommit=%s\n' "$VERSION" "$COMMIT" >"$work/environment.txt"
printf 'beta2_source_gate=passed\ncommit=%s\n' "$COMMIT" >"$work/result.txt"
printf '%s=passed\n' dependencies vet tests race podman-{healthy,rollback,race,interrupt,replace} \
  build archives rebuild reproducible installer >"$work/checks.txt"
echo 'packages=16 top_level_tests_passed=229' >"$work/tests.txt"
cp "$work/tests.txt" "$work/race.txt"
printf '%064d  orisema_linux_%s.tar.gz\n' 1 amd64 2 arm64 >"$work/checksums.txt"
[[ $(bash scripts/beta2-release-evidence.sh) == "$(sha256sum "$work/checksums.txt" | cut -d' ' -f1)" ]]
for file in environment result tests race checks checksums; do
  mv "$work/$file.txt" "$work/saved"
  reject bash scripts/beta2-release-evidence.sh
  mv "$work/saved" "$work/$file.txt"
done
reject env COMMIT=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb bash scripts/beta2-release-evidence.sh
sed -i '/podman-replace/d' "$work/checks.txt"
reject bash scripts/beta2-release-evidence.sh

fixture() {
  local dir=$work/$1
  mkdir "$dir"
  if [[ -n $3 ]]; then
    cp "$3"/{orisema_linux_amd64.tar.gz,checksums.txt} "$dir/"
  else
    printf '#!/bin/sh\necho "Orisema Infrastructure"\necho "Version: %s"\necho "Commit: %s"\necho "OS/Arch: linux/amd64"\n' "$1" "$2" >"$dir/orisema"
    tar -C "$dir" -czf "$dir/orisema_linux_amd64.tar.gz" orisema
    (cd "$dir" && sha256sum orisema_linux_amd64.tar.gz >checksums.txt)
  fi
  touch "$dir/checksums.txt.sigstore.json"
}
fixture "$PREVIOUS_VERSION" f78cc1d218a3fe3b148263419db1d88d6b2b809c "${1:-}"
fixture "$VERSION" "$COMMIT" "${2:-}"
# Only transport and remote trust services are simulated.
cat >"$work/curl" <<'SH'
#!/bin/bash
set -eu
while [[ $1 != --output ]]; do shift; done
cp "$FIXTURES/${3##*/download/}" "$2"
SH
printf '#!/bin/sh\nexit 0\n' >"$work/gh"
cp "$work/gh" "$work/cosign"
chmod +x "$work"/{gh,cosign,curl}
export PATH="$work:$PATH"
bash scripts/beta2-upgrade.sh --previous-only
bash scripts/beta2-upgrade.sh
reject env PREVIOUS_VERSION=v0.1.0-alpha.9 bash scripts/beta2-upgrade.sh
reject env COMMIT=cccccccccccccccccccccccccccccccccccccccc bash scripts/beta2-upgrade.sh
echo 'Beta 2 release regressions passed'

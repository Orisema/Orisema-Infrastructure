#!/usr/bin/env bash
# Copyright 2026 Orisema contributors
# SPDX-License-Identifier: Apache-2.0
# Technical evidence only. Never tag, publish or approve a release here.
set -euo pipefail
umask 077
root=$(cd -- "$(dirname -- "$0")/.." && pwd -P)
cd "$root"
version=${VERSION:?VERSION is required}
commit=${COMMIT:?COMMIT is required}
evidence=${EVIDENCE_DIR:?EVIDENCE_DIR is required}
fail() { echo "Beta 2 gate: $1" >&2; exit 1; }
[[ $version == v0.1.0-beta.2 ]] || fail "unexpected version"
[[ $commit =~ ^[0-9a-f]{40}$ ]] || fail "expected full lowercase commit SHA"
[[ $EUID != 0 && $(uname -s) == Linux && $(uname -m) == x86_64 ]] || fail "use unprivileged Linux AMD64"
[[ $evidence == /* && ! -e $evidence && ! -L $evidence ]] || fail "expected a new absolute evidence directory"
evidence=$(realpath -m -- "$evidence")
[[ $evidence != "$root"/* ]] || fail "keep evidence outside the checkout"
check_source() {
 local head status
 head=$(git rev-parse --verify HEAD)
 [[ $head == "$commit" ]] || fail "checkout differs from COMMIT"
 status=$(git status --porcelain --untracked-files=all)
 [[ -z $status ]] || fail "dirty checkout"
}
check_source
mkdir -m 0700 -- "$evidence"
# Build from tracked files only. Keep test outputs and laboratory paths
# out of the small evidence bundle.
work=$(mktemp -d /tmp/orisema-beta2-gate.XXXXXXXX)
# Keep Git metadata for the same Go VCS stamp as the release checkout.
git clone -q --no-local --no-tags --depth=1 --no-checkout "$root" "$work/src"
git -C "$work/src" checkout -q --detach "$commit"
export VERSION="$version" COMMIT="$commit" GOWORK=off
SOURCE_DATE_EPOCH=$(git show -s --format=%ct "$commit")
export SOURCE_DATE_EPOCH
{
 printf 'version=%s\ncommit=%s\n' "$version" "$commit"
 date -u +%Y-%m-%dT%H:%M:%SZ
 uname -smr
 go version
 podman --version
} >"$evidence/environment.txt"
cd "$work/src"
check_source
run_check() {
 local name=$1
 shift
 echo "Checking $name"
 if ! "$@" >"$work/$name.log" 2>&1; then
  fail "$name failed. Inspect private log $work/$name.log"
 fi
 printf '%s=passed\n' "$name" >>"$evidence/checks.txt"
}
run_check dependencies go mod verify
run_check vet go vet ./...
run_check tests go test -count=1 ./...
run_check race go test -count=1 -race -ldflags=-linkmode=external ./...
for mode in healthy rollback race interrupt replace; do
 run_check "podman-$mode" bash scripts/beta2-rotation-apply-lab.sh "$mode"
done
export OUTPUT_DIR="$work/dist"
run_check build scripts/build-release.sh
run_check archives scripts/verify-release.sh
run_check rebuild env OUTPUT_DIR="$work/rebuilt" scripts/build-release.sh
run_check reproducible cmp "$OUTPUT_DIR/checksums.txt" "$work/rebuilt/checksums.txt"
run_check installer env ORISEMA_SYSTEM_LAB=0 ORISEMA_LAB_VERSION="$version" scripts/alpha9-installer-lab.sh
cp "$OUTPUT_DIR/checksums.txt" "$evidence/"
check_source
cd "$root"
check_source
printf 'beta2_source_gate=passed\ncommit=%s\n' "$commit" >"$evidence/result.txt"
echo "Technical checks passed. Keep $work private. Human release approval is still required."

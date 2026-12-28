#!/usr/bin/env bash
# Copyright 2026 Orisema contributors
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
[[ $VERSION == v0.1.0-beta.2 && $PREVIOUS_VERSION == v0.1.0-beta.1 ]]
[[ $COMMIT =~ ^[0-9a-f]{40}$ ]]
previous_commit=f78cc1d218a3fe3b148263419db1d88d6b2b809c
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
bin=$work/bin/orisema
install_version() {
  sh "$root/install.sh" --bin-dir "$work/bin" --version "$@"
}
verify_version() {
  local report
  report=$("$bin" version)
  grep -Fx "Version: $1" <<<"$report"
  grep -Fx "Commit: $2" <<<"$report"
}
install_version "$PREVIOUS_VERSION"
verify_version "$PREVIOUS_VERSION" "$previous_commit"
case ${1:-} in
  --previous-only) exit 0 ;;
  '') ;;
  *) exit 1 ;;
esac
install_version "$VERSION"
verify_version "$VERSION" "$COMMIT"
sha256sum "$bin" >"$work/installed.sha256"
if install_version "$PREVIOUS_VERSION" >"$work/refusal" 2>&1; then
  echo 'implicit downgrade unexpectedly succeeded' >&2
  exit 1
fi
grep -Fq "requested version is older than $VERSION; use --allow-downgrade explicitly" "$work/refusal"
sha256sum --check --status "$work/installed.sha256"
verify_version "$VERSION" "$COMMIT"
install_version "$PREVIOUS_VERSION" --allow-downgrade
verify_version "$PREVIOUS_VERSION" "$previous_commit"
install_version "$VERSION"
verify_version "$VERSION" "$COMMIT"
sha256sum --check --status "$work/installed.sha256"
HOME="$work/home" XDG_BIN_HOME="$work/bin" sh "$root/uninstall.sh" --user
[[ ! -e $bin && ! -L $bin ]]

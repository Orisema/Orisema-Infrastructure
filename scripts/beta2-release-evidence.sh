#!/usr/bin/env bash
# Copyright 2026 Orisema contributors
# SPDX-License-Identifier: Apache-2.0
# Emit only the digest passed between the read-only and publication jobs.
set -euo pipefail
[[ $COMMIT =~ ^[0-9a-f]{40}$ && $VERSION == v0.1.0-beta.2 ]]
cd "${EVIDENCE_DIR:?}"
printf 'beta2_source_gate=passed\ncommit=%s\n' "$COMMIT" | cmp - result.txt
printf 'version=%s\ncommit=%s\n' "$VERSION" "$COMMIT" | cmp - <(head -2 environment.txt)
printf '%s=passed\n' dependencies vet tests race podman-{healthy,rollback,race,interrupt,replace} \
  build archives rebuild reproducible installer | cmp - checks.txt
for suite in tests race; do
  [[ $(cat "$suite.txt") =~ ^packages=([1-9][0-9]*)\ top_level_tests_passed=([1-9][0-9]*)$ ]]
  (( BASH_REMATCH[2] >= BASH_REMATCH[1] ))
done
awk 'NF != 2 || length($1) != 64 || $1 ~ /[^a-f0-9]/ { exit 1 }
     NR == 1 && $2 != "orisema_linux_amd64.tar.gz" { exit 1 }
     NR == 2 && $2 != "orisema_linux_arm64.tar.gz" { exit 1 }
     END { if (NR != 2) exit 1 }' checksums.txt
sha256sum checksums.txt | cut -d" " -f1

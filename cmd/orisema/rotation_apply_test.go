// Copyright 2026 Orisema contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Orisema/Orisema-Infrastructure/internal/operation"
)

func TestRotationApplyBoundaries(t *testing.T) {
	for _, tc := range []struct{ mode, effects, pending string }{
		{"success", "stop rename run", ""},
		{"retagged", "", ""}, {"unavailable", "", ""}, {"changed-image-id", "", ""},
		{"retagged-after-stop", "stop", "rename-previous"},
		{"retagged-after-rename", "stop rename", "create-candidate"},
		{"occupied", "", ""}, {"changed", "", ""}, {"missing-mount", "", ""}, {"owner", "", ""},
		{"stop-error", "stop", "stop-previous"},
		{"after-stop", "stop", "rename-previous"},
		{"rename-error", "stop rename", "rename-previous"},
		{"after-rename", "stop rename", "create-candidate"},
		{"lost-backup", "stop rename", "create-candidate"},
		{"manifest-change", "stop rename", "create-candidate"},
		{"run-error", "stop rename run", "create-candidate"},
		{"bad-output", "stop rename run", "create-candidate"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			path, journal := rotationLab(t)
			dir := filepath.Dir(path)
			t.Setenv("MODE", "")
			t.Setenv("IMAGE", strings.Repeat("3", 64))
			t.Setenv("OTHER", strings.Repeat("4", 64))
			t.Setenv("APP_PATH", path)
			t.Setenv("PREVIOUS", strings.Repeat("1", 64))
			t.Setenv("CANDIDATE", strings.Repeat("2", 64))
			script := `#!/bin/sh
set -eu
name=orisema-demo-web
status=running
running=true
if [ -f "$CALLS.stop" ]; then status=exited; running=false; fi
if [ -f "$CALLS.rename" ]; then read -r name < "$CALLS.rename"; fi
case "$1" in
image)
 [ "$*" = "image inspect --format {{.Id}} -- nginx:1" ] || exit 90
 case "$MODE:$status:$name" in
 unavailable:*) exit 91 ;;
 retagged:*|retagged-after-stop:exited:*|retagged-after-rename:*:orisema-rollback-*) echo "$OTHER" ;;
 *) echo "sha256:$IMAGE" ;;
 esac ;;
secret)
 [ "$2 $3" = "inspect private-new" ] || exit 93
 id=bbbbbbbbbbbbbbbbbbbbbbbbb
 case "$MODE:$status:$name" in
 changed:*|after-stop:exited:*|after-rename:*:orisema-rollback-*) id=ccccccccccccccccccccccccc ;;
 esac
 printf '[{"ID":"%s","Spec":{"Name":"private-new"}}]' "$id" ;;
ps)
 printf '[{"Names":["%s"]}' "$name"
 if [ "$MODE" = occupied ]; then printf ',{"Names":["%s"]}' "$BACKUP"; fi
 printf ']' ;;
inspect)
 [ "$4" = "$name" ] || exit 94
 owner=demo
 [ "$MODE" != owner ] || owner=other
 prev=$PREVIOUS
 image=$IMAGE
 [ "$MODE" != changed-image-id ] || image=$OTHER
 if [ "$MODE" = lost-backup ] && [ -f "$CALLS.rename" ];then prev=$CANDIDATE; fi
 mounts='[{"Name":"private-old","ID":"aaaaaaaaaaaaaaaaaaaaaaaaa"}]'
 [ "$MODE" != missing-mount ] || mounts=null
 printf '[{"Id":"%s","Name":"%s","Image":"%s","State":{"Status":"%s","Running":%s},"Config":{"Image":"nginx:1","Secrets":%s,"Labels":{"dev.orisema.managed":"true","dev.orisema.app":"%s","dev.orisema.service":"web","dev.orisema.secret.key":"podman:aaaaaaaaaaaaaaaaaaaaaaaaa","dev.orisema.secret-binding.key":"podman:token"},"Healthcheck":{"Test":["CMD-SHELL","nginx -t"],"Interval":30000000000,"Timeout":5000000000,"Retries":3}}}]' "$prev" "$name" "$image" "$status" "$running" "$mounts" "$owner" ;;
stop)
 echo stop >> "$CALLS"
 [ "$2" = "$PREVIOUS" ] && [ "$MODE" != stop-error ] || exit 95
 echo stopped > "$CALLS.stop" ;;
rename)
 echo rename >> "$CALLS"
 [ "$2" = "$PREVIOUS" ] && [ "$3" = "$BACKUP" ] && [ "$MODE" != rename-error ] || exit 96
 echo "$3" > "$CALLS.rename"
 if [ "$MODE" = manifest-change ];then echo 'invalid: true' >> "$APP_PATH"; fi ;;
run)
 echo run >> "$CALLS"
 case "$*" in
 *private-*|*--replace*) exit 97 ;;
 *"--name orisema-demo-web "*"dev.orisema.secret-binding.key=podman:token "*"--secret bbbbbbbbbbbbbbbbbbbbbbbbb,target=key,type=mount --pull=never $IMAGE") ;;
 *) exit 98 ;;
 esac
 echo private-old >&2
 if [ "$MODE" = run-error ];then exit 99;fi
 if [ "$MODE" = bad-output ];then echo private-new;else echo "$CANDIDATE";fi ;;
*) echo unexpected >> "$CALLS";exit 100 ;;
esac
`
			if err := os.WriteFile(filepath.Join(dir, "podman"), []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			invoke := func(ok bool, answer string, args ...string) string {
				t.Helper()
				var out bytes.Buffer
				code := run(args, strings.NewReader(answer+"\n"), &out, &out)
				if (code == 0) != ok || strings.Contains(out.String(), "private-") {
					t.Fatalf("unexpected CLI response for %s, code %d: %s", args[1], code, out.String())
				}
				return out.String()
			}
			result := invoke(true, "", "update", "prepare", path, "web", "--journal", journal, "--secret-rotation")
			id := strings.TrimPrefix(strings.Split(result, "\n")[0], "Update intent persisted: ")
			t.Setenv("BACKUP", operation.RotationBackupName(id))
			args := []string{"update", "authorize", path, "web", "--journal", journal, "--operation", id}
			invoke(true, "AUTHORIZE SECRET ROTATION demo/web "+id, args...)
			args[1] = "apply"
			invoke(false, "APPLY UPDATE demo/web", args...)
			t.Setenv("MODE", tc.mode)
			answer := "APPLY SECRET ROTATION demo/web " + id
			invoke(tc.mode == "success", answer, args...)
			if tc.effects != "" {
				invoke(false, answer, args...)
			}
			if tc.mode == "success" {
				for _, command := range []string{"verify", "rollback", "rollback-verify"} {
					args[1] = command
					invoke(false, "", args...)
				}
				invoke(false, "CLOSE SECRET ROTATION demo/web "+id, "update", "close-rotation", "demo", "web", "--journal", journal, "--operation", id)
				diagnosis := invoke(true, "", "operation", "diagnose", "--journal", journal)
				if !strings.Contains(diagnosis, "state=APPLYING") || !strings.Contains(diagnosis, "pending runtime step: none") {
					t.Fatal("missing apply diagnosis")
				}
			}
			effects, err := os.ReadFile(os.Getenv("CALLS"))
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if strings.Join(strings.Fields(string(effects)), " ") != tc.effects {
				t.Fatalf("effects: %q", effects)
			}
			store, err := operation.OpenExistingStore(journal)
			if err != nil {
				t.Fatal(err)
			}
			op, err := store.Load(id)
			if err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join(journal, id+".json"))
			if err != nil || bytes.Contains(data, []byte("private-")) {
				t.Fatal("unsafe journal")
			}
			if tc.effects == "" {
				if op.State != operation.Preparing || op.Execution != nil {
					t.Fatal("unexpected admission")
				}
			} else if op.State != operation.Applying || op.Execution == nil || op.Execution.PendingStep != tc.pending || (op.Execution.CandidateID == os.Getenv("CANDIDATE")) != (tc.mode == "success") {
				t.Fatal("inconsistent execution boundary")
			}
		})
	}
}

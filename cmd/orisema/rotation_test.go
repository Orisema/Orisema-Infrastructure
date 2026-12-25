// Copyright 2026 Orisema contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func rotationLab(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	path := filepath.Join(dir, "app.yaml")
	journal := filepath.Join(dir, "journal")
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(content), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write(path, `apiVersion: orisema.dev/v1alpha3
kind: Application
name: demo
secrets:
  - name: token
    source:
      podman:
        name: private-new
services:
  - name: web
    image: nginx:1
    secrets:
      - name: token
        target: key
    healthcheck:
      command: nginx -t
      interval: 30s
      timeout: 5s
      retries: 3
`)
	t.Setenv("CALLS", filepath.Join(dir, "unexpected"))
	write(filepath.Join(dir, "podman"), `#!/bin/sh
case "$*" in
 "image inspect --format {{.Id}} -- nginx:1") echo 3333333333333333333333333333333333333333333333333333333333333333 ;;
 "secret inspect private-new")
  [ "$FAIL" = yes ] && exit 1
  printf '[{"ID":"%s","Spec":{"Name":"private-new"}}]\n' "${DESIRED_ID:-bbbbbbbbbbbbbbbbbbbbbbbbb}" ;;
 "ps -a --format json") echo '[{"Names":["orisema-demo-web"]}]' ;;
 "inspect --type container orisema-demo-web")
 echo '[{"Id":"current","Image":"3333333333333333333333333333333333333333333333333333333333333333","Config":{"Image":"nginx:1","Secrets":[{"Name":"private-old","ID":"aaaaaaaaaaaaaaaaaaaaaaaaa"}],"Labels":{"dev.orisema.managed":"true","dev.orisema.app":"demo","dev.orisema.service":"web","dev.orisema.secret.key":"podman:aaaaaaaaaaaaaaaaaaaaaaaaa","dev.orisema.secret-binding.key":"podman:token"},"Healthcheck":{"Test":["CMD-SHELL","nginx -t"],"Interval":30000000000,"Timeout":5000000000,"Retries":3}}}]' ;;
 *) echo unexpected >> "$CALLS"; exit 1 ;;
esac
`)
	return path, journal
}
func TestRotationReadOnly(t *testing.T) {
	path, journal := rotationLab(t)
	for i, args := range [][]string{{"plan", path}, {"update", "plan", path}, {"update", "prepare", path, "web", "--journal", journal}, {"plan", path}} {
		fail := i == 3
		t.Setenv("FAIL", "no")
		if fail {
			t.Setenv("FAIL", "yes")
		}
		var out bytes.Buffer
		code := run(args, strings.NewReader(""), &out, &out)
		s := out.String()
		if fail || args[1] == "prepare" {
			if code == 0 || strings.Contains(s, "SECRET_ROTATION_PLAN") {
				t.Fatal(s)
			}
		} else if code != 0 || !strings.Contains(s, "[SECRET_ROTATION_PLAN]") || !strings.Contains(s, "name=token target=key provider=podman") {
			t.Fatal(s)
		}
		for _, bad := range []string{"private-old", "private-new", "aaaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbbb"} {
			if strings.Contains(s, bad) {
				t.Fatal("private metadata in CLI output")
			}
		}

	}
	for _, file := range []string{journal, os.Getenv("CALLS")} {
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Fatal("unexpected side effect", file)
		}
	}
}

func TestRotationReviewLifecycle(t *testing.T) {
	path, journal := rotationLab(t)
	t.Setenv("FAIL", "no")
	t.Setenv("DESIRED_ID", "")
	invoke := func(ok bool, answer string, args ...string) string {
		t.Helper()
		var out bytes.Buffer
		code := run(args, strings.NewReader(answer+"\n"), &out, &out)
		if (code == 0) != ok {
			t.Fatalf("unexpected code %d: %s", code, out.String())
		}
		for _, bad := range []string{"private-new", "private-old", strings.Repeat("a", 25), strings.Repeat("b", 25)} {
			if strings.Contains(out.String(), bad) {
				t.Fatal("private metadata in CLI output")
			}
		}
		return out.String()
	}
	prepare := []string{"update", "prepare", path, "web", "--journal", journal, "--secret-rotation"}
	result := invoke(true, "", prepare...)
	id := strings.TrimPrefix(strings.Split(result, "\n")[0], "Update intent persisted: ")
	read := func() string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(journal, id+".json"))
		if err != nil {
			t.Fatal(err)
		}
		for _, bad := range []string{"private-old", "private-new"} {
			if strings.Contains(string(data), bad) {
				t.Fatal("locator in journal")
			}
		}
		return string(data)
	}
	pending := read()
	if !strings.Contains(pending, "orisema-update-intent-v4-secret-rotation") {
		t.Fatal("missing v4")
	}
	auth := []string{"update", "authorize", path, "web", "--journal", journal, "--operation", id}
	confirm := "AUTHORIZE SECRET ROTATION demo/web " + id
	invoke(false, "AUTHORIZE UPDATE demo/web", auth...)
	invoke(false, confirm+"-other", auth...)
	t.Setenv("DESIRED_ID", strings.Repeat("c", 25))
	invoke(false, confirm, auth...)
	if read() != pending {
		t.Fatal("rejected authorization changed journal")
	}
	t.Setenv("DESIRED_ID", "")
	invoke(true, confirm, auth...)
	authorized := read()
	if !strings.Contains(authorized, "PREPARING") {
		t.Fatal("expected authorization")
	}
	auth[1] = "apply"
	invoke(false, "APPLY SECRET ROTATION demo/web "+id+"-wrong", auth...)
	if read() != authorized {
		t.Fatal("apply changed review")
	}
	closeArgs := []string{"update", "close-rotation", "demo", "web", "--journal", journal, "--operation", id}
	invoke(false, "", closeArgs...)
	invoke(true, "CLOSE SECRET ROTATION demo/web "+id, closeArgs...)
	if !strings.Contains(read(), "REVIEW_CLOSED") {
		t.Fatal("missing review history")
	}
	invoke(true, "", prepare...)
	if _, err := os.Stat(os.Getenv("CALLS")); !os.IsNotExist(err) {
		t.Fatal("unexpected runtime command")
	}
}

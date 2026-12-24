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

func TestRotationReadOnly(t *testing.T) {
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
 "secret inspect private-new")
  [ "$FAIL" = yes ] && exit 1
  echo '[{"ID":"bbbbbbbbbbbbbbbbbbbbbbbbb","Spec":{"Name":"private-new"}}]' ;;
 "ps -a --format json") echo '[{"Names":["orisema-demo-web"]}]' ;;
 "inspect --type container orisema-demo-web")
 echo '[{"Id":"current","Config":{"Image":"nginx:1","Secrets":[{"Name":"private-old","ID":"aaaaaaaaaaaaaaaaaaaaaaaaa"}],"Labels":{"dev.orisema.managed":"true","dev.orisema.app":"demo","dev.orisema.service":"web","dev.orisema.secret.key":"podman:aaaaaaaaaaaaaaaaaaaaaaaaa","dev.orisema.secret-binding.key":"podman:token"},"Healthcheck":{"Test":["CMD-SHELL","nginx -t"],"Interval":30000000000,"Timeout":5000000000,"Retries":3}}}]' ;;
 *) echo unexpected >> "$CALLS"; exit 1 ;;
esac
`)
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

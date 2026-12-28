// Copyright 2026 Orisema contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

func TestExecutionEvidence(t *testing.T) {
	const run = `{"Package":"a","Action":"run","Test":"TestA"}`
	const pass = `{"Package":"a","Action":"pass","Test":"TestA"}`
	const done = `{"Package":"a","Action":"pass"}`
	const valid = run + pass + done
	other := strings.ReplaceAll(valid, `"a"`, `"b"`)
	n, count, err := check("a\nb\n", strings.NewReader(valid+other))
	if err != nil || n != 2 || count != 2 {
		t.Fatalf("valid evidence rejected: %d %d %v", n, count, err)
	}
	for name, stream := range map[string]string{
		"no matching tests":  `{"Package":"a","Action":"output","Output":"[no tests to run]"}` + done,
		"only skipped":       run + `{"Package":"a","Action":"skip","Test":"TestA"}` + done,
		"subtest alone":      strings.ReplaceAll(valid, "TestA", "TestA/sub"),
		"missing package":    "",
		"missing run":        pass + done,
		"truncated":          run + pass,
		"unfinished":         run + done,
		"failure":            run + `{"Package":"a","Action":"fail","Test":"TestA"}` + done,
		"invalid JSON":       valid + "{",
		"unexpected package": valid + `{"Package":"c","Action":"pass"}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := check("a b", strings.NewReader(other+stream)); err == nil {
				t.Fatal("invalid evidence accepted")
			}
		})
	}
	if _, _, err := check("", strings.NewReader("")); err == nil {
		t.Fatal("empty inventory accepted")
	}
}

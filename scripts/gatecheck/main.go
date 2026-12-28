// Copyright 2026 Orisema contributors
// SPDX-License-Identifier: Apache-2.0

// Command gatecheck checks go test -json evidence against go list output.
// Test output stays in the private log. Only aggregate counts go to stdout.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

type evidence struct {
	running  map[string]bool
	passed   int
	complete bool
}

func check(packages string, events io.Reader) (int, int, error) {
	expected := map[string]*evidence{}
	for _, name := range strings.Fields(packages) {
		expected[name] = &evidence{running: make(map[string]bool)}
	}
	if len(expected) == 0 {
		return 0, 0, errors.New("empty package inventory")
	}
	decoder := json.NewDecoder(events)
	total := 0
	for {
		var event struct{ Action, Package, Test string }
		err := decoder.Decode(&event)
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, 0, errors.New("invalid test stream")
		}
		p := expected[event.Package]
		if p == nil || p.complete || event.Action == "fail" {
			return 0, 0, errors.New("unexpected package event or failure")
		}
		if event.Test == "" {
			if event.Action == "pass" {
				p.complete = true
			}
			continue
		}
		// Subtests alone cannot prove that the enclosing test succeeded.
		if strings.Contains(event.Test, "/") {
			continue
		}
		switch event.Action {
		case "run":
			p.running[event.Test] = true
		case "skip":
			delete(p.running, event.Test)
		case "pass":
			if !p.running[event.Test] {
				return 0, 0, errors.New("test passed without a run")
			}
			delete(p.running, event.Test)
			p.passed++
			total++
		}
	}
	for name, p := range expected {
		if !p.complete || p.passed == 0 || len(p.running) > 0 {
			return 0, 0, fmt.Errorf("missing completed tests for %s", name)
		}
	}
	return len(expected), total, nil
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: gatecheck <package-list>")
		os.Exit(2)
	}
	list, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot read package inventory")
		os.Exit(1)
	}
	packages, tests, err := check(string(list), os.Stdin)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("packages=%d top_level_tests_passed=%d\n", packages, tests)
}

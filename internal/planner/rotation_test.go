// Copyright 2026 Orisema contributors
// SPDX-License-Identifier: Apache-2.0

package planner

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Orisema/Orisema-Infrastructure/internal/manifest"
	"github.com/Orisema/Orisema-Infrastructure/internal/runtime"
	"github.com/Orisema/Orisema-Infrastructure/internal/secrets"
)

func TestRotationEligibility(t *testing.T) {
	for _, tc := range []string{"single", "unchanged sibling", "legacy", "renamed", "target", "file", "missing", "removed", "multiple", "services", "image", "health", "restart", "ports", "network", "environment", "ownership", "empty ID", "invalid old", "invalid new", "ambiguous", "inconsistent inspect", "extra evidence", "same identity"} {
		t.Run(tc, func(t *testing.T) {
			old, newID := strings.Repeat("a", 25), strings.Repeat("b", 25)
			svc := manifest.Service{Name: "web", Image: "nginx:1", Healthcheck: &manifest.Healthcheck{Command: "true", Interval: "30s", Timeout: "5s", Retries: 3}, Secrets: []manifest.SecretBinding{{Name: "token", Target: "key"}}}
			mounts := []secrets.ResolvedMount{{Name: "token", Target: "key", Provider: secrets.ProviderPodman, Identity: newID, Locator: "private-new"}}
			var item runtime.Inspection
			if err := json.Unmarshal([]byte(`{"Config":{"Healthcheck":{"Test":["CMD-SHELL","true"],"Interval":30000000000,"Timeout":5000000000,"Retries":3}}}`), &item); err != nil {
				t.Fatal(err)
			}
			item.ID = "container"
			item.Config.Image = svc.Image
			labels := map[string]string{"dev.orisema.managed": "true", "dev.orisema.app": "demo", "dev.orisema.service": "web", "dev.orisema.secret.key": "podman:" + old, runtime.SecretBindingPrefix + "key": "podman:token"}
			item.Config.Labels = labels
			existing := []runtime.Container{{Names: []string{"orisema-demo-web"}}}
			switch tc {
			case "legacy":
				delete(labels, runtime.SecretBindingPrefix+"key")
			case "renamed":
				labels[runtime.SecretBindingPrefix+"key"] = "podman:previous"
			case "target":
				svc.Secrets[0].Target = "other"
				mounts[0].Target = "other"
			case "file":
				mounts[0].Provider = secrets.ProviderFile
			case "missing":
				delete(labels, "dev.orisema.secret.key")
			case "removed":
				labels["dev.orisema.secret.extra"] = "podman:" + old
			case "multiple", "unchanged sibling":
				svc.Secrets = append(svc.Secrets, manifest.SecretBinding{Name: "other", Target: "other"})
				sibling := strings.Repeat("c", 25)
				labels["dev.orisema.secret.other"] = "podman:" + sibling
				labels[runtime.SecretBindingPrefix+"other"] = "podman:other"
				if tc == "multiple" {
					sibling = newID
				}
				mounts = append(mounts, secrets.ResolvedMount{Name: "other", Target: "other", Identity: sibling, Provider: secrets.ProviderPodman})
			case "image":
				item.Config.Image = "nginx:2"
			case "health":
				svc.Healthcheck = nil
				item.Config.Healthcheck = nil
			case "restart":
				item.HostConfig.RestartPolicy.Name = "always"
			case "ports":
				svc.Ports = []manifest.Port{{Container: 80, Host: 8080}}
			case "network":
				labels["dev.orisema.network.extra"] = "unexpected"
			case "environment":
				svc.PublicEnvironment = []manifest.PublicEnvironmentEntry{{Name: "MODE", Value: "test"}}
			case "ownership":
				delete(labels, "dev.orisema.managed")
			case "empty ID":
				item.ID = ""
			case "invalid old":
				labels["dev.orisema.secret.key"] = "podman:private-old"
			case "invalid new":
				mounts[0].Identity = ""
			case "ambiguous":
				existing = append(existing, existing[0])
			case "inconsistent inspect":
				item.Config.Secrets = []runtime.SecretReference{{ID: newID}}
			case "extra evidence":
				labels[runtime.SecretBindingPrefix+"extra"] = "podman:extra"
			case "same identity":
				mounts[0].Identity = old
			}
			m := &manifest.Manifest{Name: "demo", Services: []manifest.Service{svc}}
			if tc == "services" {
				m.Services = append(m.Services, manifest.Service{Name: "other"})
			}
			step := BuildInspectedResolvedRuntime(context.Background(), m, existing, fakeInspector{item: item}, map[string][]secrets.ResolvedMount{"web": mounts}, nil)[0]
			want := tc == "single" || tc == "unchanged sibling"
			rotation := len(step.TypedDifferences) == 1 && step.TypedDifferences[0].Kind == DifferenceRotation
			if rotation != want || (want && step.Action != Drift) || (tc == "same identity" && step.Action != Noop) {
				t.Fatalf("unexpected classification: %+v", step)
			}
			data, err := json.Marshal(step)
			if err != nil || strings.Contains(string(data), "private-") {
				t.Fatal("unsafe evidence")
			}
		})
	}
}

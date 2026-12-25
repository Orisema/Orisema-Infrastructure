// Copyright 2026 Orisema contributors
// SPDX-License-Identifier: Apache-2.0

package planner

import (
	"crypto/sha256"
	"fmt"
	"strings"

	"github.com/Orisema/Orisema-Infrastructure/internal/manifest"
	"github.com/Orisema/Orisema-Infrastructure/internal/runtime"
	"github.com/Orisema/Orisema-Infrastructure/internal/secrets"
)

// Called only after ownership and every other managed field matched.
// Keep the underlying action DRIFT so all mutating callers still reject it.
func rotationDifference(app string, svc manifest.Service, item runtime.Inspection, mounts []secrets.ResolvedMount, existing []runtime.Container) (Difference, string, bool) {
	name := "orisema-" + app + "-" + svc.Name
	matches := 0
	for _, c := range existing {
		for _, n := range c.Names {
			if n == name {
				matches++
			}
		}
	}
	if matches != 1 || item.ID == "" || (item.Name != "" && strings.TrimPrefix(item.Name, "/") != name) || len(mounts) != len(svc.Secrets) {
		return Difference{}, "", false
	}
	labels := item.Config.Labels
	count := 0
	for k := range labels {
		if strings.HasPrefix(k, runtime.SecretBindingPrefix) {
			count++
		}
	}
	if count != len(mounts) {
		return Difference{}, "", false
	}
	observed := map[string]int{}
	for _, ref := range item.Config.Secrets {
		observed[ref.ID]++
	}
	if item.Config.Secrets != nil && len(item.Config.Secrets) != len(mounts) {
		return Difference{}, "", false
	}
	var diff Difference
	var reason string
	for i, m := range mounts {
		binding := svc.Secrets[i]
		if !manifest.ValidSecretBinding(m.Name, m.Target) || m.Provider != secrets.ProviderPodman || m.Name != binding.Name || m.Target != binding.Target || labels[runtime.SecretBindingPrefix+m.Target] != "podman:"+m.Name {
			return Difference{}, "", false
		}
		old, ok := strings.CutPrefix(labels["dev.orisema.secret."+m.Target], "podman:")
		if !ok || !secrets.ValidPodmanIdentity(old) || !secrets.ValidPodmanIdentity(m.Identity) {
			return Difference{}, "", false
		}
		if len(observed) > 0 {
			if observed[old] == 0 {
				return Difference{}, "", false
			}
			observed[old]--
		}
		if old == m.Identity {
			continue
		}
		if reason != "" {
			return Difference{}, "", false
		}
		// Bind the diagnostic digest to the observed change without retaining either ID.
		digest := sha256.Sum256([]byte(strings.Join([]string{"rotation-v1", app, svc.Name, item.ID, "managed=true", m.Name, m.Target, "podman", old, m.Identity}, "\x00")))
		diff = Difference{Kind: DifferenceRotation, Detail: fmt.Sprintf("%x", digest)}
		reason = fmt.Sprintf("name=%s target=%s provider=podman (read-only, execution blocked)", m.Name, m.Target)
	}
	return diff, reason, reason != ""
}

// Copyright 2026 Orisema contributors
// SPDX-License-Identifier: Apache-2.0

package planner

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Orisema/Orisema-Infrastructure/internal/manifest"
	"github.com/Orisema/Orisema-Infrastructure/internal/runtime"
	"github.com/Orisema/Orisema-Infrastructure/internal/secrets"
)

// RotationEvidence carries allowlisted metadata between inspection and the
// journal. It is excluded from serialized plan output.
type RotationEvidence struct {
	ImageID       string `json:"imageId,omitempty"`
	Name          string `json:"name"`
	Target        string `json:"target"`
	PreviousID    string `json:"previousId"`
	DesiredID     string `json:"desiredId"`
	ServiceDigest string `json:"serviceDigest"`
}

func (r RotationEvidence) Difference(app, service, id string) Difference {
	digest := sha256.Sum256([]byte(strings.Join([]string{"rotation-v1", app, service, id, "managed=true", r.Name, r.Target, "podman", r.PreviousID, r.DesiredID}, "\x00")))
	return Difference{Kind: DifferenceRotation, Detail: fmt.Sprintf("%x", digest)}
}

// Called only after ownership and every other managed field matched.
// Keep the underlying action DRIFT so all mutating callers still reject it.
func rotationDifference(app string, svc manifest.Service, item runtime.Inspection, mounts []secrets.ResolvedMount, existing []runtime.Container) (RotationEvidence, string, bool) {
	name := "orisema-" + app + "-" + svc.Name
	matches := 0
	for _, c := range existing {
		for _, n := range c.Names {
			if n == name {
				matches++
			}
		}
	}
	imageID := runtime.ImageID(item.ImageID)
	if imageID == "" || matches != 1 || item.ID == "" || (item.Name != "" && strings.TrimPrefix(item.Name, "/") != name) || len(svc.Secrets) != 1 || len(mounts) != 1 {
		return RotationEvidence{}, "", false
	}
	labels := item.Config.Labels
	count := 0
	for k := range labels {
		if strings.HasPrefix(k, runtime.SecretBindingPrefix) {
			count++
		}
	}
	// Count all bindings, including unchanged ones. Only a single existing
	// Podman mount can be replaced under the Beta 2 authorization.
	m, binding := mounts[0], svc.Secrets[0]
	if count != 1 || !manifest.ValidSecretBinding(m.Name, m.Target) || m.Provider != secrets.ProviderPodman || m.Name != binding.Name || m.Target != binding.Target || labels[runtime.SecretBindingPrefix+m.Target] != "podman:"+m.Name {
		return RotationEvidence{}, "", false
	}
	old, ok := strings.CutPrefix(labels["dev.orisema.secret."+m.Target], "podman:")
	if !ok || !secrets.ValidPodmanIdentity(old) || !secrets.ValidPodmanIdentity(m.Identity) || old == m.Identity {
		return RotationEvidence{}, "", false
	}
	if refs := item.Config.Secrets; refs != nil && (len(refs) != 1 || refs[0].ID != old) {
		return RotationEvidence{}, "", false
	}
	digest := ServiceDigest(svc)
	if digest == "" {
		return RotationEvidence{}, "", false
	}
	diff := RotationEvidence{ImageID: imageID, Name: m.Name, Target: m.Target, PreviousID: old, DesiredID: m.Identity, ServiceDigest: digest}
	reason := fmt.Sprintf("name=%s target=%s provider=podman (read-only, separate authorization and apply required)", m.Name, m.Target)
	return diff, reason, true
}

// ServiceDigest binds the declared service to the rotation authorization.
func ServiceDigest(svc manifest.Service) string {
	data, err := json.Marshal(svc)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

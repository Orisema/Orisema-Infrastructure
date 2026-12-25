// Copyright 2026 Orisema contributors
// SPDX-License-Identifier: Apache-2.0

package operation

import (
	"strings"
	"testing"
	"time"

	"github.com/Orisema/Orisema-Infrastructure/internal/planner"
)

func rotationFixture(t *testing.T) (*Store, Operation) {
	t.Helper()
	store, _, _ := fixture(t)
	req := intentRequest("rotation-1", time.Now().UTC().Add(-time.Minute))
	req.TargetImage = req.CurrentImage
	r := &planner.RotationEvidence{Name: "token", Target: "key", PreviousID: strings.Repeat("a", 25), DesiredID: strings.Repeat("b", 25), ServiceDigest: strings.Repeat("c", 64)}
	req.Bindings = &UpdateBindingEvidence{Secrets: []UpdateSecretEvidence{{Name: r.Name, Target: r.Target, Provider: "podman", Identity: r.DesiredID}}}
	op, err := store.CreateRotationIntent(req, r)
	if err != nil {
		t.Fatal(err)
	}
	return store, op
}

func TestRotationJournalRejectsInconsistentEvidence(t *testing.T) {
	store, op := rotationFixture(t)
	for name, change := range map[string]func(*Operation){
		"previous":  func(o *Operation) { o.Intent.Rotation.PreviousID = strings.Repeat("d", 25) },
		"desired":   func(o *Operation) { o.Intent.Rotation.DesiredID = strings.Repeat("d", 25) },
		"provider":  func(o *Operation) { o.Intent.Bindings.Secrets[0].Provider = "file" },
		"config":    func(o *Operation) { o.Intent.Rotation.ServiceDigest = strings.Repeat("d", 64) },
		"container": func(o *Operation) { o.Resources[0].ID = "other"; o.RecoveryData = "other" },
		"target":    func(o *Operation) { o.Intent.Rotation.Target = "other" },
		"plan":      func(o *Operation) { o.Intent.PlanFingerprint = strings.Repeat("d", 64) },
		"downgrade": func(o *Operation) { o.Intent.Contract = updateIntentV2 },
		"missing":   func(o *Operation) { o.Intent.Rotation = nil },
	} {
		t.Run(name, func(t *testing.T) {
			fresh, err := store.Load(op.ID)
			if err != nil {
				t.Fatal(err)
			}
			change(&fresh)
			if ValidateSnapshot(fresh) == nil {
				t.Fatal("accepted inconsistent snapshot")
			}
		})
	}
	fp := op.Intent.PlanFingerprint
	if _, err := store.AuthorizeUpdateIntent(op.ID, fp, op.Resources, time.Time{}); err == nil {
		t.Fatal("image authorization accepted")
	}
	if _, err := store.AuthorizePublicConfigurationIntent(op.ID, fp, op.Resources, time.Time{}); err == nil {
		t.Fatal("public configuration authorization accepted")
	}
	if _, err := store.AuthorizeRotationIntent(op.ID, fp, op.Resources, op.CreatedAt.Add(UpdateAuthorizationTTL+time.Second)); err == nil {
		t.Fatal("expired authorization")
	}
	if _, err := store.AuthorizeRotationIntent(op.ID, fp, nil, time.Time{}); err == nil {
		t.Fatal("missing ownership")
	}
	if err := store.CloseRotationReview(op.ID, op.Application, "web"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AuthorizeRotationIntent(op.ID, fp, op.Resources, time.Time{}); err == nil {
		t.Fatal("closed review authorized")
	}
}

func TestRotationConcurrentAuthorizationAndExecutionGate(t *testing.T) {
	store, op := rotationFixture(t)
	fp := op.Intent.PlanFingerprint
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() {
			_, err := store.AuthorizeRotationIntent(op.ID, fp, op.Resources, time.Time{})
			results <- err
		}()
	}
	if (<-results == nil) == (<-results == nil) {
		t.Fatal("expected exactly one authorization")
	}
	if _, err := store.BeginUpdateExecution(op.ID, fp, "orisema-rollback-1", op.Resources, time.Time{}); err == nil {
		t.Fatal("rotation execution admitted")
	}
	if _, err := store.Transition(op.ID, Applying, "apply", "", time.Time{}); err == nil {
		t.Fatal("generic transition admitted")
	}
	current, err := store.Load(op.ID)
	if err != nil || current.State != Preparing || current.Execution != nil {
		t.Fatal("unexpected execution evidence")
	}
}

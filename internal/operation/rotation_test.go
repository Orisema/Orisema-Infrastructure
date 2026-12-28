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
	return rotationFixtureAt(t, time.Now().UTC().Add(-time.Minute))
}
func rotationFixtureAt(t *testing.T, at time.Time) (*Store, Operation) {
	t.Helper()
	store, _, _ := fixture(t)
	req := intentRequest("rotation-1", at)
	req.TargetImage = req.CurrentImage
	req.ResourceID = strings.Repeat("1", 64)
	r := &planner.RotationEvidence{ImageID: strings.Repeat("3", 64), Name: "token", Target: "key", PreviousID: strings.Repeat("a", 25), DesiredID: strings.Repeat("b", 25), ServiceDigest: strings.Repeat("c", 64)}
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
		"image":     func(o *Operation) { o.Intent.Rotation.ImageID = strings.Repeat("4", 64) },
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

func TestRotationApplySingleAdmissionAndHistory(t *testing.T) {
	appliedRotation(t)
}

func appliedRotation(t *testing.T) (*Store, Operation) {
	t.Helper()
	store, op := rotationFixture(t)
	fp := op.Intent.PlanFingerprint
	if _, err := store.AuthorizeRotationIntent(op.ID, fp, op.Resources, time.Time{}); err != nil {
		t.Fatal(err)
	}
	inspect := func(Operation) (string, []Resource, error) { return fp, op.Resources, nil }
	if _, err := store.BeginRotationExecution(op.ID, func(Operation) (string, []Resource, error) { return fp, nil, nil }); err == nil {
		t.Fatal("missing observation admitted")
	}
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { _, err := store.BeginRotationExecution(op.ID, inspect); results <- err }()
	}
	if (<-results == nil) == (<-results == nil) {
		t.Fatal("expected one apply winner")
	}
	if err := store.CloseRotationReview(op.ID, op.Application, "web"); err == nil {
		t.Fatal("closed an executing rotation")
	}
	check := func(pending string) Operation {
		t.Helper()
		reopened, err := OpenExistingStore(store.root)
		if err != nil {
			t.Fatal(err)
		}
		current, err := reopened.Load(op.ID)
		if err != nil || current.State != Applying || current.Execution == nil || current.Execution.PendingStep != pending {
			t.Fatalf("expected pending %q: %v", pending, err)
		}
		if _, err := store.BeginRotationExecution(op.ID, inspect); err == nil {
			t.Fatal("apply replay accepted")
		}
		return current
	}
	current := check("stop-previous")
	current.Execution.PreviousID = strings.Repeat("9", 64)
	if ValidateSnapshot(current) == nil {
		t.Fatal("changed previous ID accepted")
	}
	if _, err := store.RecordUpdateExecutionStep(op.ID, "previous-stopped", "", time.Time{}); err != nil {
		t.Fatal(err)
	}
	check("")
	if _, err := store.PrepareUpdateExecutionStep(op.ID, "rename-previous", time.Time{}); err != nil {
		t.Fatal(err)
	}
	check("rename-previous")
	if _, err := store.RecordUpdateExecutionStep(op.ID, "previous-renamed", "", time.Time{}); err != nil {
		t.Fatal(err)
	}
	check("")
	if _, err := store.PrepareUpdateExecutionStep(op.ID, "create-candidate", time.Time{}); err != nil {
		t.Fatal(err)
	}
	check("create-candidate")
	for _, bad := range []string{"bad-id", op.Resources[0].ID} {
		if _, err := store.RecordUpdateExecutionStep(op.ID, "candidate-created", bad, time.Time{}); err == nil {
			t.Fatal("invalid candidate admitted")
		}
	}
	if _, err := store.RecordUpdateExecutionStep(op.ID, "candidate-created", strings.Repeat("2", 64), time.Time{}); err != nil {
		t.Fatal(err)
	}
	current = check("")
	current.Events[3].Step = "candidate-created"
	if ValidateSnapshot(current) == nil {
		t.Fatal("out of order event accepted")
	}
	return store, check("")
}

func TestRotationApplyExpiration(t *testing.T) {
	at := time.Now().UTC().Add(-2 * UpdateAuthorizationTTL)
	store, op := rotationFixtureAt(t, at)
	if _, err := store.AuthorizeRotationIntent(op.ID, op.Intent.PlanFingerprint, op.Resources, at.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.BeginRotationExecution(op.ID, func(Operation) (string, []Resource, error) {
		return op.Intent.PlanFingerprint, op.Resources, nil
	}); err == nil {
		t.Fatal("stale authorization admitted")
	}
	current, err := store.Load(op.ID)
	if err != nil || current.State != Preparing || current.Execution != nil {
		t.Fatal("expiration consumed review")
	}
}

func TestLegacyRotationWithoutImageCanOnlyClose(t *testing.T) {
	_, old := rotationFixture(t)
	store, _, _ := fixture(t)
	i := old.Intent
	req := UpdateIntentRequest{Application: old.Application, Service: i.Service, ResourceName: old.Resources[0].Name, ResourceID: old.Resources[0].ID, CurrentImage: i.CurrentImage, TargetImage: i.TargetImage, Bindings: i.Bindings, At: old.CreatedAt}
	i.Rotation.ImageID = ""
	if _, err := RotationIntent(req, i.Rotation); err == nil {
		t.Fatal("created a new unbound intent")
	}
	legacy, err := rotationEvidenceIntent(req, i.Rotation)
	if err != nil {
		t.Fatal(err)
	}
	old.Intent = legacy
	if err = store.Create(old); err != nil {
		t.Fatal(err)
	}
	if _, err = store.AuthorizeRotationIntent(old.ID, legacy.PlanFingerprint, old.Resources, time.Time{}); err == nil {
		t.Fatal("authorized legacy intent")
	}
	if err = store.CloseRotationReview(old.ID, old.Application, i.Service); err != nil {
		t.Fatal(err)
	}
}

func TestRotationVerificationAndRollback(t *testing.T) {
	for _, status := range []string{"healthy", "unhealthy"} {
		t.Run(status, func(t *testing.T) {
			store, op := appliedRotation(t)
			id := op.ID
			observed := rollbackResources(op, false)
			policy := HealthPolicy{Timeout: time.Minute, MaxConsecutiveUnhealthy: 1}
			if _, err := store.StartHealthVerification(id, policy, time.Time{}); err == nil {
				t.Fatal("unbound health accepted")
			}
			check := func(next Operation, err error) Operation {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
				persisted, err := store.Load(id)
				if err != nil || persisted.State != next.State {
					t.Fatalf("reload: %v", err)
				}
				return persisted
			}
			op = check(store.StartUpdateHealthVerification(id, policy, observed, time.Time{}))
			observe := func(status string) Operation {
				now := time.Now().UTC()
				return check(store.RecordHealthObservation(id, HealthObservation{At: now, RuntimeAvailable: true, Running: true, HealthcheckPresent: true, Status: status}, now))
			}
			op = observe("starting")
			if op.State != Verifying || op.Health.Evaluation.Terminal || op.Decision != nil {
				t.Fatal("expected WAIT")
			}
			if _, err := store.CommitVerificationDecision(id, observed, time.Time{}); err == nil {
				t.Fatal("committed WAIT")
			}
			op = observe(status)
			if !op.Health.Evaluation.Terminal {
				t.Fatal("missing terminal observation")
			}
			changed := rollbackResources(op, false)
			changed[1].ID = strings.Repeat("8", 64)
			if _, err := store.CommitVerificationDecision(id, changed, time.Time{}); err == nil {
				t.Fatal("accepted changed backup")
			}
			op = raceRotationTransition(t, store, id, func(s *Store) (Operation, error) {
				return s.CommitVerificationDecision(id, observed, time.Time{})
			})
			if _, err := store.CommitVerificationDecision(id, observed, time.Time{}); err == nil {
				t.Fatal("duplicate decision")
			}
			if status == "healthy" {
				if op.State != Completed || op.Decision.Action != VerificationComplete {
					t.Fatal("expected completion")
				}
				return
			}
			if op.State != RecoveryRequired || op.Rollback != nil {
				t.Fatal("expected manual recovery")
			}
			if _, err := store.BeginUpdateRollback(id, "other", observed, time.Time{}); err == nil {
				t.Fatal("accepted arbitrary slot")
			}
			op = raceRotationTransition(t, store, id, func(s *Store) (Operation, error) {
				return s.BeginUpdateRollback(id, RotationFailedName(id), observed, time.Time{})
			})
			if _, err := store.BeginUpdateRollback(id, RotationFailedName(id), observed, time.Time{}); err == nil {
				t.Fatal("rollback replay")
			}
			for i, step := range []string{"candidate-stopped", "candidate-renamed", "previous-renamed", "previous-started"} {
				if i > 0 {
					check(store.PrepareUpdateRollbackStep(id, []string{"", "rename-candidate", "rename-previous", "start-previous"}[i], time.Time{}))
				}
				op = check(store.RecordUpdateRollbackStep(id, step, time.Time{}))
			}
			restored := rollbackResources(op, true)
			op = check(store.RecordUpdateRollbackHealth(id, restored, "starting", time.Time{}))
			if op.State != RollingBack {
				t.Fatal("premature rollback completion")
			}
			op = raceRotationTransition(t, store, id, func(s *Store) (Operation, error) {
				return s.RecordUpdateRollbackHealth(id, restored, "healthy", time.Time{})
			})
			if op.State != RolledBack {
				t.Fatal("rollback incomplete")
			}
			op.Events[len(op.Events)-2].Step = "previous-started"
			if ValidateSnapshot(op) == nil {
				t.Fatal("accepted forged rollback event")
			}
		})
	}
}

// Independently opened stores must serialize on the journal, even when
// both operators have already collected the same evidence.
func raceRotationTransition(t *testing.T, store *Store, id string, transition func(*Store) (Operation, error)) Operation {
	t.Helper()
	before, err := store.Load(id)
	if err != nil {
		t.Fatal(err)
	}
	other, err := OpenExistingWritableStore(store.root)
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, s := range []*Store{store, other} {
		go func(s *Store) {
			<-start
			_, err := transition(s)
			results <- err
		}(s)
	}
	close(start)
	first, second := <-results, <-results
	if (first == nil) == (second == nil) {
		t.Fatalf("expected exactly one transition: %v, %v", first, second)
	}
	after, err := other.Load(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Events) != len(before.Events)+1 {
		t.Fatal("expected exactly one durable event")
	}
	return after
}

// Simulate a valid record from the earlier v4 writer, without going through
// the current admission checks. The additional binding never changed.
func TestRotationLegacyAdditionalBinding(t *testing.T) {
	for _, state := range []State{Pending, Preparing, Applying} {
		t.Run(string(state), func(t *testing.T) {
			var s *Store
			var op Operation
			var err error
			if state == Applying {
				s, op = appliedRotation(t)
			} else {
				s, op = rotationFixture(t)
				if state == Preparing {
					op, err = s.AuthorizeRotationIntent(op.ID, op.Intent.PlanFingerprint, op.Resources, time.Time{})
					if err != nil {
						t.Fatal(err)
					}
				}
			}
			i := op.Intent
			bindings := *i.Bindings
			bindings.Secrets = append(bindings.Secrets, UpdateSecretEvidence{Name: "other", Target: "other", Provider: "podman", Identity: strings.Repeat("e", 25)})
			req := UpdateIntentRequest{ID: op.ID, Application: op.Application, Service: i.Service, ResourceName: op.Resources[0].Name, ResourceID: op.Resources[0].ID, CurrentImage: i.CurrentImage, TargetImage: i.TargetImage, Bindings: &bindings, At: op.CreatedAt}
			legacy, err := rotationEvidenceIntent(req, i.Rotation)
			if err != nil {
				t.Fatal(err)
			}
			op.Intent = legacy
			if op.Authorization != nil {
				op.Authorization.PlanFingerprint = legacy.PlanFingerprint
			}
			if state == Pending {
				fresh, _, _ := fixture(t)
				if _, err = fresh.CreateRotationIntent(req, i.Rotation); err == nil {
					t.Fatal("created multi-binding rotation")
				}
				if err = fresh.Create(op); err == nil {
					t.Fatal("generic create admitted multi-binding rotation")
				}
			}
			path, err := s.path(op.ID)
			if err != nil {
				t.Fatal(err)
			}
			if err = s.atomicWrite(path, op); err != nil {
				t.Fatal(err)
			}
			op, err = s.Load(op.ID)
			if err != nil {
				t.Fatal(err)
			}
			if state == Applying {
				if !op.MatchesRotationPlan(req) {
					t.Fatal("legacy candidate cannot be verified")
				}
				bindings.Secrets[1].Identity = strings.Repeat("f", 25)
				if op.MatchesRotationPlan(req) {
					t.Fatal("changed sibling accepted during recovery")
				}
				return
			}
			if op.MatchesRotationPlan(req) {
				t.Fatal("unexecuted legacy review matched")
			}
			if state == Pending {
				if _, err = s.AuthorizeRotationIntent(op.ID, legacy.PlanFingerprint, op.Resources, time.Time{}); err == nil {
					t.Fatal("authorized multi-binding rotation")
				}
			} else {
				if _, err = s.BeginRotationExecution(op.ID, func(Operation) (string, []Resource, error) {
					t.Fatal("legacy review reached runtime inspection")
					return "", nil, nil
				}); err == nil {
					t.Fatal("admitted multi-binding rotation")
				}
			}
			current, err := s.Load(op.ID)
			if err != nil || current.State != state || len(current.Events) != len(op.Events) {
				t.Fatal("blocked operation changed")
			}
			if err = s.CloseRotationReview(op.ID, op.Application, i.Service); err != nil {
				t.Fatal(err)
			}
			if closed, err := s.Load(op.ID); err != nil || closed.State != ReviewClosed {
				t.Fatal("legacy history unreadable")
			}
		})
	}
}

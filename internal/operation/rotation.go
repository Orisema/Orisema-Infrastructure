// Copyright 2026 Orisema contributors
// SPDX-License-Identifier: Apache-2.0

package operation

import (
	"encoding/json"
	"errors"
	"reflect"

	"time"

	"github.com/Orisema/Orisema-Infrastructure/internal/manifest"
	"github.com/Orisema/Orisema-Infrastructure/internal/planner"
	"github.com/Orisema/Orisema-Infrastructure/internal/secrets"
)

const rotationContract = "orisema-update-intent-v4-secret-rotation"

var invalidRotation = errors.New("invalid secret rotation evidence")

var rotationFields = []string{"ownership", "container-id", "ports", "healthcheck", "restart-policy", "configured-image", "public-environment", "networks", "secret-bindings"}

func (op Operation) SecretRotationIntent() bool {
	return op.Intent != nil && op.Intent.Contract == rotationContract
}

func singleRotationBinding(b *UpdateBindingEvidence) bool {
	return b != nil && len(b.Secrets) == 1
}

// RotationIntent derives evidence for a new single-binding rotation.
func RotationIntent(req UpdateIntentRequest, r *planner.RotationEvidence) (*UpdateIntent, error) {
	if !singleRotationBinding(req.Bindings) || r == nil || !containerID.MatchString(r.ImageID) {
		return nil, invalidRotation
	}
	return rotationEvidenceIntent(req, r)
}

// MatchesRotationPlan compares fresh metadata with a validated journal entry.
// Preserve verification and manual recovery for candidates created before
// the single-binding restriction. This check never admits a new execution.
func (op Operation) MatchesRotationPlan(req UpdateIntentRequest) bool {
	if !op.SecretRotationIntent() || op.Intent.Rotation == nil || op.Intent.Rotation.ImageID == "" {
		return false
	}
	if !singleRotationBinding(op.Intent.Bindings) && (op.Execution == nil || op.Execution.CandidateID == "" || op.Execution.PendingStep != "") {
		return false
	}
	fresh, err := rotationEvidenceIntent(req, op.Intent.Rotation)
	return err == nil && fresh.PlanFingerprint == op.Intent.PlanFingerprint
}

// Retain the original v4 fingerprint algorithm for reading historical records.
func rotationEvidenceIntent(req UpdateIntentRequest, r *planner.RotationEvidence) (*UpdateIntent, error) {
	if r == nil || req.Bindings == nil || !manifest.ValidIdentifier(req.Application) || !manifest.ValidIdentifier(req.Service) ||
		req.ResourceName != "orisema-"+req.Application+"-"+req.Service || req.ResourceID == "" || req.CurrentImage == "" || req.CurrentImage != req.TargetImage ||
		!isSHA256(r.ServiceDigest) || !secrets.ValidPodmanIdentity(r.PreviousID) || r.PreviousID == r.DesiredID {
		return nil, invalidRotation
	}
	b, bindHash, err := canonicalBindingEvidence(*req.Bindings)
	if err != nil {
		return nil, invalidRotation
	}
	for _, name := range b.PublicEnvironmentNames {
		if !manifest.ValidEnvironmentName(name) {
			return nil, invalidRotation
		}
	}
	for _, n := range b.Networks {
		if n.Provider != "podman" || n.Driver != "bridge" || !isSHA256(n.Identity) || !manifest.ValidIdentifier(n.Name) {
			return nil, invalidRotation
		}
	}
	found := false
	targets := map[string]bool{}
	for i, s := range b.Secrets {
		if s.Provider != "podman" || !manifest.ValidSecretBinding(s.Name, s.Target) || !secrets.ValidPodmanIdentity(s.Identity) || targets[s.Target] || i > 0 && b.Secrets[i-1].Name == s.Name {
			return nil, invalidRotation
		}
		targets[s.Target] = true
		if s.Name == r.Name && s.Target == r.Target && s.Identity == r.DesiredID {
			found = true
		}
	}
	if !found {
		return nil, invalidRotation
	}
	diff := planner.DifferenceFingerprint([]planner.Difference{r.Difference(req.Application, req.Service, req.ResourceID)})
	if r.ImageID != "" && !containerID.MatchString(r.ImageID) {
		return nil, invalidRotation
	}
	config := sha256String([]byte(r.ServiceDigest + bindHash + r.ImageID))
	data, _ := json.Marshal([]string{rotationContract, req.Application, req.Service, req.ResourceName, req.ResourceID, req.CurrentImage, config, diff})
	return &UpdateIntent{Contract: rotationContract, Service: req.Service, CurrentImage: req.CurrentImage, TargetImage: req.TargetImage,
		ComparedFields: append([]string(nil), rotationFields...), Bindings: &b, Rotation: r,
		ConfigurationFingerprint: config, DifferenceFingerprint: diff, PlanFingerprint: sha256String(data), PlannedAt: req.At.UTC()}, nil
}

func (s *Store) CreateRotationIntent(req UpdateIntentRequest, r *planner.RotationEvidence) (Operation, error) {
	if req.At.IsZero() {
		req.At = time.Now().UTC()
	}
	intent, err := RotationIntent(req, r)
	if err != nil {
		return Operation{}, err
	}
	op := Operation{ID: req.ID, Type: "UPDATE", Application: req.Application, Services: []string{req.Service}, CreatedAt: intent.PlannedAt, Intent: intent,
		Previous: req.CurrentImage, RecoveryData: req.ResourceID,
		Resources: []Resource{{Kind: "container", Name: req.ResourceName, ID: req.ResourceID, Ownership: OwnershipManaged, Application: req.Application, Service: req.Service}}}
	if err = s.Create(op); err != nil {
		return Operation{}, err
	}
	return s.Load(req.ID)
}

func (s *Store) AuthorizeRotationIntent(id, fingerprint string, observed []Resource, at time.Time) (Operation, error) {
	return s.authorizeUpdateIntent(id, fingerprint, observed, at, rotationContract)
}

func validateRotation(op Operation) error {
	i := op.Intent
	if op.Type != "UPDATE" || len(op.Services) != 1 || op.Services[0] != i.Service || len(op.Resources) != 1 ||
		op.Deploy != nil ||
		op.FileOperation != nil || op.Control != nil {
		return invalidRotation
	}
	if op.Execution == nil && (op.Health != nil || op.Decision != nil || op.Rollback != nil || op.Failure != "") {
		return invalidRotation
	}
	res := op.Resources[0]
	if res.Kind != "container" || res.Application != op.Application || res.Service != i.Service || res.Ownership != OwnershipManaged || op.Previous != i.CurrentImage || op.RecoveryData != res.ID {
		return invalidRotation
	}
	want, err := rotationEvidenceIntent(UpdateIntentRequest{Application: op.Application, Service: i.Service, ResourceName: res.Name, ResourceID: res.ID,
		CurrentImage: i.CurrentImage, TargetImage: i.TargetImage, Bindings: i.Bindings, At: op.CreatedAt}, i.Rotation)
	if err != nil || !reflect.DeepEqual(i, want) {
		return invalidRotation
	}
	state := Pending
	count := 1
	if op.Authorization != nil {
		if !reflect.DeepEqual(op.Authorization.ObservedResources, op.Resources) || op.Authorization.At.After(op.UpdatedAt) {
			return invalidRotation
		}
		state = Preparing
		count++
	}
	if op.Execution != nil {
		if i.Rotation.ImageID == "" || len(op.Events) < 3 || op.Events[0].To != Pending || op.Events[0].At != op.CreatedAt || op.Events[len(op.Events)-1].At != op.UpdatedAt {
			return invalidRotation
		}
		return validateRotationExecution(op)
	}
	if op.State == ReviewClosed {
		count++
		last := op.Events[len(op.Events)-1]
		if last.From != state || last.Step != "close-rotation-review" || last.At != op.UpdatedAt {
			return invalidRotation
		}
		state = ReviewClosed
	}
	if op.Events[len(op.Events)-1].At != op.UpdatedAt || op.State != state || len(op.Events) != count || op.Events[0].To != Pending || op.Events[0].At != op.CreatedAt {
		return invalidRotation
	}
	return nil
}

// CloseRotationReview releases the application without simulating an apply.
// The generic state machine cannot close unrelated operations.
func (s *Store) CloseRotationReview(id, app, service string) error {
	if !safeID.MatchString(id) {
		return invalidRotation
	}
	return s.withLock("."+id+".lock", func() error {
		op, err := s.Load(id)
		if err != nil {
			return err
		}
		if !op.SecretRotationIntent() || op.Application != app || op.Intent.Service != service || (op.State != Pending && op.State != Preparing) {
			return invalidRotation
		}
		now := time.Now().UTC()
		if now.Before(op.UpdatedAt) {
			return invalidRotation
		}
		op.Events = append(op.Events, Event{At: now, From: op.State, To: ReviewClosed, Step: "close-rotation-review", Detail: "rotation review closed without runtime changes"})
		op.State, op.UpdatedAt = ReviewClosed, now
		if err = validate(op); err != nil {
			return err
		}
		path, _ := s.path(id)
		return s.atomicWrite(path, op)
	})
}

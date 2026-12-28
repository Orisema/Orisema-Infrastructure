// Copyright 2026 Orisema contributors
// SPDX-License-Identifier: Apache-2.0

package operation

import (
	"errors"
	"regexp"
	"strings"
	"time"
)

var containerID = regexp.MustCompile("^[0-9a-f]{64}$")

func RotationBackupName(id string) string {
	return "orisema-rollback-" + strings.TrimPrefix(id, "update-")
}

// BeginRotationExecution admits only the exact pending v4 authorization.
// The read-only callback runs under the operation lock, before the first
// write. No runtime effects are permitted inside the callback.
func (s *Store) BeginRotationExecution(id string, inspect func(Operation) (string, []Resource, error)) (Operation, error) {
	if !safeID.MatchString(id) || inspect == nil {
		return Operation{}, invalidRotation
	}
	var result Operation
	err := s.withLock("."+id+".lock", func() error {
		op, err := s.Load(id)
		if err != nil {
			return err
		}
		if !op.SecretRotationIntent() || !singleRotationBinding(op.Intent.Bindings) || op.Intent.Rotation.ImageID == "" || op.State != Preparing || op.Authorization == nil || !containerID.MatchString(op.Resources[0].ID) {
			return invalidRotation
		}
		if err = s.CheckContinuation(op.Application, id); err != nil {
			return err
		}
		fingerprint, observed, err := inspect(op)
		if err != nil || fingerprint != op.Intent.PlanFingerprint || !RevalidateResources(op.Resources, observed).Safe {
			return errors.New("rotation plan or resource changed")
		}
		now := time.Now().UTC()
		if now.Before(op.UpdatedAt) || now.After(op.Authorization.At.Add(UpdateAuthorizationTTL)) {
			return errors.New("rotation authorization is stale")
		}
		op.Execution = &UpdateExecution{StartedAt: now, BackupName: RotationBackupName(id), PreviousID: op.Resources[0].ID, PendingStep: "stop-previous"}
		op.Events = append(op.Events, Event{At: now, From: Preparing, To: Applying, Step: "rotation-execution-started", Detail: "rotation evidence revalidated before mutation"})
		op.State, op.UpdatedAt = Applying, now
		if err = validate(op); err != nil {
			return err
		}
		path, _ := s.path(id)
		if err = s.atomicWrite(path, op); err != nil {
			return err
		}
		result = op
		return nil
	})
	return result, err
}

// Every prefix represents an interruption boundary. A partial rotation is
// visible to diagnosis, but cannot be resumed by another apply.
func validateRotationExecution(op Operation) error {
	e := op.Execution
	if op.Authorization == nil || e == nil ||
		e.BackupName != RotationBackupName(op.ID) || e.PreviousID != op.Resources[0].ID ||
		!containerID.MatchString(e.PreviousID) || e.StartedAt.After(op.Authorization.At.Add(UpdateAuthorizationTTL)) {
		return invalidRotation
	}
	steps := []string{"rotation-execution-started", "previous-stopped", "rename-previous-prepared", "previous-renamed", "create-candidate-prepared", "candidate-created"}
	pending := []string{"stop-previous", "", "rename-previous", "", "create-candidate", ""}
	events := op.Events[2:]
	if op.State != Applying {
		if len(events) <= len(steps) || e.CandidateID == "" {
			return invalidRotation
		}
		if err := validateRotationOutcome(op, events[len(steps):]); err != nil {
			return err
		}
		events = events[:len(steps)]
	} else if op.Health != nil || op.Decision != nil || op.Rollback != nil || op.Failure != "" {
		return invalidRotation
	}
	n := len(events)
	if n < 1 || n > len(steps) || events[0].At != e.StartedAt || e.PendingStep != pending[n-1] ||
		e.PreviousStopped != (n >= 2) || e.PreviousRenamed != (n >= 4) {
		return invalidRotation
	}
	if n == len(steps) {
		if !containerID.MatchString(e.CandidateID) || events[n-1].Detail != e.CandidateID {
			return invalidRotation
		}
	} else if e.CandidateID != "" {
		return invalidRotation
	}
	from, at := Preparing, op.Authorization.At
	for j, event := range events {
		if event.Step != steps[j] || event.From != from || event.To != Applying || event.At.Before(at) {
			return invalidRotation
		}
		from, at = Applying, event.At
	}
	return nil
}

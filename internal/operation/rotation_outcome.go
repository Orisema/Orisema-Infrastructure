// Copyright 2026 Orisema contributors
// SPDX-License-Identifier: Apache-2.0

package operation

import "strings"

// RotationFailedName is the sole diagnostic slot for the failed candidate.
func RotationFailedName(id string) string {
	return "orisema-failed-" + strings.TrimPrefix(id, "update-")
}

// The execution prefix, health evaluation, decision and rollback records
// have their own validators. Tie them to a single ordered event history.
func validateRotationOutcome(op Operation, events []Event) error {
	h := op.Health
	if h == nil || len(events) == 0 || events[0].At != h.StartedAt || events[0].Step != "health-verification" {
		return invalidRotation
	}
	from, at := Applying, op.Events[len(op.Events)-len(events)-1].At
	for _, ev := range events {
		if ev.From != from || ev.At.Before(at) {
			return invalidRotation
		}
		from, at = ev.To, ev.At
	}
	if events[0].To != Verifying || from != op.State {
		return invalidRotation
	}
	events = events[1:]
	for len(events) > 0 && events[0].Step == "health-observation" {
		if events[0].To != Verifying {
			return invalidRotation
		}
		events = events[1:]
	}
	if op.State == Verifying {
		if len(events) != 0 || op.Decision != nil || op.Rollback != nil || op.Failure != "" {
			return invalidRotation
		}
		return nil
	}
	d := op.Decision
	if d == nil || len(events) == 0 || events[0].Step != "verification-decision" || events[0].At != d.At || events[0].To != d.TargetState || d.At.Before(h.Evaluation.EvaluatedAt) {
		return invalidRotation
	}
	events = events[1:]
	if op.State == Completed || op.State == RecoveryRequired {
		if len(events) != 0 || op.Rollback != nil || op.State == Completed && op.Failure != "" || op.State == RecoveryRequired && op.Failure != d.Reason {
			return invalidRotation
		}
		return nil
	}
	r := op.Rollback
	if (op.State != RollingBack && op.State != RolledBack) || op.Failure != d.Reason || d.Action != VerificationRecoveryRequired || r == nil || r.FailedName != RotationFailedName(op.ID) || len(events) == 0 || events[0].At != r.StartedAt {
		return invalidRotation
	}
	steps := []string{"rollback-started", "candidate-stopped", "rename-candidate-prepared", "candidate-renamed", "rename-previous-prepared", "previous-renamed", "start-previous-prepared", "previous-started"}
	pending := []string{"stop-candidate", "", "rename-candidate", "", "rename-previous", "", "start-previous", ""}
	n := min(len(events), len(steps))
	for j, ev := range events[:n] {
		if ev.Step != steps[j] || ev.To != RollingBack {
			return invalidRotation
		}
	}
	if r.PendingStep != pending[n-1] || r.CandidateStopped != (n >= 2) || r.CandidateRenamed != (n >= 4) || r.PreviousRenamed != (n >= 6) || r.PreviousStarted != (n >= 8) {
		return invalidRotation
	}
	if len(events) == n {
		if !r.HealthObservedAt.IsZero() || r.HealthStatus != "" || op.State != RollingBack {
			return invalidRotation
		}
		return nil
	}
	for _, ev := range events[n:] {
		if ev.Step != "rollback-health" || ev.From != RollingBack || (ev.To != RollingBack && ev.To != RolledBack) || (ev.Detail == "healthy") != (ev.To == RolledBack) {
			return invalidRotation
		}
	}
	last := events[len(events)-1]
	if last.At != r.HealthObservedAt || last.Detail != r.HealthStatus {
		return invalidRotation
	}
	return nil
}

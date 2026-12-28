// Copyright 2026 Orisema contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/Orisema/Orisema-Infrastructure/internal/manifest"
	"github.com/Orisema/Orisema-Infrastructure/internal/operation"
	"github.com/Orisema/Orisema-Infrastructure/internal/planner"
	"github.com/Orisema/Orisema-Infrastructure/internal/runtime"
)

type rotationPair struct {
	candidate, previous runtime.Inspection
	resources           []operation.Resource
}

func (r *rotationApply) pair(op operation.Operation) (rotationPair, error) {
	var p rotationPair
	ctx := context.Background()
	e, b := op.Execution, op.Rollback
	active, failed := op.IntentResourceName(), operation.RotationFailedName(op.ID)
	names := []string{active, e.BackupName}
	free := ""
	if b != nil || op.State == operation.RecoveryRequired {
		free = failed
	}
	if b != nil && b.CandidateRenamed {
		names[0], free = failed, active
	}
	if b != nil && b.PreviousRenamed {
		names[1], free = active, e.BackupName
	}
	list, err := r.client.List(ctx)
	if err != nil {
		return p, errRotationChanged
	}
	counts := map[string]int{}
	for _, c := range list {
		for _, name := range c.Names {
			counts[name]++
		}
	}
	if counts[names[0]] != 1 || counts[names[1]] != 1 || free != "" && counts[free] != 0 {
		return p, errRotationChanged
	}
	mounts, nets, err := r.bindings(ctx)
	if err != nil {
		return p, err
	}
	svc, rot := op.Intent.Service, op.Intent.Rotation
	for i, id := range []string{e.CandidateID, e.PreviousID} {
		name := names[i]
		item, err := r.client.Inspect(ctx, name)
		if err != nil || item.ID != id || strings.TrimPrefix(item.Name, "/") != name || !runtime.Owned(item, op.Application, svc) || runtime.ImageID(item.ImageID) != rot.ImageID {
			return p, errRotationChanged
		}
		if !planner.MatchesHealthcheck(r.original.Services[0].Healthcheck, item) {
			return p, errRotationChanged
		}
		if item.State.Running {
			if len(nets[svc]) > 0 && len(item.NetworkSettings.Networks) != len(nets[svc]) {
				return p, errRotationChanged
			}
			for _, net := range nets[svc] {
				if item.NetworkSettings.Networks[net.Locator].NetworkID != net.Identity {
					return p, errRotationChanged
				}
			}
		}
		refs := map[string]int{}
		for _, ref := range item.Config.Secrets {
			refs[ref.ID]++
		}
		if len(item.Config.Secrets) != len(mounts[svc]) {
			return p, errRotationChanged
		}
		for _, m := range mounts[svc] {
			want := m.Identity
			if i == 1 && m.Target == rot.Target {
				want = rot.PreviousID
			}
			refs[want]--
			if refs[want] < 0 || item.Config.Labels["dev.orisema.secret."+m.Target] != "podman:"+want || item.Config.Labels[runtime.SecretBindingPrefix+m.Target] != "podman:"+m.Name {
				return p, errRotationChanged
			}
		}
		stopped := !item.State.Running && (item.State.Status == "exited" || item.State.Status == "stopped")
		if i == 0 {
			if b != nil && (b.CandidateStopped || !item.State.Running) && !stopped {
				return p, errRotationChanged
			}
			p.candidate = item
		} else {
			if (b == nil || !b.PreviousStarted) && !stopped {
				return p, errRotationChanged
			}
			p.previous = item
		}
		p.resources = append(p.resources, operation.Resource{Kind: "container", Name: name, ID: id, Ownership: operation.OwnershipManaged, Application: op.Application, Service: svc})
	}
	if !r.checkStep(op) {
		return p, errRotationChanged
	}
	return p, nil
}

func runRotationContinuation(args []string, m *manifest.Manifest, op operation.Operation, stdin io.Reader, stdout, stderr io.Writer) int {
	blocked := func() int {
		fmt.Fprintln(stderr, "rotation blocked or interrupted; inspect journal and runtime before further action")
		return 1
	}
	if m.Name != op.Application || len(m.Services) != 1 || m.Services[0].Name != op.Intent.Service || args[3] != op.Intent.Service || op.Execution == nil || op.Execution.CandidateID == "" {
		return blocked()
	}
	store, err := operation.OpenExistingWritableStore(args[5])
	if err != nil {
		return blocked()
	}
	r := rotationApply{path: args[2], store: store, original: m, authorized: op}
	switch args[1] {
	case "verify":
		if op.State != operation.Applying && op.State != operation.Verifying {
			return blocked()
		}
		op, err = r.verifyCandidate(op)
	case "rollback":
		if op.State != operation.RecoveryRequired {
			return blocked()
		}
		confirmation := "ROLLBACK UPDATE " + op.Application + "/" + op.Intent.Service + " " + op.ID
		fmt.Fprintf(stdout, "Type %s to restore the previous container: ", confirmation)
		answer, readErr := bufio.NewReader(stdin).ReadString('\n')
		if readErr != nil || strings.TrimSuffix(answer, "\n") != confirmation {
			return blocked()
		}
		op, err = r.restorePrevious(op)
	case "rollback-verify":
		if op.State != operation.RollingBack || op.Rollback == nil || !op.Rollback.PreviousStarted {
			return blocked()
		}
		p, e := r.pair(op)
		if e != nil {
			return blocked()
		}
		present, status := p.previous.HealthEvidence()
		if !present {
			status = "no-healthcheck"
		} else if !p.previous.State.Running || p.previous.State.Status != "running" {
			status = "not-running"
		}
		op, err = store.RecordUpdateRollbackHealth(op.ID, p.resources, status, time.Time{})
	default:
		return blocked()
	}
	if err != nil {
		return blocked()
	}
	fmt.Fprintf(stdout, "Rotation %s state=%s", op.ID, op.State)
	if op.State == operation.Verifying || op.State == operation.RollingBack {
		fmt.Fprint(stdout, " decision=WAIT")
	} else if op.Rollback == nil {
		fmt.Fprintf(stdout, " decision=%s", op.Decision.Action)
	}
	fmt.Fprintln(stdout)
	return 0
}

func (r *rotationApply) verifyCandidate(op operation.Operation) (operation.Operation, error) {
	policy, err := updateHealthPolicy(r.original.Services[0])
	if err != nil {
		return op, err
	}
	p, err := r.pair(op)
	if err != nil {
		return op, err
	}
	if op.State == operation.Applying {
		op, err = r.store.StartUpdateHealthVerification(op.ID, policy, p.resources, time.Time{})
		if err != nil {
			return op, err
		}
	}
	if op.Health.Policy != policy {
		return op, errRotationChanged
	}
	if !op.Health.Evaluation.Terminal {
		present, status := p.candidate.HealthEvidence()
		now := time.Now().UTC()
		obs := operation.HealthObservation{At: now, RuntimeAvailable: true, Running: p.candidate.State.Running && p.candidate.State.Status == "running", HealthcheckPresent: present, Status: status}
		op, err = r.store.RecordHealthObservation(op.ID, obs, now)
		if err != nil || !op.Health.Evaluation.Terminal {
			return op, err
		}
	}
	fresh, err := r.pair(op)
	if err != nil {
		return op, err
	}
	present, status := fresh.candidate.HealthEvidence()
	if op.Health.Evaluation.Succeeded && (!present || status != "healthy" || !fresh.candidate.State.Running || fresh.candidate.State.Status != "running") {
		return op, errRotationChanged
	}
	return r.store.CommitVerificationDecision(op.ID, fresh.resources, time.Time{})
}

func (r *rotationApply) restorePrevious(op operation.Operation) (operation.Operation, error) {
	p, err := r.pair(op)
	if err != nil {
		return op, err
	}
	op, err = r.store.BeginUpdateRollback(op.ID, operation.RotationFailedName(op.ID), p.resources, time.Time{})
	if err != nil {
		return op, err
	}
	ctx := context.Background()
	for i, step := range []string{"stop-candidate", "rename-candidate", "rename-previous", "start-previous"} {
		if i > 0 {
			op, err = r.store.PrepareUpdateRollbackStep(op.ID, step, time.Time{})
			if err != nil {
				return op, err
			}
		}
		p, err = r.pair(op)
		if err != nil {
			return op, err
		}
		switch step {
		case "stop-candidate":
			if p.candidate.State.Running {
				err = r.client.ControlExact(ctx, op.Application, op.Intent.Service, p.candidate.ID, "stop")
			}
		case "rename-candidate":
			err = r.client.RenameContainer(ctx, p.candidate.ID, op.Rollback.FailedName)
		case "rename-previous":
			err = r.client.RenameContainer(ctx, p.previous.ID, op.IntentResourceName())
		case "start-previous":
			err = r.client.ControlExact(ctx, op.Application, op.Intent.Service, p.previous.ID, "start")
		}
		if err != nil {
			return op, err
		}
		record := []string{"candidate-stopped", "candidate-renamed", "previous-renamed", "previous-started"}[i]
		op, err = r.store.RecordUpdateRollbackStep(op.ID, record, time.Time{})
		if err != nil {
			return op, err
		}
	}
	return op, nil
}

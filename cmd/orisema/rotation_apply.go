// Copyright 2026 Orisema contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"time"

	"github.com/Orisema/Orisema-Infrastructure/internal/manifest"
	"github.com/Orisema/Orisema-Infrastructure/internal/networks"
	"github.com/Orisema/Orisema-Infrastructure/internal/operation"
	"github.com/Orisema/Orisema-Infrastructure/internal/planner"
	"github.com/Orisema/Orisema-Infrastructure/internal/runtime"
	"github.com/Orisema/Orisema-Infrastructure/internal/secrets"
	"github.com/Orisema/Orisema-Infrastructure/internal/updateplan"
)

type rotationApply struct {
	path       string
	client     runtime.Client
	store      *operation.Store
	original   *manifest.Manifest
	authorized operation.Operation
}

var errRotationChanged = errors.New("rotation evidence changed or unavailable")

// Re-read the manifest and resolve all identities at each boundary. Never
// propagate a provider error, locator, or runtime output into diagnostics.
func (r *rotationApply) bindings(ctx context.Context) (map[string][]secrets.ResolvedMount, map[string][]networks.ResolvedBinding, error) {
	m, err := manifest.Load(r.path)
	if err != nil || !reflect.DeepEqual(m, r.original) || planner.ServiceDigest(m.Services[0]) != r.authorized.Intent.Rotation.ServiceDigest {
		return nil, nil, errRotationChanged
	}
	if !r.client.MatchesLocalImage(ctx, m.Services[0].Image, r.authorized.Intent.Rotation.ImageID) {
		return nil, nil, errRotationChanged
	}
	nets, err := resolveManifestNetworks(ctx, m)
	if err != nil {
		return nil, nil, errRotationChanged
	}
	mounts, err := secrets.ResolveManifest(ctx, m, map[secrets.Provider]secrets.Inspector{secrets.ProviderPodman: secrets.PodmanInspector{}})
	if err != nil {
		return nil, nil, errRotationChanged
	}
	res := r.authorized.Resources[0]
	req := operation.UpdateIntentRequest{Application: m.Name, Service: res.Service, ResourceName: res.Name, ResourceID: res.ID,
		CurrentImage: m.Services[0].Image, TargetImage: m.Services[0].Image, Bindings: updateBindingEvidence(m, res.Service, mounts, nets)}
	fresh, err := operation.RotationIntent(req, r.authorized.Intent.Rotation)
	if err != nil || fresh.PlanFingerprint != r.authorized.Intent.PlanFingerprint {
		return nil, nil, errRotationChanged
	}
	return mounts, nets, nil
}

// Inspect narrows apply eligibility to a running, unambiguous previous unit.
// The planner checks the immutable IDs of every reported secret against labels.
func (r *rotationApply) Inspect(ctx context.Context, name string) (runtime.Inspection, error) {
	item, err := r.client.Inspect(ctx, name)
	if err != nil || strings.TrimPrefix(item.Name, "/") != name || !item.State.Running || item.State.Status != "running" || len(item.Config.Secrets) != len(r.original.Services[0].Secrets) {
		return runtime.Inspection{}, errRotationChanged
	}
	return item, nil
}

// Before stopping, repeat the complete comparison against live Podman state.
// Once stopped, Podman may detach networks. From then on, bind the preserved
// unit by exact ID and ownership, and re-resolve the desired configuration.
func (r *rotationApply) plan(op operation.Operation) (string, []operation.Resource, error) {
	ctx := context.Background()
	if !reflect.DeepEqual(op.Intent, r.authorized.Intent) || !reflect.DeepEqual(op.Authorization, r.authorized.Authorization) {
		return "", nil, errRotationChanged
	}
	containers, err := r.client.List(ctx)
	if err != nil {
		return "", nil, errRotationChanged
	}
	if _, exists := runtime.Find(containers, operation.RotationBackupName(op.ID)); exists {
		return "", nil, errRotationChanged
	}
	mounts, nets, err := r.bindings(ctx)
	if err != nil {
		return "", nil, errRotationChanged
	}
	steps := updateplan.Build(r.original, planner.BuildInspectedResolvedRuntime(ctx, r.original, containers, r, mounts, nets))
	if len(steps) != 1 || steps[0].Action != updateplan.SecretRotationPlan || steps[0].DifferenceFingerprint != op.Intent.DifferenceFingerprint || !reflect.DeepEqual(steps[0].Rotation, op.Intent.Rotation) {
		return "", nil, errRotationChanged
	}
	step := steps[0]
	observed := operation.Resource{Kind: "container", Application: op.Application, Service: step.Service, Ownership: operation.OwnershipManaged, Name: step.Name, ID: step.CurrentID}
	if observed != op.Resources[0] {
		return "", nil, errRotationChanged
	}
	return op.Intent.PlanFingerprint, []operation.Resource{observed}, nil
}

func (r *rotationApply) checkStep(op operation.Operation) bool {
	if r.store.CheckContinuation(op.Application, op.ID) != nil {
		return false
	}
	current, err := r.store.Load(op.ID)
	return err == nil && reflect.DeepEqual(current, op) && reflect.DeepEqual(current.Intent, r.authorized.Intent)
}

func (r *rotationApply) stopped(ctx context.Context, op operation.Operation, renamed bool) bool {
	res := op.Resources[0]
	name, free := res.Name, op.Execution.BackupName
	if renamed {
		name, free = free, name
	}
	containers, err := r.client.List(ctx)
	if err != nil {
		return false
	}
	if _, exists := runtime.Find(containers, name); !exists {
		return false
	}
	if _, exists := runtime.Find(containers, free); exists {
		return false
	}
	item, err := r.client.Inspect(ctx, name)
	return err == nil && runtime.ImageID(item.ImageID) == op.Intent.Rotation.ImageID && item.ID == res.ID && strings.TrimPrefix(item.Name, "/") == name && runtime.Owned(item, op.Application, res.Service) && !item.State.Running && (item.State.Status == "exited" || item.State.Status == "stopped")
}

func (r *rotationApply) execute(op operation.Operation) (operation.Operation, error) {
	ctx := context.Background()
	id, res := op.ID, op.Resources[0]
	if !r.checkStep(op) {
		return op, errRotationChanged
	}
	if _, _, err := r.plan(op); err != nil {
		return op, err
	}
	if time.Now().After(op.Authorization.At.Add(operation.UpdateAuthorizationTTL)) {
		return op, errRotationChanged
	}
	if err := r.client.ControlExact(ctx, op.Application, res.Service, res.ID, "stop"); err != nil {
		return op, errRotationChanged
	}
	if _, err := r.store.RecordUpdateExecutionStep(id, "previous-stopped", "", time.Time{}); err != nil {
		return op, err
	}
	op, err := r.store.PrepareUpdateExecutionStep(id, "rename-previous", time.Time{})
	if err != nil || !r.checkStep(op) || !r.stopped(ctx, op, false) {
		return op, errRotationChanged
	}
	if _, _, err = r.bindings(ctx); err != nil {
		return op, err
	}
	if err = r.client.RenameContainer(ctx, res.ID, op.Execution.BackupName); err != nil {
		return op, errRotationChanged
	}
	if _, err = r.store.RecordUpdateExecutionStep(id, "previous-renamed", "", time.Time{}); err != nil {
		return op, err
	}
	op, err = r.store.PrepareUpdateExecutionStep(id, "create-candidate", time.Time{})
	if err != nil || !r.checkStep(op) || !r.stopped(ctx, op, true) {
		return op, errRotationChanged
	}
	mounts, nets, err := r.bindings(ctx)
	if err != nil {
		return op, err
	}
	candidate, err := r.client.CreateRotationCandidate(ctx, op.Application, op.Intent.Rotation.ImageID, r.original.Services[0], mounts[res.Service], nets[res.Service])
	if err != nil {
		return op, errRotationChanged
	}
	return r.store.RecordUpdateExecutionStep(id, "candidate-created", candidate, time.Time{})
}

func applyRotation(path string, m *manifest.Manifest, journal string, op operation.Operation, stdin io.Reader, stdout, stderr io.Writer) int {
	if m.Name != op.Application || len(m.Services) != 1 || m.Services[0].Name != op.Intent.Service {
		fmt.Fprintln(stderr, "secret rotation blocked: manifest mismatch")
		return 1
	}
	confirmation := "APPLY SECRET ROTATION " + op.Application + "/" + op.Intent.Service + " " + op.ID
	fmt.Fprintf(stdout, "Type %s to stop the current container and create an unverified candidate: ", confirmation)
	answer, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil || strings.TrimSuffix(answer, "\n") != confirmation {
		fmt.Fprintln(stderr, "cancelled; journal and runtime unchanged")
		return 1
	}
	store, err := operation.OpenExistingWritableStore(journal)
	if err != nil {
		fmt.Fprintln(stderr, "rotation journal unavailable")
		return 1
	}
	r := rotationApply{path: path, store: store, original: m, authorized: op}
	admitted, err := store.BeginRotationExecution(op.ID, r.plan)
	if err != nil {
		fmt.Fprintln(stderr, "rotation admission blocked; check authorization, plan, journal and rollback slot")
		return 1
	}
	result, err := r.execute(admitted)
	if err != nil {
		fmt.Fprintf(stderr, "rotation interrupted; inspect operation %s and slot %s; no automatic cleanup or rollback\n", op.ID, admitted.Execution.BackupName)
		return 1
	}
	fmt.Fprintf(stdout, "Rotation candidate created: %s state=%s\nPrevious container preserved as: %s\nHealth unverified; no rollback or cleanup performed.\n", result.Execution.CandidateID, result.State, result.Execution.BackupName)
	return 0
}

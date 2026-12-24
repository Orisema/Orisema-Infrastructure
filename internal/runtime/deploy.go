// Copyright 2026 Orisema contributors
// SPDX-License-Identifier: Apache-2.0

package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/Orisema/Orisema-Infrastructure/internal/manifest"
	"github.com/Orisema/Orisema-Infrastructure/internal/networks"
	"github.com/Orisema/Orisema-Infrastructure/internal/publicconfig"
	"github.com/Orisema/Orisema-Infrastructure/internal/secrets"
)

// Deploy creates a new container only. It never replaces, removes, or updates
// an existing container. Podman is responsible for enforcing port conflicts.
func (c Client) Deploy(ctx context.Context, app string, s manifest.Service) (string, error) {
	return c.DeployWithSecrets(ctx, app, s, nil)
}

// DeployWithSecrets creates a new container with already resolved, immutable
// provider identities. The caller must revalidate these identities immediately
// before invoking this method.
func (c Client) DeployWithSecrets(ctx context.Context, app string, s manifest.Service, mounts []secrets.ResolvedMount) (string, error) {
	return c.DeployWithResolved(ctx, app, s, mounts, nil)
}

// DeployWithResolved creates a container using already resolved secret and
// network identities. The caller must revalidate them immediately beforehand.
func (c Client) DeployWithResolved(ctx context.Context, app string, s manifest.Service, mounts []secrets.ResolvedMount, networkBindings []networks.ResolvedBinding) (string, error) {
	if len(s.Networks) != len(networkBindings) {
		return "", fmt.Errorf("network delivery metadata is incomplete; no changes made")
	}
	name := "orisema-" + app + "-" + s.Name
	bin := c.Binary
	if bin == "" {
		bin = "podman"
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()

	// Check all containers, including stopped ones, before attempting creation.
	containers, err := c.List(ctx)
	if err != nil {
		return "", err
	}
	if _, exists := Find(containers, name); exists {
		return "", fmt.Errorf("container %q already exists; refusing to replace it", name)
	}

	args := []string{"run", "--detach", "--name", name,
		"--label", "dev.orisema.managed=true",
		"--label", "dev.orisema.app=" + app,
		"--label", "dev.orisema.service=" + s.Name,
		"--security-opt", "no-new-privileges",
	}
	if len(s.PublicEnvironment) != 0 {
		names, digest := publicconfig.Metadata(s.PublicEnvironment)
		args = append(args,
			"--label", publicconfig.NamesLabel+"="+names,
			"--label", publicconfig.HashLabel+"="+digest)
		for _, entry := range s.PublicEnvironment {
			args = append(args, "--env", entry.Name+"="+entry.Value)
		}
	}
	for i, binding := range networkBindings {
		if binding.Name != s.Networks[i].Name || binding.Provider != networks.ProviderPodman || binding.Identity == "" || binding.Driver != "bridge" {
			return "", fmt.Errorf("network %q has unsupported or incomplete resolved metadata; no changes made", s.Networks[i].Name)
		}
		args = append(args,
			"--label", networkLabel(binding.Name)+"="+string(binding.Provider)+":"+binding.Identity+":"+binding.Driver,
			"--network", binding.Identity)
	}
	if h := s.Healthcheck; h != nil {
		// Explicit JSON prevents Podman from interpreting commands such as "none"
		// or JSON-looking shell text as a different healthcheck mode.
		command, err := json.Marshal([]string{"CMD-SHELL", h.Command})
		if err != nil {
			return "", fmt.Errorf("encode healthcheck command: %w", err)
		}
		args = append(args, "--health-cmd", string(command),
			"--health-interval", h.Interval,
			"--health-timeout", h.Timeout,
			"--health-retries", strconv.Itoa(h.Retries))
	}
	if r := s.Restart; r != nil {
		policy := r.Policy
		if r.Policy == "on-failure" {
			policy += ":" + strconv.Itoa(r.MaxRetries)
		}
		args = append(args, "--restart", policy)
	}
	for _, p := range s.Ports {
		published := strconv.Itoa(p.Host) + ":" + strconv.Itoa(p.Container) + "/tcp"
		if p.HostIP != "" {
			published = net.JoinHostPort(p.HostIP, strconv.Itoa(p.Host)) + ":" + strconv.Itoa(p.Container) + "/tcp"
		}
		args = append(args, "--publish", published)
	}
	var bindingErr error
	args, bindingErr = appendSecretArgs(args, mounts)
	if bindingErr != nil {
		return "", bindingErr
	}
	args = append(args, s.Image)
	// No shell interpolation; arguments are passed directly to Podman.
	out, err := exec.CommandContext(ctx, bin, args...).CombinedOutput()
	if err != nil {
		cleanup := c.cleanupFailedCreate(name, app, s.Name)
		return "", fmt.Errorf("podman run failed: %w: %s%s", err, strings.TrimSpace(string(out)), cleanup)
	}
	return strings.TrimSpace(string(out)), nil
}

// SecretBindingPrefix separates logical bindings from immutable identity labels.
const SecretBindingPrefix = "dev.orisema.secret-binding."

func secretLabel(target string) string {
	return "dev.orisema.secret." + target
}

func networkLabel(name string) string {
	return "dev.orisema.network." + name
}

// cleanupFailedCreate handles Podman's documented behavior of retaining a
// created-but-not-started container after some `podman run` failures (for
// example, an occupied host port). It removes only the exact new name and only
// after its Orisema ownership labels have been verified.
func (c Client) cleanupFailedCreate(name, app, service string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	containers, err := c.List(ctx)
	if err != nil {
		return fmt.Sprintf("; automatic cleanup could not list containers: %v", err)
	}
	if _, exists := Find(containers, name); !exists {
		return ""
	}
	item, err := c.Inspect(ctx, name)
	if err != nil {
		return fmt.Sprintf("; automatic cleanup refused: ownership could not be verified: %v", err)
	}
	if !Owned(item, app, service) {
		return "; automatic cleanup refused: ownership labels do not match"
	}
	bin := c.Binary
	if bin == "" {
		bin = "podman"
	}
	out, err := exec.CommandContext(ctx, bin, "rm", "--force", name).CombinedOutput()
	if err != nil {
		return fmt.Sprintf("; automatic cleanup failed: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return "; partially created container removed"
}

func appendSecretArgs(args []string, mounts []secrets.ResolvedMount) ([]string, error) {
	for _, mount := range mounts {
		runtimeIdentity := mount.RuntimeIdentity
		if runtimeIdentity == "" {
			runtimeIdentity = mount.Identity
		}
		if !manifest.ValidSecretBinding(mount.Name, mount.Target) || (mount.Provider != secrets.ProviderPodman && mount.Provider != secrets.ProviderFile) || mount.Identity == "" || runtimeIdentity == "" {
			return nil, fmt.Errorf("unsupported or incomplete secret metadata")
		}
		args = append(args,
			"--label", SecretBindingPrefix+mount.Target+"="+string(mount.Provider)+":"+mount.Name,
			"--label", secretLabel(mount.Target)+"="+string(mount.Provider)+":"+mount.Identity,
			"--secret", runtimeIdentity+",target="+mount.Target+",type=mount")
	}
	return args, nil
}

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// command lets tests supply a private engine without shell interpolation.
type command func(context.Context, ...string) ([]byte, error)

// docker runs a bounded CLI request against the active Docker context.
func docker(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", args...).Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("docker %s: %w: %s", args[0], err, strings.TrimSpace(string(exit.Stderr)))
		}
		return nil, fmt.Errorf("docker %s: %w", args[0], err)
	}
	return out, nil
}

// container is one JSON row from docker ps, with the untruncated ID used for all actions.
type container struct {
	// ID binds confirmations to a particular container instance.
	ID string
	// Names holds the display name returned by Docker.
	Names string
	// Image identifies the configured image reference.
	Image string
	// State selects valid lifecycle controls.
	State string
	// Status describes uptime or the last exit.
	Status string
	// Ports contains the exposed and published port mappings.
	Ports string
}

// usage holds a single sample of the selected container's resource counters.
type usage struct {
	// CPUPerc is Docker's formatted CPU share.
	CPUPerc string
	// MemUsage reports used and available memory.
	MemUsage string
	// NetIO shows cumulative network traffic.
	NetIO string
	// BlockIO shows cumulative storage traffic.
	BlockIO string
	// PIDs is the number of active processes and threads.
	PIDs string
}

// containers decodes newline-delimited Docker objects and keeps rows stable across restarts.
func containers(data []byte) ([]container, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	var rows []container
	for decoder.More() {
		var row container
		if err := decoder.Decode(&row); err != nil {
			return nil, fmt.Errorf("decode container: %w", err)
		}
		if row.ID == "" || strings.HasPrefix(row.ID, "-") {
			return nil, fmt.Errorf("invalid container ID")
		}
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(a, b container) int { return strings.Compare(a.Names, b.Names) })
	return rows, nil
}

// sample reads resource counters only for the focused container.
func sample(ctx context.Context, run command, id string) (usage, error) {
	data, err := run(ctx, "stats", "--no-stream", "--format", "{{json .}}", id)
	if err != nil {
		return usage{}, err
	}
	var value usage
	if err = json.Unmarshal(data, &value); err != nil {
		return usage{}, fmt.Errorf("decode stats: %w", err)
	}
	return value, nil
}

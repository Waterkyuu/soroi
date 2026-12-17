package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Waterkyuu/soroi"
)

// backend shares reads across windows and admits one local write at a time.
type backend struct {
	// client owns query data and subscriptions for the lifetime of the application.
	client *soroi.Client
	// run executes Git inside the selected repository.
	run command
	// write serializes index and commit actions, including their follow-up reads.
	write *soroi.MutationHandle[operation, *receipt]
}

// operation binds the user's intent to the workspace they reviewed.
type operation struct {
	// repo is a registered working tree.
	repo string
	// verb selects a supported index or commit operation.
	verb string
	// path is one literal path for staging or unstaging.
	path string
	// message is the text for a local commit.
	message string
	// seen holds the status and staged patch shown before the write.
	seen snapshot
}

// receipt lists only the reads that actually finished after a successful write.
type receipt struct {
	// Refreshed identifies observed queries refreshed by this action.
	Refreshed []string
	// Warning separates sync failures from a rejected write.
	Warning string
}

// snapshot carries the shared status and one window-specific result.
type snapshot struct {
	// Status drives file counts and the active branch in both windows.
	Status status
	// Patch shows the index that would be committed.
	Patch string
	// Log contains recent commits for the history window.
	Log []revision
	// Busy blocks actions until both queries settle.
	Busy bool
	// Error preserves prior values alongside a failed refresh.
	Error string
	// Version identifies the HEAD and index shown to the user.
	Version string
}

// newBackend scopes one mutation to all windows so double clicks cannot overlap writes.
func newBackend(run command) *backend {
	b := &backend{client: soroi.NewClient(soroi.Options{StaleTime: time.Minute, MaxEntries: 48}), run: run}
	b.write = soroi.Mutation(b.client, b.apply, b.sync)
	return b
}

// close stops pending work when the last application window exits.
func (b *backend) close() { b.write.Close(); b.client.Close() }

// readStatus loads both the current ref and the two columns of file changes.
func (b *backend) readStatus(ctx context.Context, repo string) (status, error) {
	raw, err := b.run(ctx, repo, "status", "--porcelain=v2", "--branch", "--no-renames", "-z", "-uall")
	if err != nil {
		return status{}, err
	}
	return parseStatus(raw)
}

// patch reads the exact staged diff, including full blob IDs for binary changes.
func (b *backend) patch(ctx context.Context, repo string) (string, error) {
	return b.run(
		ctx,
		repo,
		"diff",
		"--cached",
		"--no-ext-diff",
		"--no-textconv",
		"--no-color",
		"--full-index",
		"--no-renames",
	)
}

// watch shares status while each window subscribes only to its own second query.
func (b *backend) watch(repo string, log bool) *soroi.QueriesHandle[snapshot] {
	shared := soroi.Definition[status]{Key: repo + "/status", Fetcher: func(ctx context.Context) (status, error) {
		return b.readStatus(ctx, repo)
	}}
	var detail soroi.QuerySpec = soroi.Definition[string]{Key: repo + "/index", Fetcher: func(ctx context.Context) (string, error) {
		return b.patch(ctx, repo)
	}}
	if log {
		detail = soroi.Definition[[]revision]{
			Key: repo + "/history",
			Fetcher: func(ctx context.Context) ([]revision, error) {
				return history(ctx, b.run, repo)
			},
		}
	}
	return soroi.QueriesWithCombine(b.client, combineGit, shared, detail)
}

// combineGit projects two independent query snapshots without dropping retained data on error.
func combineGit(states []soroi.Snapshot[any]) snapshot {
	var v snapshot
	for _, s := range states {
		v.Busy = v.Busy || s.Fetching || (!s.HasData && s.Err == nil)
		if s.Err != nil {
			v.Error = s.Err.Error()
		}
		switch data := s.Data.(type) {
		case status:
			v.Status = data
		case string:
			v.Patch = data
		case []revision:
			v.Log = data
		}
	}
	v.Version = version(v.Status, v.Patch)
	return v
}

// version detects stale views of a branch or staged content before committing.
func version(s status, patch string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(s.Branch+"\x00"+s.Head+"\x00"+patch)))
}

// apply restricts writes to a reviewed path or the previously displayed index.
func (b *backend) apply(ctx context.Context, op operation) (*receipt, error) {
	stale := errors.New("repository changed, refresh and review again")
	if op.seen.Busy || op.seen.Error != "" {
		return nil, stale
	}
	current, err := b.readStatus(ctx, op.repo)
	if err != nil {
		return nil, err
	}
	if current.Head != op.seen.Status.Head || current.Branch != op.seen.Status.Branch {
		return nil, stale
	}
	var args []string
	switch op.verb {
	case "stage", "unstage":
		index := slices.IndexFunc(current.Files, func(c change) bool { return c.Path == op.path })
		if index < 0 || !slices.Contains(op.seen.Status.Files, current.Files[index]) {
			return nil, stale
		}
		row := current.Files[index]
		switch {
		case op.verb == "stage" && row.Work != ".":
			args = []string{"add", "--", op.path}
		case op.verb == "unstage" && row.Index != ".":
			args = []string{"restore", "--staged", "--", op.path}
		default:
			return nil, stale
		}
	case "commit":
		msg := strings.TrimSpace(op.message)
		if msg == "" || op.seen.Patch == "" {
			return nil, errors.New("stage changes and enter a commit message")
		}
		patch, err := b.patch(ctx, op.repo)
		if err != nil {
			return nil, err
		}
		if version(current, patch) != op.seen.Version {
			return nil, stale
		}
		args = []string{"commit", "-m", msg}
	default:
		return nil, errors.New("unsupported Git operation")
	}
	if _, err = b.run(ctx, op.repo, args...); err != nil {
		return nil, err
	}
	return &receipt{Refreshed: []string{}}, nil
}

// sync refreshes status and the index after every write, adding history only for a commit.
func (b *backend) sync(ctx context.Context, r *receipt, op operation) error {
	keys := []any{op.repo + "/status", op.repo + "/index"}
	if op.verb == "commit" {
		keys = append(keys, op.repo+"/history")
	}
	results, err := b.client.InvalidateAndWait(ctx, keys)
	for _, result := range results {
		if result.Refreshed {
			r.Refreshed = append(r.Refreshed, strings.TrimPrefix(fmt.Sprint(result.Key), op.repo+"/"))
		}
	}
	return err
}

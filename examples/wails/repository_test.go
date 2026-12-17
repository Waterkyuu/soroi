package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Waterkyuu/soroi"
)

// TestStatusRows checks the two independent columns and literal names from Git's NUL output.
func TestStatusRows(t *testing.T) {
	s, err := parseStatus(
		"# branch.oid abc\x00# branch.head topic\x001 MM N... 100644 100644 100644 a b a b\x00? -d\nnew\x00",
	)
	if err != nil || s.Branch != "topic" || s.Head != "abc" || len(s.Files) != 2 {
		t.Fatalf("%+v %v", s, err)
	}
	if row := s.Files[0]; row.Path != "a b" || row.Index != "M" || row.Work != "M" {
		t.Fatal(row)
	}
	if s.Files[1].Path != "-d\nnew" {
		t.Fatal(s.Files)
	}
	for _, bad := range []string{"1 short", "? ", "u UU foo", "2 R path"} {
		if _, err := parseStatus(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

// TestGitWindows runs real commands against an isolated repository and observes both subscriptions.
func TestGitWindows(t *testing.T) {
	ctx := t.Context()
	repo, err := sample(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	server := newBackend(git)
	defer server.close()
	workspace := server.watch(repo, false)
	defer workspace.Close()
	before := settledGit(t, workspace)
	history := server.watch(repo, true)
	defer history.Close()
	initial := settledGit(t, history)
	if before.Status.Head != initial.Log[0].ID || len(before.Status.Files) != 2 || before.Patch == "" ||
		server.client.Stats().Loads != 3 {
		t.Fatalf("initial %+v %+v", before, initial)
	}
	file := before.Status.Files[0].Path
	if before.Status.Files[0].Index != "." {
		file = before.Status.Files[1].Path
	}
	write := func(op, path, message string, seen snapshot) {
		t.Helper()
		result, err := server.write.Mutate(
			ctx,
			operation{repo: repo, verb: op, path: path, message: message, seen: seen},
		)
		if err != nil || result.SyncErr != nil {
			t.Fatalf("%s %v %v", op, err, result.SyncErr)
		}
		keys := []string{"status", "index"}
		if op == "commit" {
			keys = append(keys, "history")
		}
		if !slices.Equal(result.Data.Refreshed, keys) {
			t.Fatal(result.Data.Refreshed)
		}
	}
	write("stage", file, "", before)
	staged := settledGit(t, workspace)
	preview := settledGit(t, history)
	if staged.Patch == before.Patch || preview.Status.Files[0].Work != "." || preview.Status.Files[1].Work != "." ||
		server.client.Stats().Loads != 5 {
		t.Fatal("staging must refresh status and the index, leaving history alone")
	}
	write("unstage", file, "", staged)
	unstaged := settledGit(t, workspace)
	if unstaged.Patch != before.Patch {
		t.Fatal("unstage changed an unrelated file")
	}
	write("stage", file, "", unstaged)
	staged = settledGit(t, workspace)
	if _, err = server.write.Mutate(
		ctx,
		operation{repo: repo, verb: "commit", seen: before, message: "stale"},
	); err == nil {
		t.Fatal("committed a different index")
	}
	write("commit", "", "Add crossfade", staged)
	clean := settledGit(t, workspace)
	updated := settledGit(t, history)
	if clean.Patch != "" || len(clean.Status.Files) != 0 || clean.Status.Head != updated.Log[0].ID ||
		updated.Log[0].Subject != "Add crossfade" || len(initial.Log)+1 != len(updated.Log) || server.client.Stats().Loads != 12 {
		t.Fatalf("unexpected windows %+v %+v", clean, updated)
	}
}

// TestGitGuards covers rejected paths, empty messages, cancellation and a refresh failure after success.
func TestGitGuards(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	if _, err := rootPath(ctx, dir); err == nil {
		t.Fatal("accepted non-repository")
	}
	repo, err := sample(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = git(canceled, repo, "status"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	var fail atomic.Bool
	server := newBackend(func(ctx context.Context, repo string, args ...string) (string, error) {
		if fail.Load() && args[0] == "status" {
			return "", errors.New("status unavailable")
		}
		out, err := git(ctx, repo, args...)
		if args[0] == "commit" && err == nil {
			fail.Store(true)
		}
		return out, err
	})
	defer server.close()
	w := server.watch(repo, false)
	defer w.Close()
	seen := settledGit(t, w)
	for _, op := range []operation{{verb: "stage", path: "../bad"}, {verb: "stage", path: ":(glob)*"}, {verb: "commit", message: "   "}, {verb: "push"}} {
		op.repo, op.seen = repo, seen
		if _, err := server.write.Mutate(ctx, op); err == nil {
			t.Fatal(op.verb)
		}
	}
	result, err := server.write.Mutate(
		ctx,
		operation{repo: repo, verb: "commit", seen: seen, message: "Save staged change"},
	)
	if err != nil || result.SyncErr == nil {
		t.Fatalf("%v %+v", err, result)
	}
	if got, err := git(
		ctx,
		repo,
		"log",
		"-1",
		"--format=%s",
	); err != nil ||
		strings.TrimSpace(got) != "Save staged change" {
		t.Fatal(got, err)
	}
	if !slices.Equal(result.Data.Refreshed, []string{"index"}) {
		t.Fatal(result.Data.Refreshed)
	}
}

// settledGit consumes updates until all the subscribed Git reads have succeeded.
func settledGit(t *testing.T, group *soroi.QueriesHandle[snapshot]) snapshot {
	t.Helper()
	timeout := time.After(10 * time.Second)
	for {
		select {
		case s, ok := <-group.Updates():
			if !ok || s.Error != "" {
				t.Fatalf("watch closed or failed %+v", s)
			}
			if !s.Busy {
				return s
			}
		case <-timeout:
			t.Fatal("missing Git update")
		}
	}
}

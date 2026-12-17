package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// command runs a Git operation inside a registered working tree.
type command func(context.Context, string, ...string) (string, error)

// output caps each response before it can enter the cache or cross the webview bridge.
type output struct {
	// data stores at most two MiB of Git output.
	data bytes.Buffer
}

// Write rejects oversized output instead of displaying a partial index for commit.
func (o *output) Write(data []byte) (int, error) {
	if o.data.Len()+len(data) > 2<<20 {
		return 0, errors.New("git output exceeds 2 MiB")
	}
	return o.data.Write(data)
}

// git uses literal path arguments and the repository's normal Git identity and hooks.
func git(ctx context.Context, repo string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = repo
	cmd.Env = []string{}
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		switch name {
		case "GIT_DIR",
			"GIT_COMMON_DIR",
			"GIT_WORK_TREE",
			"GIT_INDEX_FILE",
			"GIT_OBJECT_DIRECTORY",
			"GIT_ALTERNATE_OBJECT_DIRECTORIES":
			continue
		}
		cmd.Env = append(cmd.Env, entry)
	}
	cmd.Env = append(cmd.Env, "GIT_TERMINAL_PROMPT=0", "GIT_LITERAL_PATHSPECS=1", "GIT_OPTIONAL_LOCKS=0")
	var out, diag output
	cmd.Stdout, cmd.Stderr = &out, &diag
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("git %s: %w %s", args[0], err, strings.TrimSpace(diag.data.String()))
	}
	return out.data.String(), nil
}

// rootPath resolves a trusted folder to a working tree, excluding bare repositories.
func rootPath(ctx context.Context, path string) (string, error) {
	out, err := git(ctx, path, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	return filepath.Clean(strings.TrimSuffix(out, "\n")), nil
}

// change distinguishes the index column from the working tree column of Git status.
type change struct {
	// Path is relative to the working tree root and never interpreted as a glob.
	Path string
	// Index records the staged delta from HEAD.
	Index string
	// Work records the unstaged delta from the index.
	Work string
}

// status is the common source of branch and change counts in both windows.
type status struct {
	// Branch is the checked out ref name or Git's detached label.
	Branch string
	// Head identifies the commit on which the index is based.
	Head string
	// Files preserves Git's ordering of tracked and untracked paths.
	Files []change
}

// parseStatus decodes porcelain v2 with rename detection disabled, preserving embedded whitespace.
func parseStatus(raw string) (status, error) {
	s := status{Files: []change{}}
	for row := range strings.SplitSeq(raw, "\x00") {
		if row == "" {
			continue
		}
		var file change
		switch {
		case strings.HasPrefix(row, "# branch.head "):
			s.Branch = strings.TrimPrefix(row, "# branch.head ")
			continue
		case strings.HasPrefix(row, "# branch.oid "):
			s.Head = strings.TrimPrefix(row, "# branch.oid ")
			continue
		case strings.HasPrefix(row, "# "):
			continue
		case strings.HasPrefix(row, "? "):
			file = change{Path: row[2:], Index: ".", Work: "?"}
		case strings.HasPrefix(row, "1 "):
			fields := strings.SplitN(row, " ", 9)
			if len(fields) != 9 || len(fields[1]) != 2 {
				return s, errors.New("incomplete Git status")
			}
			file = change{Path: fields[8], Index: fields[1][:1], Work: fields[1][1:]}
		default:
			return s, errors.New("resolve conflicts in Git before continuing")
		}
		if !filepath.IsLocal(file.Path) || !utf8.ValidString(file.Path) {
			return s, errors.New("unsupported Git path")
		}
		s.Files = append(s.Files, file)
	}
	if s.Head == "" || s.Head == "(initial)" {
		return s, errors.New("open a repository with at least one commit")
	}
	return s, nil
}

// revision is one entry in the history window.
type revision struct {
	// ID is the full object name used to compare HEAD across windows.
	ID string
	// Subject is the first line of the commit message.
	Subject string
	// Author is the Git author recorded in the commit.
	Author string
}

// history reads a short NUL-delimited log so punctuation in commit subjects remains intact.
func history(ctx context.Context, run command, repo string) ([]revision, error) {
	out, err := run(ctx, repo, "log", "--no-show-signature", "-30", "-z", "--format=%H%x00%s%x00%an")
	if err != nil {
		return nil, err
	}
	parts := strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
	if len(parts)%3 != 0 {
		return nil, errors.New("incomplete Git log")
	}
	rows := make([]revision, 0, len(parts)/3)
	for i := 0; i < len(parts); i += 3 {
		rows = append(rows, revision{ID: parts[i], Subject: parts[i+1], Author: parts[i+2]})
	}
	return rows, nil
}

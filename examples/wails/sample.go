package main

import (
	"context"
	"os"
	"path/filepath"
)

// sample builds a disposable local repository with one staged edit and one working tree edit.
func sample(ctx context.Context, parent string) (string, error) {
	repo := filepath.Join(parent, "soundboard")
	if err := os.Mkdir(repo, 0o700); err != nil {
		return "", err
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.name", "Mika Chen"},
		{"config", "user.email", "mika@example.org"},
		{"config", "commit.gpgSign", "false"},
		{"config", "core.hooksPath", filepath.Join(repo, ".git", "empty-hooks")},
	} {
		if _, err := git(ctx, repo, args...); err != nil {
			return "", err
		}
	}
	for _, entry := range []struct{ path, body, title string }{
		{"README.md", "# Soundboard\n", "Create the audio workspace"},
		{"queue.ts", "export const queue: string[] = []\n", "Keep tracks in a play queue"},
		{"shortcuts.ts", "export const keys = { play: 'Space' }\n", "Add keyboard shortcuts"},
		{"player.ts", "export const player = {\n  volume: 0.8,\n  crossfade: false,\n  duration: 0,\n}\n", "Add playback settings"},
		{"player.ts", "export const player = {\n  volume: 0.8,\n  crossfade: true,\n  duration: 3,\n}\n", ""},
		{"shortcuts.ts", "export const keys = { play: 'Space', fade: 'F' }\n", ""},
	} {
		if err := os.WriteFile(filepath.Join(repo, entry.path), []byte(entry.body), 0o600); err != nil {
			return "", err
		}
		if entry.title == "" && entry.path == "shortcuts.ts" {
			continue
		}
		if _, err := git(ctx, repo, "add", "--", entry.path); err != nil {
			return "", err
		}
		if entry.title != "" {
			if _, err := git(ctx, repo, "commit", "-qm", entry.title); err != nil {
				return "", err
			}
		}
	}
	return repo, nil
}

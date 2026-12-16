// Command checklinks checks relative Markdown links and images against local directory entries.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Waterkyuu/soroi"
)

// main returns a nonzero exit status so CI can reject broken links.
func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run shares directory listings across all input files and reports every broken reference.
func run(files []string, out io.Writer) error {
	if len(files) == 0 {
		return errors.New("usage: checklinks FILE.md [FILE.md ...]")
	}
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()

	// Skip inline code and match simple inline links, including image destinations.
	link := regexp.MustCompile("`[^`]*`" + `|\[[^\]]*\]\(([^()\s]+)\)`)
	var checked, broken int
	for _, file := range files {
		data, err := os.ReadFile(filepath.Clean(file))
		if err != nil {
			return fmt.Errorf("read document: %w", err)
		}
		var fence string
		for i, line := range strings.Split(string(data), "\n") {
			trimmed := strings.TrimSpace(line)
			if fence != "" {
				if strings.HasPrefix(trimmed, fence) {
					fence = ""
				}
				continue
			}
			if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
				fence = trimmed[:3]
				continue
			}
			for _, match := range link.FindAllStringSubmatch(line, -1) {
				path, err := localPath(match[1])
				if path == "" && err == nil {
					continue
				}
				checked++
				if err == nil {
					err = checkPath(client, filepath.Dir(file), path)
					if err == nil {
						continue
					}
				}
				broken++
				_, writeErr := fmt.Fprintf(
					out,
					"%s:%d: %s: %v\n",
					file,
					i+1,
					match[1],
					err,
				)
				if writeErr != nil {
					return fmt.Errorf("write diagnostic: %w", writeErr)
				}
			}
		}
	}
	_, err := fmt.Fprintf(
		out,
		"Files: %d  Local links: %d  Directory reads: %d  Broken: %d\n",
		len(files),
		checked,
		client.Stats().Loads,
		broken,
	)
	if err != nil {
		return fmt.Errorf("write summary: %w", err)
	}
	if broken > 0 {
		return errors.New("broken local links")
	}
	return nil
}

// localPath returns the decoded relative path, ignoring fragments and external URLs.
func localPath(raw string) (string, error) {
	target, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("invalid link: %w", err)
	}
	if target.IsAbs() || target.Host != "" {
		return "", nil
	}
	if strings.HasPrefix(target.Path, "/") || filepath.IsAbs(target.Path) {
		return "", nil
	}
	return target.Path, nil
}

// checkPath compares each component with the spelling on disk, even on case-insensitive filesystems.
func checkPath(client *soroi.Client, dir, path string) error {
	parts := strings.Split(path, "/")
	for i, name := range parts {
		switch name {
		case "", ".":
			continue
		case "..":
			dir = filepath.Join(dir, "..")
			continue
		}
		entries, err := soroi.Fetch(
			context.Background(),
			client,
			dir,
			readDirectory(dir),
		)
		if err != nil {
			return err
		}
		entry, ok := entries[name]
		if !ok {
			for actual := range entries {
				if strings.EqualFold(name, actual) {
					return fmt.Errorf("expected %s", actual)
				}
			}
			return errors.New("not found")
		}
		dir = filepath.Join(dir, name)
		isDir := entry.IsDir()
		if entry.Type()&os.ModeSymlink != 0 {
			info, err := os.Stat(dir) // #nosec G703 -- Check the local symlink target without reading its contents.
			if err != nil {
				return fmt.Errorf("follow link: %w", err)
			}
			isDir = info.IsDir()
		}
		if i < len(parts)-1 && !isDir {
			return fmt.Errorf("%s is not a directory", name)
		}
	}
	return nil
}

// readDirectory builds an index once per load so links can look up names without rescanning the listing.
func readDirectory(dir string) soroi.Fetcher[map[string]os.DirEntry] {
	return func(context.Context) (map[string]os.DirEntry, error) {
		files, err := os.ReadDir(dir)
		if err != nil {
			return nil, fmt.Errorf("list directory: %w", err)
		}
		index := make(map[string]os.DirEntry, len(files))
		for _, file := range files {
			index[file.Name()] = file
		}
		return index, nil
	}
}

package main

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// item represents a relative file path or a category and its logical size.
type item struct {
	// Path is relative to the selected folder for file rows.
	Path string
	// Bytes measures logical length, including sparse regions.
	Bytes int64
}

// report is an immutable summary shared across panels and windows.
type report struct {
	// Bytes adds the logical lengths of all regular files.
	Bytes int64
	// Files counts regular files, including empty ones.
	Files int
	// Folders counts descendants without the root.
	Folders int
	// Categories groups bytes by file type.
	Categories []item
	// Largest bounds the list sent to the webview.
	Largest []item
	// Candidates lists files with a matching base name and length.
	Candidates []item
}

// scan reads metadata only and never follows symbolic links.
func scan(ctx context.Context, root string) (report, error) {
	var result report
	files := []item{}
	counts := map[item]int{}
	totals := map[string]int64{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() {
			if path != root {
				result.Folders++
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		name, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		size := info.Size()
		files = append(files, item{Path: name, Bytes: size})
		counts[item{Path: entry.Name(), Bytes: size}]++
		totals[category(name)] += size
		result.Bytes += size
		result.Files++
		return nil
	})
	if err != nil {
		return report{}, fmt.Errorf("scan folder: %w", err)
	}
	for name, size := range totals {
		result.Categories = append(result.Categories, item{Path: name, Bytes: size})
	}
	sortBySize(result.Categories)
	sortBySize(files)
	result.Largest = append([]item{}, files[:min(100, len(files))]...)
	for _, file := range files {
		key := item{Path: filepath.Base(file.Path), Bytes: file.Bytes}
		if counts[key] > 1 {
			result.Candidates = append(result.Candidates, file)
			if len(result.Candidates) == 100 {
				break
			}
		}
	}
	return result, nil
}

// sortBySize keeps equally sized items in a stable alphabetical order.
func sortBySize(rows []item) {
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Bytes == rows[j].Bytes {
			return rows[i].Path < rows[j].Path
		}
		return rows[i].Bytes > rows[j].Bytes
	})
}

// category assigns each file to one treemap region by extension.
func category(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mov", ".mp4", ".mkv", ".webm":
		return "Video"
	case ".jpg", ".png", ".webp", ".psd", ".raw", ".svg", ".heic":
		return "Images"
	case ".wav", ".mp3", ".aiff", ".flac":
		return "Audio"
	case ".zip", ".tar", ".gz", ".dmg", ".7z":
		return "Archives"
	case ".pdf", ".docx", ".txt", ".md":
		return "Documents"
	case ".go", ".ts", ".tsx", ".js", ".css", ".html":
		return "Code"
	default:
		return "Other"
	}
}

// seed creates sparse sample files in a private temporary directory.
func seed(root string) error {
	for name, mb := range map[string]int64{
		"Studio/Footage/Coastline.mov": 182, "Studio/Footage/Overlook.mp4": 92,
		"Studio/Design/Key visual.psd": 115, "Studio/Design/Cover.png": 28,
		"Studio/Delivery/Cover.png": 28, "Studio/Delivery/Masters.zip": 103,
		"Studio/Sound/Morning.wav": 54, "Studio/Sound/Field notes.wav": 24,
		"Studio/Brief/Storyboard.pdf": 32, "Studio/Brief/Palette.pdf": 9,
		"Studio/Render/Preview.bin": 37, "Archive/Print/Brochure.pdf": 68,
		"Archive/Photos/Aurora.raw": 90, "Archive/Photos/Forest.raw": 75,
		"Archive/Backup/Originals.zip": 230, "Archive/Notes/Brief.pdf": 11,
	} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			return err
		}
		if err := os.Truncate(path, mb*1_000_000); err != nil {
			return err
		}
	}
	return nil
}

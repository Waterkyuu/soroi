package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLocalPath limits the scan to relative file paths in inline links.
func TestLocalPath(t *testing.T) {
	for raw, want := range map[string]string{
		"../guide.md#install": "../guide.md",
		"./a%20b.png?v=1":     "./a b.png",
		"#install":            "",
		"https://go.dev/":     "",
		"//example.org/":      "",
		"/images/logo.png":    "",
		"mailto:a@b.com":      "",
	} {
		if got, err := localPath(raw); err != nil || got != want {
			t.Errorf(
				"localPath(%q) = %q, %v, want %q",
				raw,
				got,
				err,
				want,
			)
		}
	}
}

// TestCheckLinks checks two real files sharing a directory and reports each bad reference in source order.
func TestCheckLinks(t *testing.T) {
	root := t.TempDir()
	write := func(name, contents string) string {
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	write("Guide.md", "# Install")
	write("logo.png", "")
	first := write("README.md", "[Guide](Guide.md#install) ![logo](./logo.png)\n```md\n[x](bad)\n```\n")
	second := write("translation.md", "[Guide](./Guide.md) [Go](https://go.dev)\n")
	var out bytes.Buffer
	if err := run([]string{first, second}, &out); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "Files: 2  Local links: 3  Directory reads: 1  Broken: 0\n" {
		t.Fatalf("unexpected summary: %s", got)
	}

	write("translation.md", "# Translation\n[Guide](guide.md)\n![image](missing.png)\n")
	out.Reset()
	if err := run([]string{first, second}, &out); err == nil {
		t.Fatal("broken links must fail the command")
	}
	want := second + ":2: guide.md: expected Guide.md\n" +
		second + ":3: missing.png: not found\n" +
		"Files: 2  Local links: 4  Directory reads: 1  Broken: 2\n"
	if got := out.String(); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// TestCheckLinksInput fails explicitly when there is no document to scan.
func TestCheckLinksInput(t *testing.T) {
	for _, args := range [][]string{{}, {filepath.Join(t.TempDir(), "missing.md")}} {
		var out bytes.Buffer
		if err := run(args, &out); err == nil || strings.Contains(out.String(), "Broken: 0") {
			t.Fatalf("invalid input %v reported success", args)
		}
	}
}

// TestNestedLinks checks directory spelling and resolves paths from the document's own location.
func TestNestedLinks(t *testing.T) {
	root := t.TempDir()
	docs := filepath.Join(root, "docs")
	if err := os.Mkdir(docs, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(docs, "guide.md")
	content := "[self](../docs/guide.md)\n[typo](../Docs/guide.md)\n[bad](guide.md/)\n`[skip](missing)`\n"
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := run([]string{file}, &out)
	want := file + ":2: ../Docs/guide.md: expected docs\n" +
		file + ":3: guide.md/: guide.md is not a directory\n" +
		"Files: 1  Local links: 3  Directory reads: 2  Broken: 2\n"
	if err == nil || out.String() != want {
		t.Fatalf("unexpected result %v with output %q", err, out.String())
	}
}

package main

import (
	"strings"
	"testing"

	intl "github.com/waterkyuu/go-intl"
)

// TestCatalogsAreComplete validates both JSON catalogs without allowing fallback to hide missing copy.
func TestCatalogsAreComplete(t *testing.T) {
	sources, err := intl.LoadFS(localeFiles, "locales/*.json")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := loadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if len(sources) != 2 {
		t.Fatalf("expected two catalogs, got %d", len(sources))
	}
	reference := sources[0].Messages()
	values := intl.Values{}
	for _, source := range sources {
		messages := source.Messages()
		if len(messages) != len(reference) {
			t.Fatalf("%s has a different number of messages", source.Locale())
		}
		for key, pattern := range messages {
			if _, ok := reference[key]; !ok {
				t.Fatalf("unmatched key %s in %s", key, source.Locale())
			}
			// Every message uses simple named interpolation; supply all declared arguments.
			for _, part := range strings.Split(pattern, "{")[1:] {
				name, _, found := strings.Cut(part, "}")
				if found {
					values[name] = "7"
				}
			}
		}
	}
	for _, source := range sources {
		for key := range reference {
			text, err := catalog.Locale(source.Locale()).Format(key, values)
			if err != nil || text == key || text == "" {
				t.Fatalf("%s %s did not render: %q, %v", source.Locale(), key, text, err)
			}
		}
	}
	for _, preferred := range []string{"", "invalid_!", "zz"} {
		if catalog.Locale(preferred).Tag().String() != "en" {
			t.Fatalf("unsupported preference %q did not fall back to English", preferred)
		}
	}
}

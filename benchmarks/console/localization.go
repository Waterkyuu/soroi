package main

import (
	"embed"
	"fmt"

	intl "github.com/waterkyuu/go-intl"
)

// localeFiles contains read-only JSON messages shipped with the standalone console.
//
//go:embed locales/*.json
var localeFiles embed.FS

// loadCatalog compiles both bundled languages once per dashboard before workload execution.
func loadCatalog() (*intl.Catalog, error) {
	sources, err := intl.LoadFS(localeFiles, "locales/*.json")
	if err != nil {
		return nil, fmt.Errorf("load console translations: %w", err)
	}
	catalog, err := intl.New("en", sources)
	if err != nil {
		return nil, fmt.Errorf("compile console translations: %w", err)
	}
	return catalog, nil
}

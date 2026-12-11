// Command console runs local soroi stress workloads with a terminal performance dashboard.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	tea "charm.land/bubbletea/v2"
)

// main validates allocation limits before starting the terminal or materializing source data.
func main() {
	if err := runCLI(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// runCLI owns signal cancellation and preserves a partial report when a run is interrupted.
func runCLI() error {
	config := defaultSettings()
	flag.IntVar(&config.records, "records", config.records, "materialized source records")
	flag.IntVar(&config.payload, "payload", config.payload, "immutable payload bytes per record")
	flag.IntVar(&config.workers, "workers", config.workers, "concurrent caller loops")
	flag.IntVar(
		&config.capacity,
		"capacity",
		config.capacity,
		"obsolete cache limit retained in JSON for compatibility",
	)
	flag.DurationVar(&config.duration, "phase-duration", config.duration, "measured duration per scenario")
	flag.DurationVar(&config.delay, "backend-delay", config.delay, "simulated cancellable source service time")
	flag.Uint64Var(&config.requests, "requests", 0, "fixed operations per scenario instead of a time limit")
	auto := flag.Bool("auto", false, "run all scenarios and exit after displaying final results")
	headless := flag.Bool("headless", false, "run the same suite without terminal rendering; print JSON")
	reportPath := flag.String("report", "", "write final configuration and per-scenario measurements as JSON")
	flag.Parse()
	if err := config.validate(); err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	var report runReport
	var err error
	if *headless {
		report, err = newEngine(config).run(ctx, -1)
		if outputErr := json.NewEncoder(os.Stdout).Encode(report); outputErr != nil {
			err = fmt.Errorf("print report: %w", outputErr)
		}
	} else {
		report, err = runDashboard(ctx, config, *auto)
	}
	if *reportPath != "" {
		if outputErr := writeReport(*reportPath, report); outputErr != nil {
			err = outputErr
		}
	}
	return err
}

// runDashboard owns the terminal's cancellation lifetime independently of the workload's cache clients.
func runDashboard(ctx context.Context, config settings, auto bool, options ...tea.ProgramOption) (runReport, error) {
	lifetime, cancel := context.WithCancel(ctx)
	defer cancel()
	options = append(options, tea.WithContext(lifetime), tea.WithFPS(15))
	initial, err := newModel(lifetime, newEngine(config), auto)
	if err != nil {
		return runReport{}, err
	}
	final, err := tea.NewProgram(initial, options...).Run()
	if err != nil {
		return runReport{}, fmt.Errorf("run stress console: %w", err)
	}
	result := final.(model)
	if errors.Is(result.err, context.Canceled) {
		return result.report, nil
	}
	return result.report, result.err
}

// writeReport preserves structured numeric evidence without mixing it with the terminal escape stream.
func writeReport(path string, report runReport) error {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return fmt.Errorf("encode workload report: %w", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("write workload report: %w", err)
	}
	return nil
}

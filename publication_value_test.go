package soroi_test

import (
	"sync"
	"testing"
	"time"

	"github.com/Waterkyuu/soroi"
)

// TestWarmOverwriteDoesNotAllocate requires reusable publication for concrete
// values under every policy that permits lock-free reads. It fails when every
// overwrite allocates a fresh snapshot record.
func TestWarmOverwriteDoesNotAllocate(t *testing.T) {
	for _, tc := range []struct {
		// name identifies the policy in the subtest output.
		name string
		// options selects the maintenance checks exercised by overwrites.
		options soroi.Options
	}{
		{name: "default"},
		{name: "MaxAge", options: soroi.Options{MaxAge: time.Hour}},
		{name: "GCTime", options: soroi.Options{GCTime: time.Hour}},
		{name: "MaxAgeAndGCTime", options: soroi.Options{MaxAge: time.Hour, GCTime: time.Hour}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := soroi.NewClient(tc.options)
			t.Cleanup(client.Close)
			if err := soroi.Set(client, "key", 42); err != nil {
				t.Fatal(err)
			}
			value := 42
			allocs := testing.AllocsPerRun(1000, func() {
				value ^= 1
				if err := soroi.Set(client, "key", value); err != nil {
					t.Error(err)
				}
			})
			if allocs != 0 {
				t.Fatalf("warm overwrite allocations = %v, want 0", allocs)
			}
		})
	}
}

// TestWriteOnlyOverwritesRemainReadable checks that skipping publication for
// write-only traffic cannot hide the latest installed value from a later read.
func TestWriteOnlyOverwritesRemainReadable(t *testing.T) {
	for _, tc := range []struct {
		// name identifies the policy in the subtest output.
		name string
		// options selects the maintenance checks exercised after the writes.
		options soroi.Options
	}{
		{name: "default"},
		{name: "MaxAge", options: soroi.Options{MaxAge: time.Hour}},
		{name: "GCTime", options: soroi.Options{GCTime: time.Hour}},
		{name: "MaxAgeAndGCTime", options: soroi.Options{MaxAge: time.Hour, GCTime: time.Hour}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := soroi.NewClient(tc.options)
			t.Cleanup(client.Close)
			if err := soroi.Set(client, "key", 42); err != nil {
				t.Fatal(err)
			}
			if value, ok := client.Get("key"); !ok || value != 42 {
				t.Fatalf("initial read = (%v, %v)", value, ok)
			}
			want := 42
			for range 100 {
				want ^= 1
				if err := soroi.Set(client, "key", want); err != nil {
					t.Fatal(err)
				}
			}
			if value, ok := client.Get("key"); !ok || value != want {
				t.Fatalf("first read after writes = (%v, %v), want %v", value, ok, want)
			}
			if value, ok := client.Get("key"); !ok || value != want {
				t.Fatalf("second read after writes = (%v, %v), want %v", value, ok, want)
			}
		})
	}
}

// TestConcreteOverwritesReturnCompleteValues checks that readers never observe
// a partially replaced result while writers overwrite the same key.
func TestConcreteOverwritesReturnCompleteValues(t *testing.T) {
	client := soroi.NewClient(soroi.Options{})
	t.Cleanup(client.Close)
	if err := soroi.Set(client, "hot", 42); err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	start := make(chan struct{})
	for worker := 0; worker < 8; worker++ {
		group.Add(1)
		go func(worker int) {
			defer group.Done()
			<-start
			for index := 0; index < 1000; index++ {
				if worker == 0 {
					value := 42 + index&1
					if err := soroi.Set(client, "hot", value); err != nil {
						t.Error(err)
						return
					}
				}
				value, ok := client.Get("hot")
				if !ok || (value != 42 && value != 43) {
					t.Errorf("concurrent value = (%v, %v)", value, ok)
					return
				}
			}
		}(worker)
	}
	close(start)
	group.Wait()
}

// TestInterfaceAndTypedNilValues checks the fallback result shapes that cannot
// use a single concrete atomic value.
func TestInterfaceAndTypedNilValues(t *testing.T) {
	client := soroi.NewClient(soroi.Options{})
	t.Cleanup(client.Close)
	if err := soroi.Set[any](client, "interface", 42); err != nil {
		t.Fatal(err)
	}
	if err := soroi.Set[any](client, "interface", "value"); err != nil {
		t.Fatal(err)
	}
	if value, ok := client.Get("interface"); !ok || value != "value" {
		t.Fatalf("interface value = (%v, %v)", value, ok)
	}
	if err := soroi.Set[any](client, "nil-interface", nil); err != nil {
		t.Fatal(err)
	}
	if value, ok := client.Get("nil-interface"); !ok || value != nil {
		t.Fatalf("nil interface = (%v, %v)", value, ok)
	}
	if err := soroi.Set[*int](client, "nil-pointer", nil); err != nil {
		t.Fatal(err)
	}
	if value, ok := soroi.Get[*int](client, "nil-pointer"); !ok || value != nil {
		t.Fatalf("typed nil = (%v, %v)", value, ok)
	}
}

// TestRebindAndClear checks that lifecycle transitions do not expose an old binding.
func TestRebindAndClear(t *testing.T) {
	client := soroi.NewClient(soroi.Options{})
	if err := soroi.Set(client, "key", 42); err != nil {
		t.Fatal(err)
	}
	if err := client.Remove("key"); err != nil {
		t.Fatal(err)
	}
	if err := soroi.Set(client, "key", "value"); err != nil {
		t.Fatal(err)
	}
	if value, ok := client.Get("key"); !ok || value != "value" {
		t.Fatalf("rebound value = (%v, %v)", value, ok)
	}
	client.Clear()
	if value, ok := client.Get("key"); ok || value != nil {
		t.Fatalf("cleared value = (%v, %v)", value, ok)
	}
	if err := soroi.Set(client, "key", 43); err != nil {
		t.Fatal(err)
	}
	client.Close()
	if value, ok := client.Get("key"); ok || value != nil {
		t.Fatalf("closed value = (%v, %v)", value, ok)
	}
}

package soroi_test

import (
	"fmt"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Waterkyuu/soroi"
)

// BenchmarkCacheBaseline measures warm public reads, overwrites and mixed traffic across cache policies.
func BenchmarkCacheBaseline(b *testing.B) {
	policies := []struct {
		// name preserves the policy label used in historical measurements.
		name string
		// options enables one policy without changing the default clock or other policies.
		options soroi.Options
	}{
		{name: "Default", options: soroi.Options{}},
		{name: "MaxAge", options: soroi.Options{MaxAge: time.Hour}},
		{name: "GCTime", options: soroi.Options{GCTime: time.Hour}},
		{name: "MaxEntries", options: soroi.Options{MaxEntries: 1024}},
	}
	for _, operation := range []string{"Get", "Set", "Mixed"} {
		for _, keys := range []int{1, 1024} {
			for _, policy := range policies {
				name := fmt.Sprintf("%s/Keys=%d/%s", operation, keys, policy.name)
				b.Run(name, func(b *testing.B) {
					measureCacheBaseline(b, operation, keys, policy.options)
				})
			}
		}
	}
}

// measureCacheBaseline gives each worker a stripe of prepared keys or the same shared hot key.
func measureCacheBaseline(b *testing.B, operation string, keyCount int, options soroi.Options) {
	client := soroi.NewClient(options)
	b.Cleanup(client.Close)
	values := [2]int{42, 43}
	workers := runtime.GOMAXPROCS(0)
	stripes := make([][]any, workers)
	keys := make([]any, keyCount)
	for i := range keys {
		keys[i] = fmt.Sprintf("user:%d", i)
		if err := soroi.Set(client, keys[i], values[0]); err != nil {
			b.Fatal(err)
		}
		if value, ok := client.Get(keys[i]); !ok || value != values[0] {
			b.Fatalf("warmup failed for %v", keys[i])
		}
		stripes[i%workers] = append(stripes[i%workers], keys[i])
	}
	if keyCount == 1 {
		for i := range stripes {
			stripes[i] = keys
		}
	}
	var next atomic.Int64
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		stripe := stripes[next.Add(1)-1]
		index := 0
		if operation == "Get" {
			for pb.Next() {
				if value, ok := client.Get(stripe[index]); !ok || value != values[0] {
					b.Errorf("read failed for %v", stripe[index])
					return
				}
				index++
				if index == len(stripe) {
					index = 0
				}
			}
			return
		}
		generation := 1
		if operation == "Mixed" {
			write := true
			for pb.Next() {
				if write {
					if err := soroi.Set(client, stripe[index], values[generation]); err != nil {
						b.Error(err)
						return
					}
					write = false
					continue
				}
				// Shared-key writers can replace our value before this read; either prepared value is valid.
				value, ok := client.Get(stripe[index])
				if !ok || (value != values[0] && value != values[1]) {
					b.Errorf("mixed read failed for %v: %v", stripe[index], value)
					return
				}
				write = true
				index++
				if index == len(stripe) {
					index = 0
					generation ^= 1
				}
			}
			return
		}
		for pb.Next() {
			if err := soroi.Set(client, stripe[index], values[generation]); err != nil {
				b.Error(err)
				return
			}
			index++
			if index == len(stripe) {
				index = 0
				generation ^= 1
			}
		}
	})
	b.StopTimer()
	for _, key := range keys {
		if value, ok := client.Get(key); !ok || (value != values[0] && value != values[1]) {
			b.Fatalf("unexpected stored value for %v: %v", key, value)
		}
	}
}

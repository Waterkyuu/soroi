package soroi_test

import (
	"fmt"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Waterkyuu/soroi"
)

// BenchmarkCapacityChurn measures writes cycling 256 prepared keys through a strict 128-entry LRU.
// Each operation is one Set; concurrent stripes can retain keys for different numbers of writes.
func BenchmarkCapacityChurn(b *testing.B) {
	policies := []struct {
		// name identifies the retention work accompanying capacity enforcement.
		name string
		// options keeps capacity fixed while enabling age or idle retention independently.
		options soroi.Options
	}{
		{name: "CapacityOnly", options: soroi.Options{MaxEntries: 128}},
		{name: "MaxAge", options: soroi.Options{MaxEntries: 128, MaxAge: time.Hour}},
		{name: "GCTime", options: soroi.Options{MaxEntries: 128, GCTime: time.Hour}},
		{
			name:    "MaxAgeGCTime",
			options: soroi.Options{MaxEntries: 128, MaxAge: time.Hour, GCTime: time.Hour},
		},
	}
	for _, policy := range policies {
		b.Run(policy.name, func(b *testing.B) {
			client := soroi.NewClient(policy.options)
			b.Cleanup(client.Close)
			keys := make([]any, 256)
			for i := range keys {
				keys[i] = fmt.Sprintf("churn:%d", i)
				if i < policy.options.MaxEntries {
					if err := soroi.Set(client, keys[i], 42); err != nil {
						b.Fatal(err)
					}
				}
			}
			workers := runtime.GOMAXPROCS(0)
			var next atomic.Int64
			b.ReportAllocs()
			b.ResetTimer()
			b.RunParallel(func(pb *testing.PB) {
				index := (policy.options.MaxEntries + int(next.Add(1)-1)) % len(keys)
				for pb.Next() {
					if err := soroi.Set(client, keys[index], 42); err != nil {
						b.Error(err)
						return
					}
					index = (index + workers) % len(keys)
				}
			})
			b.StopTimer()
			if stats := client.Stats(); stats.CacheEntries != 128 || stats.LRUEvictions == 0 {
				b.Fatalf("capacity churn did not enforce the limit: %+v", stats)
			}
		})
	}
}

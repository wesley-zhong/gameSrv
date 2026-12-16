package utils

import (
	"sync"
	"testing"
)

// 测试并发生成GUID不重复
func TestGenGUIDConcurrentUnique(t *testing.T) {
	const n = 64
	const per = 200

	var wg sync.WaitGroup
	results := make([][]string, n)
	for i := 0; i < n; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			local := make([]string, 0, per)
			for j := 0; j < per; j++ {
				local = append(local, GenGUID())
			}
			results[i] = local
		}()
	}
	wg.Wait()

	seen := make(map[string]struct{}, n*per)
	for _, list := range results {
		for _, id := range list {
			if len(id) != 32 {
				t.Fatalf("GUID length should be 32, got %d (%s)", len(id), id)
			}
			if _, dup := seen[id]; dup {
				t.Fatalf("duplicate GUID generated: %s", id)
			}
			seen[id] = struct{}{}
		}
	}
	if len(seen) != n*per {
		t.Fatalf("expected %d unique guids, got %d", n*per, len(seen))
	}
}

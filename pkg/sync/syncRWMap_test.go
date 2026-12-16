package sync

import (
	"sync"
	"testing"
)

// 测试CompareAndDelete: 值相等时删除
func TestCompareAndDeleteMatch(t *testing.T) {
	m := NewSyncRWMap[int64, *testVal]()
	v := &testVal{n: 1}
	m.Store(1, v)

	if !CompareAndDelete(m, 1, v) {
		t.Fatalf("expected CompareAndDelete to succeed with identical pointer")
	}
	if _, ok := m.Load(1); ok {
		t.Fatalf("key should be deleted")
	}
}

// 测试CompareAndDelete: 值不相等时不删除
func TestCompareAndDeleteMismatch(t *testing.T) {
	m := NewSyncRWMap[int64, *testVal]()
	v := &testVal{n: 1}
	other := &testVal{n: 2}
	m.Store(1, v)

	if CompareAndDelete(m, 1, other) {
		t.Fatalf("CompareAndDelete must fail when current value differs")
	}
	if _, ok := m.Load(1); !ok {
		t.Fatalf("key must remain when CompareAndDelete fails")
	}
}

// 测试CompareAndDelete: key不存在时返回false
func TestCompareAndDeleteMissingKey(t *testing.T) {
	m := NewSyncRWMap[int64, *testVal]()
	if CompareAndDelete(m, 99, &testVal{}) {
		t.Fatalf("CompareAndDelete must fail for missing key")
	}
}

// 并发CompareAndDelete只有一个成功
func TestCompareAndDeleteConcurrent(t *testing.T) {
	m := NewSyncRWMap[int64, *testVal]()
	v := &testVal{n: 1}
	m.Store(1, v)

	var success atomicCounter
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if CompareAndDelete(m, 1, v) {
				success.Add()
			}
		}()
	}
	wg.Wait()
	if success.Get() != 1 {
		t.Fatalf("exactly one CompareAndDelete should succeed, got %d", success.Get())
	}
}

type testVal struct {
	n int
}

type atomicCounter struct {
	mu sync.Mutex
	n  int
}

func (c *atomicCounter) Add() {
	c.mu.Lock()
	c.n++
	c.mu.Unlock()
}

func (c *atomicCounter) Get() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.n
}

package gopool

import (
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// 测试worker在任务panic后依然存活,后续任务能继续执行
func TestWorkerSurvivesPanic(t *testing.T) {
	w := newWorker(8)
	go w.Start()

	var executed atomic.Int32
	w.AsyExecute(func() {
		panic("boom")
	})
	w.AsyExecute(func() {
		executed.Add(1)
	})

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if executed.Load() == 1 {
			break
		}
		runtime.Gosched()
	}
	if executed.Load() != 1 {
		t.Fatalf("worker died after panic, subsequent task never executed")
	}
	if w.TaskCount() != 0 {
		t.Fatalf("taskCount should be 0 after tasks finished, got %d", w.TaskCount())
	}
}

// 测试同一hashCode始终路由到同一worker
func TestPoolHashStability(t *testing.T) {
	pool := StartNewWorkerPool(4, 64)
	a := pool.HashWorker(100)
	b := pool.HashWorker(100)
	if a != b {
		t.Fatalf("same hashCode should map to the same worker")
	}
	if pool.HashWorker(0) == pool.HashWorker(1) {
		//极小概率哈希冲突(取模相同),workerCount=4时0和1必然不同
		t.Fatalf("different hashCode should map to different workers")
	}
}

// 测试任务能被worker执行
func TestPoolSubmitTask(t *testing.T) {
	pool := StartNewWorkerPool(2, 64)
	var wg sync.WaitGroup
	wg.Add(10)
	for i := 0; i < 10; i++ {
		i := i
		pool.SubmitTask(int64(i), func() {
			defer wg.Done()
			_ = i
		})
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatalf("submitted tasks were not executed")
	}
}

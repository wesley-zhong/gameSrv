package timer

import (
	"sync"
	"testing"
	"time"
)

// 测试时间轮能触发任务
func TestWheelFiresTask(t *testing.T) {
	sw := NewShardedWheelTimer(time.Millisecond, 64)
	sw.Start()
	defer sw.Stop()

	fired := make(chan struct{})
	sw.AddTask(1, 20*time.Millisecond, func() {
		close(fired)
	})

	select {
	case <-fired:
	case <-time.After(2 * time.Second):
		t.Fatalf("timer task did not fire")
	}
}

// 测试RemoveTask能取消尚未触发的任务
func TestWheelRemoveTask(t *testing.T) {
	sw := NewShardedWheelTimer(time.Millisecond, 64)
	sw.Start()
	defer sw.Stop()

	var fired sync.Map
	sw.AddTask(7, 500*time.Millisecond, func() {
		fired.Store("done", true)
	})

	//RemoveTask遍历槽位查找,任务刚加入时位于某个槽位
	time.Sleep(10 * time.Millisecond)
	removed := sw.RemoveTask(7)
	if !removed {
		t.Fatalf("expected RemoveTask to find key=7")
	}

	time.Sleep(600 * time.Millisecond)
	if _, ok := fired.Load("done"); ok {
		t.Fatalf("task should not fire after being removed")
	}
}

// 测试任务panic不会打崩时间轮,后续任务继续执行
func TestWheelSurvivesPanic(t *testing.T) {
	sw := NewShardedWheelTimer(time.Millisecond, 64)
	sw.Start()
	defer sw.Stop()

	sw.AddTask(1, 10*time.Millisecond, func() {
		panic("boom")
	})
	fired := make(chan struct{})
	sw.AddTask(2, 60*time.Millisecond, func() {
		close(fired)
	})

	select {
	case <-fired:
	case <-time.After(2 * time.Second):
		t.Fatalf("wheel died after job panic, later task never fired")
	}
}

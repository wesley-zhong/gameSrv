package gopool

import (
	"gameSrv/pkg/log"
	"runtime/debug"
	"sync/atomic"
)

type Worker struct {
	taskChan  chan func()
	taskCount atomic.Int64
}

func newWorker(taskCount int) *Worker {
	return &Worker{
		taskChan: make(chan func(), taskCount),
	}
}

func (w *Worker) AsyExecute(task func()) {
	w.taskCount.Add(1)
	w.taskChan <- task
}

func (w *Worker) Start() {
	for task := range w.taskChan {
		w.runTask(task)
	}
}

// runTask executes a task with panic recovery so a single bad task
// can never kill the worker goroutine (which would strand every task queued after it).
func (w *Worker) runTask(task func()) {
	defer w.taskCount.Add(-1)
	defer func() {
		if r := recover(); r != nil {
			log.Errorf("gopool worker panic recovered: err=%v, stack=%s", r, string(debug.Stack()))
		}
	}()
	task()
}

func (w *Worker) TaskCount() int64 {
	return w.taskCount.Load()
}

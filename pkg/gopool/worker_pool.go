package gopool

type WorkerPool struct {
	workerCount   int
	workerQueSize int
	workers       []*Worker
}

func StartNewWorkerPool(workerCount int, workQueSize int) *WorkerPool {
	pool := &WorkerPool{
		workerCount:   workerCount,
		workerQueSize: workQueSize,
		workers:       make([]*Worker, workerCount),
	}
	for i := 0; i < workerCount; i++ {
		pool.workers[i] = newWorker(workQueSize)
		go pool.workers[i].Start()
	}
	return pool
}

func (pool *WorkerPool) SubmitTask(hashCode int64, task func()) error {
	index := int(hashCode&0x7FFFFFFF) % pool.workerCount
	pool.workers[index].AsyExecute(task)
	return nil
}

// SubmitBatchTask 提交带批次结束标记的任务,语义类似Disruptor的endOfBatch:
// endOfBatch为true表示该worker队列已排空(当前任务是本批次最后一条),
// 批量写等场景可借此在空闲时统一刷写缓冲
func (pool *WorkerPool) SubmitBatchTask(hashCode int64, task func(endOfBatch bool)) error {
	worker := pool.HashWorker(hashCode)
	worker.AsyExecute(func() {
		//taskCount在任务执行完毕后才递减,<=1说明除当前任务外队列已空
		task(worker.TaskCount() <= 1)
	})
	return nil
}

func (pool *WorkerPool) HashWorker(hashCode int64) *Worker {
	size := len(pool.workers)
	return pool.workers[int(hashCode&0x7FFFFFFF)%size]
}

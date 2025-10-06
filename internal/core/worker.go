package core

import (
	"redisgo/internal/constant"
	"redisgo/internal/data_structure"
	"sync/atomic"
	"time"
)

type Task struct {
	/*
	 * ReplyChan: Channel to send the result back to the client's handler
	 */
	Command   *Command
	ReplyChan chan []byte
}

type Worker struct {
	/*
	 * TaskChan: Receives tasks from the I/O handler
	 */
	id           int
	dictStore    *data_structure.Dict
	setStore     map[string]*data_structure.SimpleSet
	zsetStore    map[string]*data_structure.ZSet
	cmsStore     map[string]*data_structure.CMS
	bloomStore   map[string]*data_structure.Bloom
	TaskChan     chan *Task
	WorkerStatus int32
}

func NewWorker(id int, bufferSize int) *Worker {
	return &Worker{
		id:         id,
		dictStore:  data_structure.CreateDict(),
		setStore:   make(map[string]*data_structure.SimpleSet),
		zsetStore:  make(map[string]*data_structure.ZSet),
		cmsStore:   make(map[string]*data_structure.CMS),
		bloomStore: make(map[string]*data_structure.Bloom),
		TaskChan:   make(chan *Task, bufferSize),
	}
}

func (w *Worker) Run() {
	lastActiveExpireExecTime := time.Now()
	for atomic.LoadInt32(&w.WorkerStatus) != constant.ServerStatusShuttingDown {
		/*
		 * Periodically run active expire cycle to delete expired keys
		 */
		if time.Now().After(lastActiveExpireExecTime.Add(ActiveExpireFrequency)) {
			if !atomic.CompareAndSwapInt32(&w.WorkerStatus, constant.ServerStatusIdle, constant.ServerStatusBusy) {
				if w.WorkerStatus == constant.ServerStatusShuttingDown {
					return
				}
			}
			w.ActiveDeleteExpiredKeys()
			atomic.SwapInt32(&w.WorkerStatus, constant.ServerStatusIdle)
			lastActiveExpireExecTime = time.Now()
		}

		if !atomic.CompareAndSwapInt32(&w.WorkerStatus, constant.ServerStatusIdle, constant.ServerStatusBusy) {
			if w.WorkerStatus == constant.ServerStatusShuttingDown {
				return
			}
		}

		for task := range w.TaskChan {
			w.ExecuteAndResponse(task)
		}

		atomic.SwapInt32(&w.WorkerStatus, constant.ServerStatusIdle)
	}
}

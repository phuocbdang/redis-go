package server

import (
	"context"
	"log"
	"math/rand"
	"net"
	"os"
	"redisgo/internal/config"
	"redisgo/internal/constant"
	"redisgo/internal/core"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"

	"github.com/spaolacci/murmur3"
	"golang.org/x/sys/unix"
)

type Server struct {
	/*
	 * nextIOHandler: index of the next I/O handler to receive a new connection,
	 * for round-robin assignment of new connection to I/O handlers
	 */
	workers       []*core.Worker
	ioHandlers    []*IOHandler
	numWorkers    int
	numIOHandlers int
	nextIOHandler int
}

func NewServer() *Server {
	numCores := runtime.NumCPU()
	numIOHandlers := numCores / 2
	numWorkers := numCores / 2
	log.Printf("Initializing server with %d workers and %d io handler\n", numWorkers, numIOHandlers)

	s := &Server{
		workers:       make([]*core.Worker, numWorkers),
		ioHandlers:    make([]*IOHandler, numIOHandlers),
		numWorkers:    numWorkers,
		numIOHandlers: numIOHandlers,
	}

	for i := 0; i < numWorkers; i++ {
		s.workers[i] = core.NewWorker(i, 1024)
		go s.workers[i].Run()
	}

	for i := 0; i < numIOHandlers; i++ {
		handler, err := NewIOHandler(i, s)
		if err != nil {
			log.Fatalf("Failed to create I/O handler %d: %v", i, err)
		}
		s.ioHandlers[i] = handler
	}
	return s
}

func (s *Server) getPartitionID(key string) int {
	hasher := murmur3.New32()
	hasher.Write([]byte(key))
	return int(hasher.Sum32()) % s.numWorkers
}

func (s *Server) dispatch(task *core.Task) {
	var key string
	var workerID int
	if len(task.Command.Args) > 0 {
		key = task.Command.Args[0]
		workerID = s.getPartitionID(key)
	} else {
		workerID = rand.Intn(s.numWorkers)
	}
	s.workers[workerID].TaskChan <- task
}

func createReusablePortListener(network, addr string) (net.Listener, error) {
	lc := net.ListenConfig{
		Control: func(network, address string, c syscall.RawConn) error {
			var err error
			c.Control(func(fd uintptr) {
				err = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_REUSEPORT, 1)
			})
			return err
		}}
	return lc.Listen(context.Background(), network, addr)
}

func (s *Server) StartMultiListeners(wg *sync.WaitGroup) {
	defer wg.Done()
	for _, handler := range s.ioHandlers {
		go handler.Run()
	}

	for i := 0; i < config.ListenerNumber; i++ {
		go func() {
			listener, err := createReusablePortListener(config.Protocol, config.Port)
			log.Printf("Listener %d started listening on %s", i, config.Port)
			if err != nil {
				log.Fatal(err)
			}
			defer listener.Close()
			for {
				conn, err := listener.Accept()
				if err != nil {
					log.Printf("Failed to accept connection: %v", err)
					continue
				}

				handler := s.ioHandlers[s.nextIOHandler%s.numIOHandlers]
				s.nextIOHandler = (s.nextIOHandler + 1) % s.numIOHandlers

				if err := handler.AddConn(conn); err != nil {
					log.Printf("Failed to add connection to I/O handler %d: %v", handler.id, err)
					conn.Close()
				}
			}
		}()
	}
}

func (s *Server) WaitForSignal(wg *sync.WaitGroup, signals chan os.Signal) {
	defer wg.Done()
	/*
	 * Wait for signal in channel, it not available then wait
	 */
	<-signals
	for {
		for _, worker := range s.workers {
			atomic.CompareAndSwapInt32(&worker.WorkerStatus, constant.ServerStatusIdle, constant.ServerStatusShuttingDown)
		}

		counter := 0
		for _, worker := range s.workers {
			if atomic.LoadInt32(&worker.WorkerStatus) == constant.ServerStatusShuttingDown {
				counter++
			}
		}

		if counter == s.numWorkers {
			log.Println("All workers have shut down, exiting now")
			os.Exit(0)
		}
	}
}

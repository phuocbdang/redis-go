package main

import (
	"os"
	"os/signal"
	"redisgo/internal/server"
	"sync"
	"syscall"
)

func main() {
	var signals = make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT)
	var wg sync.WaitGroup
	wg.Add(2)

	s := server.NewServer()
	go s.StartMultiListeners(&wg)
	go s.WaitForSignal(&wg, signals)
	wg.Wait()
}

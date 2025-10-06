package server

import (
	"io"
	"log"
	"net"
	"os"
	"redisgo/internal/config"
	"redisgo/internal/constant"
	"redisgo/internal/core"
	"redisgo/internal/core/io_multiplexing"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

var serverStatus int32 = constant.ServerStatusIdle

func readCommand(fd int) (*core.Command, error) {
	buf := make([]byte, 512)
	n, err := syscall.Read(fd, buf)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, io.EOF
	}
	return core.ParseCmd(buf)
}

func RunIOMultiplexingServer(wg *sync.WaitGroup) {
	defer wg.Done()
	log.Println("Starting an I/O Multiplexing TCP server on", config.Port)
	listener, err := net.Listen(config.Protocol, config.Port)
	if err != nil {
		log.Fatal(err)
	}
	defer listener.Close()
	/*
	 * Get the file descriptor from the listener
	 */
	tcpListener, ok := listener.(*net.TCPListener)
	if !ok {
		log.Fatal("Listener is not a TCPListener")
	}
	listenerFile, err := tcpListener.File()
	if err != nil {
		log.Fatal(err)
	}
	defer listenerFile.Close()

	serverFd := int(listenerFile.Fd())
	/*
	 * Create an I/O Multiplexing instance (epoll in Linux, kqueue in MacOS)
	 */
	ioMultiplexer, err := io_multiplexing.CreateIOMultiplexer()
	if err != nil {
		log.Fatal(err)
	}
	defer ioMultiplexer.Close()
	/*
	 * Monitor "read" events on the Server Fd
	 */
	if err = ioMultiplexer.Monitor(io_multiplexing.Event{
		Fd: serverFd,
		Op: io_multiplexing.OpRead,
	}); err != nil {
		log.Fatal(err)
	}

	lastActiveExpireExecTime := time.Now()
	for atomic.LoadInt32(&serverStatus) != constant.ServerStatusShuttingDown {
		/*
		 * Periodically run active expire cycle to delete expired keys
		 */
		if time.Now().After(lastActiveExpireExecTime.Add(core.ActiveExpireFrequency)) {
			if !atomic.CompareAndSwapInt32(&serverStatus, constant.ServerStatusIdle, constant.ServerStatusBusy) {
				if serverStatus == constant.ServerStatusShuttingDown {
					return
				}
			}
			core.ActiveDeleteExpiredKeys()
			atomic.SwapInt32(&serverStatus, constant.ServerStatusIdle)
			lastActiveExpireExecTime = time.Now()
		}
		/*
		 * Wait for file descriptors in the monitoring list to be ready for I/O
		 * This is a blocking call
		 */
		events, err := ioMultiplexer.Wait()
		if err != nil {
			continue
		}

		if !atomic.CompareAndSwapInt32(&serverStatus, constant.ServerStatusIdle, constant.ServerStatusBusy) {
			if serverStatus == constant.ServerStatusShuttingDown {
				return
			}
		}

		for _, event := range events {
			if event.Fd == serverFd {
				log.Print("New client is trying to connect")
				connFd, _, err := syscall.Accept(serverFd)
				if err != nil {
					log.Println("Err: ", err)
					continue
				}

				log.Println("Setting up a new connection", connFd)
				if err = ioMultiplexer.Monitor(io_multiplexing.Event{
					Fd: connFd,
					Op: io_multiplexing.OpRead,
				}); err != nil {
					log.Fatal("Err: ", err)
				}
			} else {
				cmd, err := readCommand(event.Fd)
				if err != nil {
					if err == io.EOF || err == syscall.ECONNRESET {
						log.Println("Client disconnected", event.Fd)
						_ = syscall.Close(event.Fd)
						continue
					}
					log.Println("Read command error: ", err)
					continue
				}
				if err = core.ExecuteAndResponse(cmd, event.Fd); err != nil {
					log.Println("Error execute and response:", err)
				}
			}
		}

		atomic.SwapInt32(&serverStatus, constant.ServerStatusIdle)
	}
}

func WaitForSignal(wg *sync.WaitGroup, signals chan os.Signal) {
	defer wg.Done()
	/*
	 * Wait for signal in channel, it not available then wait
	 */
	<-signals
	for {
		if atomic.CompareAndSwapInt32(&serverStatus, constant.ServerStatusIdle, constant.ServerStatusShuttingDown) {
			log.Println("Shutting down gracefully")
			os.Exit(0)
		}
	}
}

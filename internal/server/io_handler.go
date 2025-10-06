package server

import (
	"io"
	"log"
	"net"
	"redisgo/internal/core"
	"redisgo/internal/core/io_multiplexing"
	"sync"
	"syscall"
)

type IOHandler struct {
	/*
	 * conns: map from fd -> connection
	 */
	id            int
	ioMultiplexer io_multiplexing.IOMultiplexer
	mu            sync.Mutex
	server        *Server
	conns         map[int]net.Conn
}

func NewIOHandler(id int, server *Server) (*IOHandler, error) {
	ioMultiplexer, err := io_multiplexing.CreateIOMultiplexer()
	if err != nil {
		return nil, err
	}
	return &IOHandler{
		id:            id,
		ioMultiplexer: ioMultiplexer,
		server:        server,
		conns:         make(map[int]net.Conn),
	}, err
}

func (h *IOHandler) AddConn(conn net.Conn) error {
	/*
	 * Add connection to the handler's epoll monitoring list
	 */
	h.mu.Lock()
	defer h.mu.Unlock()
	tcpConn := conn.(*net.TCPConn)
	rawConn, err := tcpConn.SyscallConn()
	if err != nil {
		return err
	}

	/*
	 * Get the fd from connection and add it to the monitoring list
	 * for read operation
	 */
	var connFd int
	err = rawConn.Control(func(fd uintptr) {
		connFd = int(fd)
		log.Printf("I/O Handler %d is monitoring fd %d", h.id, connFd)
		/*
		 * Store the connection object so it's not garbage collected
		 */
		h.conns[connFd] = conn
		/*
		 * Add to epoll
		 */
		h.ioMultiplexer.Monitor(io_multiplexing.Event{
			Fd: connFd,
			Op: io_multiplexing.OpRead,
		})
	})

	return err
}

func (h *IOHandler) closeConn(fd int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if conn, ok := h.conns[fd]; ok {
		conn.Close()
		delete(h.conns, fd)
	}
}

func readCommandConn(conn net.Conn) (*core.Command, error) {
	buf := make([]byte, 512)
	n, err := conn.Read(buf)
	if err != nil {
		return nil, err // properly handle io.EOF
	}
	return core.ParseCmd(buf[:n])
}

func (h *IOHandler) Run() {
	log.Printf("I/O Handler %d started", h.id)
	for {
		/*
		 * Wait for data from any of the fd in the monitoring list
		 */
		events, err := h.ioMultiplexer.Wait()
		if err != nil {
			continue
		}
		for _, event := range events {
			connFd := event.Fd
			h.mu.Lock()
			conn, ok := h.conns[connFd]
			h.mu.Unlock()
			/*
			 * Connection might have been closed by a concurrent write error
			 */
			if !ok {
				continue
			}
			cmd, err := readCommandConn(conn)
			if err != nil {
				if err == io.EOF || err == syscall.ECONNRESET {
					log.Printf("Connection closed on fd %d", connFd)
				} else {
					log.Printf("Read error on fd %d: %v", connFd, err)
				}
				h.closeConn(connFd)
				continue
			}
			replyChan := make(chan []byte, 1)
			task := &core.Task{
				Command:   cmd,
				ReplyChan: replyChan,
			}
			h.server.dispatch(task)
			res := <-replyChan
			if _, err := conn.Write(res); err != nil {
				log.Printf("Write error on fd %d: %v", connFd, err)
				h.closeConn(connFd)
			}
		}
	}
}

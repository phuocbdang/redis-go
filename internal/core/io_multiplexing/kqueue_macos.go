//go:build darwin

package io_multiplexing

import (
	"redisgo/internal/config"
	"syscall"
)

type KQueue struct {
	fd            int
	kqEvents      []syscall.Kevent_t
	genericEvents []Event
}

func CreateIOMultiplexer() (*KQueue, error) {
	epollFd, err := syscall.Kqueue()
	if err != nil {
		return nil, err
	}
	return &KQueue{
		fd:            epollFd,
		kqEvents:      make([]syscall.Kevent_t, config.MaxConnection),
		genericEvents: make([]Event, config.MaxConnection),
	}, nil
}

func (kq *KQueue) Monitor(event Event) error {
	/*
	 * Register the file descriptor with the epoll instance to monitor for events.
	 */
	kqEvent := event.toNative(syscall.EV_ADD)
	_, err := syscall.Kevent(kq.fd, []syscall.Kevent_t{kqEvent}, nil, nil)
	return err
}

func (kq *KQueue) Wait() ([]Event, error) {
	n, err := syscall.Kevent(kq.fd, nil, kq.kqEvents, nil)
	if err != nil {
		return nil, err
	}
	for i := range n {
		kq.genericEvents[i] = createEvent(kq.kqEvents[i])
	}
	return kq.genericEvents[:n], nil
}

func (kq *KQueue) Close() error {
	return syscall.Close(kq.fd)
}

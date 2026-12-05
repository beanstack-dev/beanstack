package main

import (
	"beanstack/internal/shared/logging"
	"errors"
	"io"
	"net"
	"os"
	"sync"
	"time"
)

type proxy struct {
	tcpListener  net.Listener
	timeout      time.Duration
	terminalConn io.ReadWriteCloser

	currentConn net.Conn

	wg sync.WaitGroup

	lastClose                  *time.Time
	mu                         sync.Mutex
	connectionShutdownComplete chan struct{}
}

func newProxy(tcpListener net.Listener, timeout time.Duration, terminalConn io.ReadWriteCloser) *proxy {
	now := time.Now()

	return &proxy{
		lastClose:    &now,
		tcpListener:  tcpListener,
		timeout:      timeout,
		terminalConn: terminalConn,
	}
}

func (p *proxy) start() {
	p.wg.Add(2)

	go p.run()
	go p.timeoutWatcher()
}

func (p *proxy) wait() {
	p.wg.Wait()
}

func (p *proxy) run() {
	defer p.wg.Done()

	for {
		conn, err := p.tcpListener.Accept()
		if err != nil {
			logging.Logger.Errorf("waiting for connection: %v", err)

			if errors.Is(err, net.ErrClosed) {
				os.Exit(1)
			}

			// retry if the listener is still open
			continue
		}

		hadExistingConn := false

		p.mu.Lock()
		if p.currentConn != nil {
			_ = p.currentConn.Close()
			hadExistingConn = true
		}

		p.currentConn = conn
		p.mu.Unlock()

		if hadExistingConn {
			<-p.connectionShutdownComplete
		}

		p.mu.Lock()
		p.lastClose = nil // we have a new connection
		p.connectionShutdownComplete = make(chan struct{})
		p.mu.Unlock()

		go p.handleConnection(conn)
	}
}

func (p *proxy) timeoutWatcher() {
	defer p.wg.Done()

	if p.timeout <= 0 {
		return
	}

	ticker := time.NewTicker(p.timeout)

	for {
		<-ticker.C
		p.mu.Lock()
		if p.lastClose != nil && p.lastClose.Add(p.timeout).Before(time.Now()) {
			logging.Logger.Infof("no connection within timeout, shutting down")
			os.Exit(0)
		}

		p.mu.Unlock()
	}
}

func (p *proxy) handleConnection(c net.Conn) {
	//goland:noinspection GoUnhandledErrorResult
	logging.Logger.Infof("proxying client %s to terminal", c.RemoteAddr())

	// Bidirectional copy
	result := make(chan error)

	go func() {
		_, err := io.Copy(p.terminalConn, c)
		if err != nil {
			logging.Logger.Infof("failed to copy from client to terminal: %s", err)
		} else {
			logging.Logger.Infof("Copy(p.terminalConn, c) stopped without error")
		}

		result <- err
	}()
	go func() {
		_, err := io.Copy(c, p.terminalConn)
		if err != nil {
			logging.Logger.Infof("failed to copy from terminal to client: %s", err)

			result <- err
		} else {
			logging.Logger.Infof("Copy(c, p.terminalConn) stopped without error")

			result <- io.EOF
		}
	}()

	err := <-result

	logging.Logger.With("error", err).Infof("client %s disconnected", c.RemoteAddr())

	if err == io.EOF {
		logging.Logger.Errorf("terminal connection is broken")
		os.Exit(2)
	}

	_ = c.Close()

	now := time.Now()

	p.mu.Lock()
	p.lastClose = &now
	close(p.connectionShutdownComplete)
	p.mu.Unlock()
}

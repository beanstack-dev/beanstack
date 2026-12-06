package console

import (
	"beanstack/internal/shared/logging"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync/atomic"

	"golang.org/x/term"
)

var escapeChars = map[string]byte{}

func init() {
	escapeChars["@"] = 0x0
	escapeChars["/"] = 0x1C
	escapeChars["]"] = 0x1D
	escapeChars["^"] = 0x1E
	escapeChars["_"] = 0x1F

	for i := 'A'; i <= 'Z'; i++ {
		escapeChars[fmt.Sprintf("%c", i)] = byte(i - 'A' + 1)
	}
}

var errRestartRequested = errors.New("restart requested")

type Console interface {
	Run(ctx context.Context) error
}

type simpleConsole struct {
	connectFn  func() (io.ReadWriter, error)
	restartFn  func() error
	conn       io.ReadWriter
	escapeChar string
	escapeByte byte
	oldState   *term.State
	ctrlCh     chan consoleCtrl
	doneCh     chan error
	restarting atomic.Bool
}

func NewSimple(connectFn func() (io.ReadWriter, error), restartFn func() error, escapeChar string) Console {
	escapeByte, ok := escapeChars[strings.ToUpper(escapeChar)]
	if !ok {
		escapeChar = "]"
		escapeByte = escapeChars["]"]
	}

	return &simpleConsole{
		connectFn:  connectFn,
		restartFn:  restartFn,
		escapeChar: escapeChar,
		escapeByte: escapeByte,
	}
}

type consoleCtrl int

const (
	ctrlNone consoleCtrl = iota
	ctrlPause
	ctrlResume
	ctrlStop
)

func (c *simpleConsole) Run(ctx context.Context) error {
	fmt.Printf("The escape character is Ctrl+%s\n", c.escapeChar)

	for {
		conn, err := c.connectFn()
		if err != nil {
			return err
		}

		c.conn = conn

		err = c.runSession()

		if closer, ok := conn.(io.Closer); ok {
			logging.CloseAndLog(ctx, closer, "console connection")
		}

		if errors.Is(err, errRestartRequested) {
			fmt.Println("Reconnecting...")
			continue
		}

		return err
	}
}

func (c *simpleConsole) runSession() error {
	c.ctrlCh = make(chan consoleCtrl)
	c.doneCh = make(chan error, 2)
	c.restarting.Store(false)

	err := c.makeRaw()
	if err != nil {
		return err
	}

	defer func() {
		err := c.restore()
		if err != nil {
			logging.Logger.Debugf("restoring terminal: %s", err)
		}
	}()

	go c.inputLoop()
	go c.outputLoop()

	return <-c.doneCh
}

func (c *simpleConsole) inputLoop() {
	err := func() error {
		for {
			data := make([]byte, 1)

			_, err := os.Stdin.Read(data)
			if err != nil {
				return err
			}

			if data[0] == c.escapeByte {
				exit, err := c.handleControl()
				if exit {
					return err
				}

				if err != nil {
					return err
				}
			} else {
				_, err := c.conn.Write(data)
				if err != nil {
					return err
				}
			}
		}
	}()

	c.doneCh <- err

	c.ctrlCh <- ctrlStop
}

func (c *simpleConsole) handleControl() (bool, error) {
	c.ctrlCh <- ctrlPause

	err := c.restore()
	if err != nil {
		return false, err
	}

	fmt.Println()
	fmt.Println("Escape character detected, please choose:")
	fmt.Printf("Ctrl+%s: send Ctrl+%s to instance\n", c.escapeChar, c.escapeChar)
	fmt.Println("Ctrl+D: disconnect console")
	fmt.Println("Ctrl+R: restart the instance")
	fmt.Println("Ctrl+E: exit this menu and resume")

	data := make([]byte, 1)

	for {
		err := c.makeRaw()
		if err != nil {
			return false, err
		}

		_, err = os.Stdin.Read(data)
		if err != nil {
			return false, err
		}

		err = c.restore()
		if err != nil {
			return false, err
		}

		switch data[0] {
		case c.escapeByte:
			_, err := c.conn.Write(data)
			if err != nil {
				return false, err
			}
		case escapeChars["D"]:
			fmt.Println("Bye")
			return true, nil
		case escapeChars["R"]:
			fmt.Println("Restarting instance...")
			c.restarting.Store(true)

			err := c.restartFn()
			if err != nil {
				c.restarting.Store(false)
				fmt.Printf("Failed to restart instance: %v\n", err)

				continue
			}

			return true, errRestartRequested
		case escapeChars["E"]:
			fmt.Println("Resuming")
		default:
			fmt.Println("Unknown command, please try again")
			continue
		}

		break
	}

	c.ctrlCh <- ctrlResume

	err = c.makeRaw()
	if err != nil {
		return false, err
	}

	return false, nil
}

func (c *simpleConsole) outputLoop() {
	dataCh := make(chan []byte, 1)

	go func() {
		for {
			data := make([]byte, 1024)

			_, err := c.conn.Read(data)
			if err != nil {
				if !c.restarting.Load() {
					c.doneCh <- err
				}

				return
			}

			dataCh <- data
		}
	}()

	err := func() error {
		paused := false

		for {
			ctrl := ctrlNone
			if paused {
				ctrl = <-c.ctrlCh
			} else {
				select {
				case ctrl = <-c.ctrlCh:
				case data := <-dataCh:
					_, err := os.Stdout.Write(data)
					if err != nil {
						return err
					}
				}
			}

			switch ctrl {
			case ctrlNone:
				// do nothing
			case ctrlStop:
				return nil
			case ctrlPause:
				paused = true
			case ctrlResume:
				paused = false
			}
		}
	}()

	c.doneCh <- err
}

func (c *simpleConsole) makeRaw() error {
	var err error

	c.oldState, err = term.MakeRaw(int(os.Stdin.Fd()))

	return err
}

func (c *simpleConsole) restore() error {
	return term.Restore(int(os.Stdin.Fd()), c.oldState)
}

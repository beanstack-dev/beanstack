package console

import (
	"fmt"
	"io"
	"os"
	"strings"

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

type Console interface {
	Run() error
}

type simpleConsole struct {
	conn       io.ReadWriter
	escapeChar string
	escapeByte byte
	oldState   *term.State
	ctrlCh     chan consoleCtrl
	doneCh     chan error
}

func NewSimple(remoteConnection io.ReadWriter, escapeChar string) Console {
	escapeByte, ok := escapeChars[strings.ToUpper(escapeChar)]
	if !ok {
		escapeChar = "]"
		escapeByte = escapeChars["]"]
	}

	return &simpleConsole{
		conn:       remoteConnection,
		escapeChar: escapeChar,
		escapeByte: escapeByte,
		ctrlCh:     make(chan consoleCtrl),
		doneCh:     make(chan error, 2),
	}
}

type consoleCtrl int

const (
	ctrlNone consoleCtrl = iota
	ctrlPause
	ctrlResume
	ctrlStop
)

func (c *simpleConsole) Run() error {
	fmt.Printf("The escape character is Ctrl+%s\n", c.escapeChar)

	err := c.makeRaw()
	if err != nil {
		return err
	}

	//goland:noinspection GoUnhandledErrorResult
	defer c.restore()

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
				if err != nil {
					return err
				}

				if exit {
					return nil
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
			fmt.Println("Not implemented yet :( please try another command")
			continue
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
				c.doneCh <- err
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

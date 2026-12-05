package logging

import (
	"fmt"
	"io"
	"sync"
)

const prefix = "beanstack-init"

type Logger struct {
	writer io.Writer
	mutex  *sync.Mutex
	scope  string
}

func New(writer io.Writer) *Logger {
	return &Logger{
		writer: writer,
		mutex:  &sync.Mutex{},
		scope:  "",
	}
}

func (l *Logger) Scoped(name string) *Logger {
	scope := name
	if l.scope != "" {
		scope = l.scope + "." + name
	}

	return &Logger{
		writer: l.writer,
		mutex:  l.mutex,
		scope:  scope,
	}
}

func (l *Logger) Debugf(format string, args ...any) {
	l.write("debug", format, args)
}

func (l *Logger) Infof(format string, args ...any) {
	l.write("info", format, args)
}

func (l *Logger) Warnf(format string, args ...any) {
	l.write("warn", format, args)
}

func (l *Logger) Errorf(format string, args ...any) {
	l.write("error", format, args)
}

func (l *Logger) CloseAndLog(closer io.Closer, what string) {
	err := closer.Close()
	if err != nil {
		l.Debugf("closing %s: %s", what, err)
	}
}

func (l *Logger) write(level string, format string, args []any) {
	message := fmt.Sprintf(format, args...)

	l.mutex.Lock()
	defer l.mutex.Unlock()

	if l.scope == "" {
		_, _ = fmt.Fprintf(l.writer, "%s: %-5s %s\n", prefix, level, message)
		return
	}

	_, _ = fmt.Fprintf(l.writer, "%s: %-5s %s: %s\n", prefix, level, l.scope, message)
}

// Package logx is a small stand-in for Python's logging module as the
// CLI uses it: logging.basicConfig with the format
// "%(asctime)s [%(levelname)-7s] %(name)s: %(message)s" (asctime as
// HH:MM:SS), and, before that is configured, Python's "last resort"
// handler that prints WARNING and above as the bare message.
//
// Log lines are diagnostics, not part of the compatibility contract
// checked by the golden tests (they strip them on both sides).
package logx

import (
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// Levels, as in Python's logging.
const (
	Debug   = 10
	Info    = 20
	Warning = 30
	Error   = 40
)

var names = map[int]string{Debug: "DEBUG", Info: "INFO", Warning: "WARNING", Error: "ERROR"}

// Logger writes log records; the zero value is unconfigured and writes
// WARNING and above to os.Stderr as the bare message.
type Logger struct {
	mu         sync.Mutex
	configured bool
	level      int
	out        io.Writer
	clock      func() time.Time
	quietNames map[string]bool
}

// Setup is logging.basicConfig(level=...) writing to out. Like Python, only
// the first call has an effect.
func (l *Logger) Setup(level int, out io.Writer, clock func() time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.configured {
		return
	}
	l.configured, l.level, l.out, l.clock = true, level, out, clock
}

// SetFallback sets where unconfigured warnings go (default os.Stderr).
func (l *Logger) SetFallback(out io.Writer) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.configured {
		l.out = out
	}
}

// Enabled reports whether a record of this level would be written.
func (l *Logger) Enabled(level int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.configured {
		return level >= Warning
	}
	return level >= l.level
}

// Log writes one record for logger `name`.
func (l *Logger) Log(level int, name, format string, args ...any) {
	if l == nil || !l.Enabled(level) {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	msg := fmt.Sprintf(format, args...)
	out := l.out
	if out == nil {
		out = os.Stderr
	}
	if !l.configured {
		fmt.Fprintln(out, msg)
		return
	}
	clock := l.clock
	if clock == nil {
		clock = time.Now
	}
	fmt.Fprintf(out, "%s [%-7s] %s: %s\n", clock().Format("15:04:05"), names[level], name, msg)
}

// Named returns a Log function bound to a logger name.
func (l *Logger) Named(name string) Named { return Named{l: l, name: name} }

// Named is a logger with a fixed name (logging.getLogger(name)).
type Named struct {
	l    *Logger
	name string
}

// Debugf, Infof, Warnf and Errorf log at the respective level.
func (n Named) Debugf(f string, a ...any) { n.l.Log(Debug, n.name, f, a...) }
func (n Named) Infof(f string, a ...any)  { n.l.Log(Info, n.name, f, a...) }
func (n Named) Warnf(f string, a ...any)  { n.l.Log(Warning, n.name, f, a...) }
func (n Named) Errorf(f string, a ...any) { n.l.Log(Error, n.name, f, a...) }

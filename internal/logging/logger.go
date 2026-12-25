// This package is responsible for system-wide logging output.
// It prints to the console, and optionally hands each entry to a Sink for
// storage elsewhere.

package logging

import (
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"sync"
	"time"
)

// ANSI colors
const (
	reset   = "\033[0m"
	red     = "\033[31m"
	green   = "\033[32m"
	yellow  = "\033[33m"
	magenta = "\033[35m"
	cyan    = "\033[36m"
	white   = "\033[37m"
	blue    = "\033[34m"
)

// Level is a syslog-style severity. Success sits at 25 exactly as
// SUCCESS_LEVEL_NUM did, so level filtering orders the same way.
type Level int

const (
	LevelDebug   Level = 10
	LevelInfo    Level = 20
	LevelSuccess Level = 25
	LevelWarning Level = 30
	LevelError   Level = 40
	LevelFatal   Level = 50
)

func (l Level) String() string {
	switch l {
	case LevelDebug:
		return "DEBUG"
	case LevelInfo:
		return "INFO"
	case LevelSuccess:
		return "SUCCESS"
	case LevelWarning:
		return "WARNING"
	case LevelError:
		return "ERROR"
	case LevelFatal:
		return "CRITICAL"
	default:
		return "NOTSET"
	}
}

func (l Level) colour() string {
	switch l {
	case LevelDebug:
		return cyan
	case LevelInfo:
		return blue
	case LevelSuccess:
		return green
	case LevelWarning:
		return yellow
	case LevelError:
		return red
	case LevelFatal:
		return magenta
	default:
		return white
	}
}

// ParseLevel maps a LOG_LEVEL string onto a Level, defaulting to INFO.
func ParseLevel(name string) Level {
	switch strings.ToUpper(strings.TrimSpace(name)) {
	case "DEBUG":
		return LevelDebug
	case "INFO":
		return LevelInfo
	case "SUCCESS":
		return LevelSuccess
	case "WARN", "WARNING":
		return LevelWarning
	case "ERROR":
		return LevelError
	case "CRITICAL", "FATAL":
		return LevelFatal
	default:
		return LevelInfo
	}
}

// Entry is one log record, as handed to a Sink. The console gets a formatted
// line; a Sink gets the fields, so it can store them however it likes.
//
// Time is when the entry was produced, not when it was stored. Those differ:
// entries queue up and may be written minutes or hours later, so the origin
// timestamp has to travel with the record.
type Entry struct {
	Time      time.Time `json:"time"`
	Component string    `json:"component"`
	Level     string    `json:"level"`
	Brand     string    `json:"brand"`
	Message   string    `json:"message"`
}

// whatever implements this interface
// is supposed to dispatch logs messages
// in other words, the logs are being sent to that dispatch function
// which in turn CAN dispatch it
type Sink interface {
	Dispatch(Entry)
}

type Logger struct {
	name   string
	brand  string
	out    io.Writer
	min    Level
	colour bool
	mu     *sync.Mutex
}

var (
	defaultMu      sync.Mutex
	defaultMinimum = LevelDebug

	// process wide
	sink    Sink
	sinkMin = LevelInfo

	// colourEnabled is disabled when stderr is redirected, so log files do not
	// fill up with escape sequences.
	colourEnabled = isTerminal(os.Stderr)
)

// SetGlobalLevel raises or lowers the floor for loggers created afterwards.
func SetGlobalLevel(l Level) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	defaultMinimum = l
}

// set the sink on the logger
func SetSink(s Sink, min Level) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	sink = s
	sinkMin = min
}

// currentSink reads the sink under the lock, so SetSink during boot cannot
// race a log line from another goroutine.
func currentSink() (Sink, Level) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	return sink, sinkMin
}

func New(name string) *Logger {
	defaultMu.Lock()
	min := defaultMinimum
	defaultMu.Unlock()

	return &Logger{
		name:   name,
		brand:  "ISAC ML Anti-Cheat",
		out:    os.Stderr,
		min:    min,
		colour: colourEnabled,
		mu:     &sync.Mutex{},
	}
}

// WithWriter returns a copy that writes elsewhere, used by tests to capture
// output. Colour is switched off so assertions compare plain text.
func (l *Logger) WithWriter(w io.Writer) *Logger {
	clone := *l
	clone.out = w
	clone.colour = false
	clone.mu = &sync.Mutex{}
	return &clone
}

// WithBrand overrides the brand segment of each line.
func (l *Logger) WithBrand(brand string) *Logger {
	clone := *l
	clone.brand = brand
	clone.mu = l.mu
	return &clone
}

func (l *Logger) write(level Level, msg string) {
	target, targetMin := currentSink()
	toConsole := level >= l.min
	toSink := target != nil && level >= targetMin

	if !toConsole && !toSink {
		return
	}

	if toConsole {
		line := fmt.Sprintf(
			"%s - %s - %s - %s: %s",
			time.Now().Format("2006-01-02 15:04:05,000"),
			l.name,
			level.String(),
			l.brand,
			msg,
		)
		if l.colour {
			line = level.colour() + line + reset
		}

		l.mu.Lock()
		fmt.Fprintln(l.out, line)
		l.mu.Unlock()
	}

	if toSink {
		target.Dispatch(Entry{
			Time:      time.Now(),
			Component: l.name,
			Level:     level.String(),
			Brand:     l.brand,
			Message:   msg,
		})
	}
}

func (l *Logger) Debug(format string, args ...any)   { l.write(LevelDebug, sprintf(format, args...)) }
func (l *Logger) Info(format string, args ...any)    { l.write(LevelInfo, sprintf(format, args...)) }
func (l *Logger) Success(format string, args ...any) { l.write(LevelSuccess, sprintf(format, args...)) }
func (l *Logger) Warning(format string, args ...any) { l.write(LevelWarning, sprintf(format, args...)) }
func (l *Logger) Error(format string, args ...any)   { l.write(LevelError, sprintf(format, args...)) }

// Fatal logs at CRITICAL and terminates, for unrecoverable boot failures.
func (l *Logger) Fatal(format string, args ...any) {
	l.write(LevelFatal, sprintf(format, args...))
	os.Exit(1)
}

// Std adapts this logger to the *log.Logger that some dependencies expect
// (the cache package takes one). Everything it emits is logged at INFO.
func (l *Logger) Std() *log.Logger {
	return log.New(stdShim{l}, "", 0)
}

type stdShim struct{ l *Logger }

func (s stdShim) Write(p []byte) (int, error) {
	s.l.write(LevelInfo, strings.TrimRight(string(p), "\n"))
	return len(p), nil
}

// sprintf avoids treating a lone message containing % as a format string.
func sprintf(format string, args ...any) string {
	if len(args) == 0 {
		return format
	}
	return fmt.Sprintf(format, args...)
}

// isTerminal reports whether f is a character device, so colour is only used
// when a human is likely reading.
func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

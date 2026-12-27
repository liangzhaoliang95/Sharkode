// Copied into both Go commands by prepare.py.
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	logDebug = slog.LevelDebug
	logInfo  = slog.LevelInfo
	logWarn  = slog.LevelWarn
	logError = slog.LevelError
)

var beijing = time.FixedZone("CST", 8*3600)

func jsonLogs() bool { return strings.EqualFold(strings.TrimSpace(os.Getenv("LOG_FORMAT")), "json") }

// Let slog escape values and serialize concurrent writes. The prefix is
// generated only for terminal output; JSON keeps structured attributes.
func serviceLogger(out io.Writer, service string, level slog.Level) *slog.Logger {
	opts := &slog.HandlerOptions{Level: level}
	if jsonLogs() {
		return slog.New(slog.NewJSONHandler(out, opts)).With("service", service)
	}
	opts.ReplaceAttr = func(groups []string, a slog.Attr) slog.Attr {
		switch a.Key {
		case slog.TimeKey, slog.LevelKey:
			return slog.Attr{}
		}
		return a
	}
	return slog.New(consoleHandler{slog.NewTextHandler(consoleWriter{out}, opts), service})
}

// Remove only the wrapper around the first message. Leave control
// characters escaped so each event stays on one line.
type consoleWriter struct{ io.Writer }

func (w consoleWriter) Write(data []byte) (int, error) {
	line := string(data)
	if tail, ok := strings.CutPrefix(line, "msg="); ok {
		if q, err := strconv.QuotedPrefix(tail); err == nil {
			line = q[1:len(q)-1] + tail[len(q):]
		}
	}
	_, err := io.WriteString(w.Writer, line)
	if err != nil {
		return 0, err
	}
	return len(data), nil
}

type consoleHandler struct {
	slog.Handler
	service string
}

func (h consoleHandler) WithAttrs(a []slog.Attr) slog.Handler {
	return consoleHandler{h.Handler.WithAttrs(a), h.service}
}
func (h consoleHandler) WithGroup(name string) slog.Handler {
	return consoleHandler{h.Handler.WithGroup(name), h.service}
}
func (h consoleHandler) Handle(ctx context.Context, r slog.Record) error {
	r.Message = fmt.Sprintf("%s | %-5s | %-5s | %s", r.Time.In(beijing).Format("01-02 15:04:05.000"), r.Level, h.service, r.Message)
	return h.Handler.Handle(ctx, r)
}

func configureLogs(service string) {
	var level slog.Level
	raw := strings.TrimSpace(os.Getenv("LOG_LEVEL"))
	invalid := false
	switch strings.ToLower(raw) {
	case "debug":
		level = logDebug
	case "info", "":
	case "warn":
		level = logWarn
	case "error":
		level = logError
	default:
		invalid = true
	}
	if invalid {
		level = slog.LevelInfo
	}
	logger := serviceLogger(os.Stderr, service, level)
	slog.SetDefault(logger)
	if invalid {
		logger.Warn("invalid LOG_LEVEL, using info")
	}
}

func serviceEvent(level slog.Level, event string, args ...any) {
	slog.Log(context.Background(), level, event, args...)
}

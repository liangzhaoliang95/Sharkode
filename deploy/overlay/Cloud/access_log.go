package main

import (
	"bufio"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/textproto"
	"strings"
	"time"
)

type responseLog struct {
	http.ResponseWriter
	status int
}

func (w *responseLog) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *responseLog) WriteHeader(n int) {
	if w.status == 0 && (n >= 200 || n == 101) {
		w.status = n
	}
	w.ResponseWriter.WriteHeader(n)
}
func (w *responseLog) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = 200
	}
	return w.ResponseWriter.Write(b)
}
func (w *responseLog) FlushError() error {
	if w.status == 0 {
		w.status = 200
	}
	return http.NewResponseController(w.ResponseWriter).Flush()
}
func (w *responseLog) Flush() { _ = w.FlushError() }
func (w *responseLog) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	c, b, err := http.NewResponseController(w.ResponseWriter).Hijack()
	if err == nil && w.status == 0 {
		w.status = 101
	}
	return c, b, err
}

// Only expand public operation names. Never log arbitrary path values.
func publicRoute(r *http.Request) string {
	route := r.Pattern
	switch route {
	case "POST /v1/commerce/{op}":
		switch op := r.PathValue("op"); op {
		case "status", "sandbox-status", "meter", "upload-meter", "binding-state", "revoked", "unlink", "privacy-access", "friends", "permanent-contact", "member-group", "nowpay", "android-order", "android-query", "lifetime-checkout", "sandbox-lifetime-checkout", "verify", "sandbox-verify":
			return "POST /v1/commerce/" + op
		}
	case "POST /v1/email/{step}":
		switch step := r.PathValue("step"); step {
		case "code", "finish":
			return "POST /v1/email/" + step
		}
	case "":
		return "unmatched"
	}
	return route
}

func accessLog(scope string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		out := &responseLog{ResponseWriter: w}
		next.ServeHTTP(out, r)
		status := out.status
		if status == 0 {
			status = 200
		}
		route := publicRoute(r)
		level := slog.LevelInfo
		switch {
		case status >= 500:
			level = slog.LevelError
		case status >= 400:
			level = slog.LevelWarn
		case r.URL.Path == "/health":
			level = slog.LevelDebug
		}
		method := r.Method
		switch method {
		case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS":
		default:
			method = "OTHER"
		}
		elapsed := time.Since(start)
		if !jsonLogs() {
			if !slog.Default().Enabled(r.Context(), level) {
				return
			}
			_, path, ok := strings.Cut(route, " ")
			if !ok {
				path = route
			}
			serviceEvent(level, fmt.Sprintf("%-5s | %3d | %8.2f ms | %-6s %s", scope, status, float64(elapsed)/float64(time.Millisecond), method, path))
			return
		}
		serviceEvent(level, "http", "scope", scope, "method", method, "route", route, "status", status, "duration_ms", float64(elapsed.Microseconds())/1000)
	})
}

func smtpResult(stage string, err error) {
	if err == nil {
		slog.Debug("smtp accepted")
		return
	}
	var reply *textproto.Error
	var dns *net.DNSError
	var network net.Error
	reason := "transport"
	code := 0
	switch {
	case errors.As(err, &reply):
		code = reply.Code
		reason = "smtp_reply"
	case errors.As(err, &dns):
		reason = "dns"
	case errors.As(err, &network) && network.Timeout():
		reason = "timeout"
	case strings.HasPrefix(stage, "tls"):
		reason = "tls"
	case stage == "config":
		reason = "configuration"
	}
	slog.Error("smtp failed", "stage", stage, "reason", reason, "smtp_code", code)
}

func serveAdmin(s *http.Server, ln net.Listener) {
	slog.Info("admin listening", "addr", ln.Addr().String())
	if err := s.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("admin stopped", "addr", ln.Addr().String())
	}
}

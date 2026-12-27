package main

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
)

func TestPrivateServiceLogs(t *testing.T) {
	t.Setenv("LOG_FORMAT", "json")
	old := slog.Default()
	defer slog.SetDefault(old)
	var b bytes.Buffer
	slog.SetDefault(slog.New(slog.NewJSONHandler(&b, nil)))
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/email/{step}", func(w http.ResponseWriter, r *http.Request) { http.Error(w, "hidden", 503) })
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	handler := accessLog("api", mux)
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/health", nil))
	if b.Len() != 0 {
		t.Fatal("health noise")
	}
	r := httptest.NewRequest("POST", "/v1/email/hidden?token=hidden", strings.NewReader("hidden"))
	r.Header.Set("Authorization", "hidden")
	handler.ServeHTTP(httptest.NewRecorder(), r)
	smtpResult("auth", &textproto.Error{Code: 451, Msg: "hidden"})
	for _, key := range []string{"POST /v1/email/{step}", `"status":503`, `"smtp_code":451`, `"stage":"auth"`, `"level":"ERROR"`} {
		if !strings.Contains(b.String(), key) {
			t.Fatal(key, b.String())
		}
	}
	if strings.Contains(b.String(), "hidden") {
		t.Fatal("leaked private data")
	}
}

func TestReadableOperations(t *testing.T) {
	old := slog.Default()
	defer slog.SetDefault(old)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/commerce/{op}", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) })
	for _, format := range []string{"pretty", "json"} {
		t.Setenv("LOG_FORMAT", format)
		var b bytes.Buffer
		slog.SetDefault(serviceLogger(&b, "cloud", slog.LevelInfo))
		for _, op := range []string{"status", "sandbox-status", "hidden"} {
			r := httptest.NewRequest("POST", "/v1/commerce/"+op+"?token=hidden", nil)
			accessLog("api", mux).ServeHTTP(httptest.NewRecorder(), r)
		}
		smtpResult("auth", &textproto.Error{Code: 451, Msg: "hidden"})
		line := b.String()
		t.Log(line)
		for _, v := range []string{"500", "/v1/commerce/status", "/v1/commerce/sandbox-status", "/v1/commerce/{op}", "451", "auth"} {
			if !strings.Contains(line, v) {
				t.Fatal(v, line)
			}
		}
		if strings.Contains(line, "hidden") || strings.Count(line, "\n") != 4 || strings.Contains(line, "msg=") {
			t.Fatal(line)
		}
	}
}

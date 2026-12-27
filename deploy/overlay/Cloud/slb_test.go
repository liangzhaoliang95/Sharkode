package main

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestSLBOrigin(t *testing.T) {
	for _, v := range []struct {
		addr, path, expected string
		code                 int
	}{
		{"10.0.0.2:10", "/health", "192.0.2.5", 204},
		{"10.0.0.3:10", "/health", "10.0.0.3", 204},
		{"10.0.0.2:10", "/v1/register", "", 403},
		{"10.0.0.2:10", "/v1/private-relay/enroll", "", 403},
		{"127.0.0.1:10", "/v1/private-relay/enroll", "192.0.2.5", 204},
	} {
		h := slbHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if requestAddress(r) != v.expected {
				t.Error(requestAddress(r))
			}
			w.WriteHeader(204)
		}), netip.MustParsePrefix("10.0.0.2/32"))
		r := httptest.NewRequest("POST", "http://127.0.0.1:48700"+v.path, nil)
		r.RemoteAddr = v.addr
		r.Header.Set("X-Real-IP", "192.0.2.5")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != v.code {
			t.Errorf("%v: %d", v, w.Code)
		}
	}
}

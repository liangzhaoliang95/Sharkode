package main

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
)

func serveCloud(server *http.Server) error {
	source := os.Getenv("SLB_SOURCE")
	var trusted netip.Prefix
	if source != "" {
		if !strings.Contains(source, "/") {
			source += "/32"
		}
		var err error
		trusted, err = netip.ParsePrefix(source)
		if err != nil || !trusted.Addr().Is4() || trusted.Bits() == 0 {
			return fmt.Errorf("invalid SLB_SOURCE")
		}
	}
	server.Handler = accessLog("api", slbHandler(server.Handler, trusted))
	serviceEvent(logInfo, "cloud starting", "addr", server.Addr, "smtp_ready", smtpReady())
	return server.ListenAndServe()
}

func slbHandler(next http.Handler, trusted netip.Prefix) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peer, err := netip.ParseAddrPort(r.RemoteAddr)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		local := peer.Addr().IsLoopback()
		// Same-machine enrollment supplies the WAN mapping over loopback.
		if local && r.URL.Path == "/v1/private-relay/enroll" && r.Host == "127.0.0.1:48700" {
			next.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/v1/register" || r.URL.Path == "/v1/private-relay/enroll" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if trusted.Contains(peer.Addr().Unmap()) {
			if ip, err := netip.ParseAddr(r.Header.Get("X-Real-IP")); err == nil {
				r.RemoteAddr = netip.AddrPortFrom(ip, peer.Port()).String()
			}
		}
		r.Header.Del("X-Real-IP")
		r.Header.Del("X-Forwarded-For")
		next.ServeHTTP(w, r)
	})
}

func localConsole(session http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/manage/", http.StripPrefix("/manage", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Permit the configured SLB hostname and the actual LAN destination.
		local, _ := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
		host, _, _ := net.SplitHostPort(r.Host)
		if host == "" {
			host = r.Host
		}
		if local != nil {
			ip, _, _ := net.SplitHostPort(local.String())
			if host == ip || strings.EqualFold(host, "@ADMIN_HOST@") {
				r.Host = "127.0.0.1:48701"
			}
		}
		session.ServeHTTP(w, r)
	})))
	assets := http.FileServer(http.Dir("/opt/sharkode/web"))
	for _, path := range []string{"/admin-style.css", "/console-kit/", "/media/"} {
		mux.Handle("GET "+path, assets)
	}
	return accessLog("admin", mux)
}

package auth

import (
	"net"
	"net/http"
	"strings"
)

func IsLoopbackHost(address string) bool {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		host = address
	}
	return strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()
}

func (g *GitHubAuth) localDemoRequest(r *http.Request) bool {
	if !IsLoopbackHost(r.RemoteAddr) || !IsLoopbackHost(r.Host) {
		return false
	}
	if origin := r.Header.Get("Origin"); origin != "" && origin != g.AppOrigin() {
		return false
	}
	if r.Header.Get("Forwarded") != "" || r.Header.Get("Cf-Ray") != "" || r.Header.Get("Cf-Connecting-Ip") != "" {
		return false
	}
	for _, name := range []string{"X-Forwarded-Host", "X-Forwarded-For"} {
		for _, value := range strings.Split(r.Header.Get(name), ",") {
			if value = strings.TrimSpace(value); value != "" && !IsLoopbackHost(value) {
				return false
			}
		}
	}
	return true
}

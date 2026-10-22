package orch

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

// daemonTarget describes how to dial the agent daemon (local insecure or MicroVM TLS).
type daemonTarget struct {
	Authority string // host:port for grpc.NewClient (no scheme)
	UseTLS    bool
	ForceH2   bool   // x-aws-proxy-force-h2
	ProxyPort string // x-aws-proxy-port
}

func parseDaemonTarget(addr string) (daemonTarget, error) {
	raw := strings.TrimSpace(addr)
	if raw == "" {
		return daemonTarget{}, fmt.Errorf("orch: empty daemon addr")
	}

	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil {
			return daemonTarget{}, fmt.Errorf("orch: parse daemon url: %w", err)
		}
		host := u.Hostname()
		if host == "" {
			return daemonTarget{}, fmt.Errorf("orch: daemon url missing host")
		}
		port := u.Port()
		useTLS := strings.EqualFold(u.Scheme, "https")
		if port == "" {
			if useTLS {
				port = "443"
			} else {
				port = strconv.Itoa(daemonGRPCPort)
			}
		}
		t := daemonTarget{
			Authority: net.JoinHostPort(host, port),
			UseTLS:    useTLS,
			ForceH2:   useTLS || strings.Contains(strings.ToLower(host), "lambda-microvm"),
		}
		if !isLoopbackHostName(host) {
			t.ProxyPort = strconv.Itoa(daemonGRPCPort)
		}
		return t, nil
	}

	host, port, err := net.SplitHostPort(raw)
	explicitPort := err == nil
	if err != nil {
		host = raw
		port = strconv.Itoa(daemonGRPCPort)
	}
	host = strings.Trim(host, "[]")
	t := daemonTarget{}
	if strings.Contains(strings.ToLower(host), "lambda-microvm") {
		// AWS RunMicrovm returns bare host (no scheme/port). Dial the HTTPS
		// proxy on :443; in-VM gRPC port is carried via x-aws-proxy-port.
		t.UseTLS = true
		t.ForceH2 = true
		if !explicitPort {
			port = "443"
		}
		if !isLoopbackHostName(host) {
			t.ProxyPort = strconv.Itoa(daemonGRPCPort)
		}
	}
	t.Authority = net.JoinHostPort(host, port)
	return t, nil
}

func isLoopbackHostName(host string) bool {
	host = strings.Trim(strings.ToLower(host), "[]")
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func daemonTransport(useTLS bool) credentials.TransportCredentials {
	if useTLS {
		return credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12})
	}
	return insecure.NewCredentials()
}

func daemonDialOptions(addr, authToken string) ([]grpc.DialOption, string, error) {
	target, err := parseDaemonTarget(addr)
	if err != nil {
		return nil, "", err
	}
	opts := []grpc.DialOption{
		grpc.WithTransportCredentials(daemonTransport(target.UseTLS)),
		grpc.WithKeepaliveParams(daemonKeepalive),
	}
	if authToken != "" || target.ProxyPort != "" || target.ForceH2 {
		opts = append(opts, grpc.WithPerRPCCredentials(microvmProxyCredentials{
			authToken:  authToken,
			proxyPort:  target.ProxyPort,
			forceH2:    target.ForceH2,
			requireTLS: target.UseTLS,
		}))
	}
	return opts, target.Authority, nil
}

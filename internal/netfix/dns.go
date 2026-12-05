package netfix

import (
	"bufio"
	"context"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Init configures fallback DNS and TLS CA certificates for Android/Termux
// where /etc/resolv.conf and /etc/ssl/certs do not exist.
func Init() {
	initTLSCerts()
	initDNS()
}

func initTLSCerts() {
	if os.Getenv("SSL_CERT_FILE") != "" || os.Getenv("SSL_CERT_DIR") != "" {
		return
	}
	if _, err := os.Stat("/etc/ssl/certs/ca-certificates.crt"); err == nil {
		return
	}
	candidates := []string{
		filepath.Join(os.Getenv("PREFIX"), "etc", "tls", "cert.pem"),
		"/data/data/com.termux/files/usr/etc/tls/cert.pem",
	}
	for _, p := range candidates {
		if p != "" {
			if _, err := os.Stat(p); err == nil {
				_ = os.Setenv("SSL_CERT_FILE", p)
				log.Printf("[netfix] using Termux CA bundle: %s", p)
				return
			}
		}
	}
	if _, err := os.Stat("/system/etc/security/cacerts"); err == nil {
		_ = os.Setenv("SSL_CERT_DIR", "/system/etc/security/cacerts")
		log.Printf("[netfix] using Android system CA dir: /system/etc/security/cacerts")
	}
}

func initDNS() {
	if _, err := os.Stat("/etc/resolv.conf"); err == nil {
		return // standard Linux/macOS resolv.conf is present
	}

	servers := readTermuxResolvConf()
	// Always append reliable public DNS fallbacks
	servers = appendUnique(servers, "1.1.1.1:53", "8.8.8.8:53", "9.9.9.9:53")

	log.Printf("[netfix] /etc/resolv.conf missing (Android/Termux); using DNS servers: %v", servers)

	dialer := &net.Dialer{Timeout: 4 * time.Second}
	net.DefaultResolver = &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			var lastErr error
			for _, addr := range servers {
				conn, err := dialer.DialContext(ctx, network, addr)
				if err == nil {
					return conn, nil
				}
				lastErr = err
			}
			return nil, lastErr
		},
	}
}

func readTermuxResolvConf() []string {
	var paths []string
	if prefix := os.Getenv("PREFIX"); prefix != "" {
		paths = append(paths, filepath.Join(prefix, "etc", "resolv.conf"))
	}
	paths = append(paths, "/data/data/com.termux/files/usr/etc/resolv.conf")

	var servers []string
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if strings.HasPrefix(line, "nameserver ") {
				ip := strings.TrimSpace(strings.TrimPrefix(line, "nameserver"))
				if idx := strings.IndexAny(ip, " \t#"); idx != -1 {
					ip = ip[:idx]
				}
				if ip != "" && ip != "127.0.0.1" && ip != "::1" {
					servers = appendUnique(servers, net.JoinHostPort(ip, "53"))
				}
			}
		}
		f.Close()
		if len(servers) > 0 {
			break
		}
	}
	return servers
}

func appendUnique(slice []string, items ...string) []string {
	seen := make(map[string]bool, len(slice))
	for _, s := range slice {
		seen[s] = true
	}
	for _, item := range items {
		if !seen[item] {
			slice = append(slice, item)
			seen[item] = true
		}
	}
	return slice
}

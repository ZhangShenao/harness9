package tools

import (
	"fmt"
	"net"
	"net/url"
)

// blockedCIDRs lists private, link-local, loopback, and cloud metadata IP
// ranges blocked by isSafeURL to mitigate SSRF.
var blockedCIDRs = func() []*net.IPNet {
	cidrs := []string{
		"169.254.0.0/16", // Link-local and AWS/Azure/GCP metadata
		"127.0.0.0/8",    // IPv4 loopback
		"10.0.0.0/8",     // RFC1918
		"172.16.0.0/12",  // RFC1918
		"192.168.0.0/16", // RFC1918
		"100.64.0.0/10",  // CGNAT
		"fe80::/10",      // IPv6 link-local
		"fc00::/7",       // IPv6 unique local address (ULA)
	}
	var nets []*net.IPNet
	for _, cidr := range cidrs {
		_, n, err := net.ParseCIDR(cidr)
		if err != nil {
			panic(fmt.Sprintf("invalid CIDR %q: %v", cidr, err))
		}
		nets = append(nets, n)
	}
	return nets
}()

// isSafeURL checks whether rawURL is permitted for outbound HTTP requests:
// only http/https without userinfo, and all resolved IP addresses must fall
// outside loopback and blockedCIDRs (fail-closed on DNS errors).
func isSafeURL(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("unsupported scheme %q, only http/https allowed", u.Scheme)
	}
	if u.User != nil {
		return fmt.Errorf("URL userinfo (user:pass@host) not allowed")
	}

	host := u.Hostname()
	addrs, err := net.LookupHost(host)
	if err != nil {
		// Fail closed on DNS lookup errors.
		return fmt.Errorf("DNS lookup failed for %s: %w", host, err)
	}

	for _, addr := range addrs {
		ip := net.ParseIP(addr)
		if ip == nil {
			continue
		}
		// Normalize IPv4-mapped IPv6 addresses (e.g. ::ffff:169.254.x.x).
		if ip4 := ip.To4(); ip4 != nil {
			ip = ip4
		}
		// IPv6 loopback.
		if ip.Equal(net.IPv6loopback) {
			return fmt.Errorf("blocked: loopback address %s", ip)
		}
		for _, network := range blockedCIDRs {
			if network.Contains(ip) {
				return fmt.Errorf("blocked: private/reserved address %s (range %s)", ip, network)
			}
		}
	}
	return nil
}

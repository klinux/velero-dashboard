package notification

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Webhook URLs are entered by users, so requests to them must not be able to
// reach the dashboard's own network: cloud metadata endpoints
// (169.254.169.254), localhost services, or cluster-internal addresses.
//
// The check runs on the resolved IP at connect time (net.Dialer.Control), so
// it also covers redirects and DNS rebinding, not only the URL as typed.
//
// Set NOTIFICATION_ALLOW_PRIVATE_WEBHOOKS=true to allow private (RFC 1918,
// ULA, CGNAT) targets, e.g. a self-hosted chat server. Loopback, link-local
// and metadata addresses stay blocked regardless.

// ErrBlockedAddress is returned when a webhook resolves to a blocked address.
var ErrBlockedAddress = errors.New("webhook target address is not allowed")

var errBlockedAddress = ErrBlockedAddress

var (
	webhookClientOnce sync.Once
	webhookClient     *http.Client
)

func getWebhookClient() *http.Client {
	webhookClientOnce.Do(func() {
		allowPrivate := strings.EqualFold(os.Getenv("NOTIFICATION_ALLOW_PRIVATE_WEBHOOKS"), "true")
		webhookClient = newWebhookClient(allowPrivate)
	})
	return webhookClient
}

func newWebhookClient(allowPrivate bool) *http.Client {
	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip, err := netip.ParseAddr(host)
			if err != nil {
				return errBlockedAddress
			}
			if !isAllowedWebhookIP(ip, allowPrivate) {
				return fmt.Errorf("%w: %s", errBlockedAddress, ip)
			}
			return nil
		},
	}

	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          20,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}

	return &http.Client{
		Transport: transport,
		Timeout:   15 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("too many redirects")
			}
			return ValidateWebhookURL(req.URL.String())
		},
	}
}

func isAllowedWebhookIP(ip netip.Addr, allowPrivate bool) bool {
	ip = ip.Unmap()
	if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() || ip.IsInterfaceLocalMulticast() {
		return false
	}
	// AWS IMDS over IPv6
	if ip == netip.MustParseAddr("fd00:ec2::254") {
		return false
	}
	if allowPrivate {
		return true
	}
	if ip.IsPrivate() || netip.MustParsePrefix("100.64.0.0/10").Contains(ip) {
		return false
	}
	return true
}

// ValidateWebhookURL checks that a webhook URL is an absolute http(s) URL.
// Network-level restrictions are enforced when connecting.
func ValidateWebhookURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid url: %w", err)
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return errors.New("url must use http or https")
	}
	if u.Hostname() == "" {
		return errors.New("url must include a host")
	}
	return nil
}

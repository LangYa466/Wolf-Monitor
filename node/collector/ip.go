package collector

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"
)

const (
	ipInterval = 30 * time.Minute
	ipRetry    = time.Minute
	ipTimeout  = 10 * time.Second
)

// ipFamily is one IP version and the services that echo the caller's address.
type ipFamily struct {
	network  string // pins connections to this version
	matches  func(netip.Addr) bool
	services []string
}

// The .cn hosts are on Cloudflare's China network, which answers where the
// others are blocked.
var (
	ipv4 = ipFamily{"tcp4", netip.Addr.Is4, []string{
		"https://www.visa.cn/cdn-cgi/trace",
		"https://www.qualcomm.cn/cdn-cgi/trace",
		"https://api.ipify.org",
		"https://ipv4.icanhazip.com",
	}}
	ipv6 = ipFamily{"tcp6", netip.Addr.Is6, []string{
		"https://api6.ipify.org",
		"https://ipv6.icanhazip.com",
		"https://v6.ip.zxinc.org/info.php?type=json",
	}}
)

// watchIP keeps one public address up to date unless the operator fixed it. A
// failed lookup keeps the last known address.
func (c *Collector) watchIP(ctx context.Context, family ipFamily) {
	dst := &c.host.IPv4
	if family.network == ipv6.network {
		dst = &c.host.IPv6
	}
	if *dst != "" {
		return
	}
	retry := ipRetry
	for {
		find := lookupIP
		if c.opts.IPFromNIC {
			find = c.opts.nicIP
		}
		addr, ok := find(ctx, family)
		wait := ipInterval
		if ok {
			c.mu.Lock()
			*dst = addr.String()
			c.mu.Unlock()
			retry = ipRetry
		} else {
			wait = retry
			retry = min(retry*2, ipInterval)
		}
		if !sleep(ctx, wait) {
			return
		}
	}
}

func lookupIP(ctx context.Context, family ipFamily) (netip.Addr, bool) {
	var dialer net.Dialer
	client := http.Client{Timeout: ipTimeout, Transport: &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			return dialer.DialContext(ctx, family.network, addr)
		},
	}}
	for _, url := range family.services {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			continue
		}
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK {
			continue
		}
		if addr, ok := findIP(string(body), family); ok {
			return addr, true
		}
	}
	return netip.Addr{}, false
}

// findIP returns the first public address in a plain, JSON or key=value reply.
func findIP(body string, family ipFamily) (netip.Addr, bool) {
	words := strings.FieldsFunc(body, func(r rune) bool {
		return !strings.ContainsRune("0123456789abcdefABCDEF.:", r)
	})
	for _, w := range words {
		if addr, err := netip.ParseAddr(w); err == nil && family.matches(addr) &&
			addr.IsGlobalUnicast() && !addr.IsPrivate() {
			return addr, true
		}
	}
	return netip.Addr{}, false
}

// nicIP returns the first address bound to an interface whose traffic counts.
func (o Options) nicIP(_ context.Context, family ipFamily) (netip.Addr, bool) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return netip.Addr{}, false
	}
	names := make([]string, len(ifaces))
	for i, iface := range ifaces {
		names[i] = iface.Name
	}
	use := o.selectNICs(names, sysfsVirtual)
	for _, iface := range ifaces {
		if !slices.Contains(use, iface.Name) || iface.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			prefix, err := netip.ParsePrefix(a.String())
			if err != nil {
				continue
			}
			if addr := prefix.Addr().Unmap(); family.matches(addr) && addr.IsGlobalUnicast() {
				return addr, true
			}
		}
	}
	return netip.Addr{}, false
}

package collector

import "testing"

func TestFindIP(t *testing.T) {
	cases := []struct {
		name   string
		body   string
		family ipFamily
		want   string
	}{
		{"plain", "203.0.113.9\n", ipv4, "203.0.113.9"},
		{"json", `{"ip":"203.0.113.9"}`, ipv4, "203.0.113.9"},
		{"cloudflare trace", "fl=29f1\nh=www.visa.cn\nip=203.0.113.9\nts=1735000000.123\nuag=Go-http-client/2.0\ntls=TLSv1.3\n", ipv4, "203.0.113.9"},
		{"json v6", `{"code":0,"data":{"myip":"2001:db8::1f","location":"x"}}`, ipv6, "2001:db8::1f"},
		{"wrong family", "203.0.113.9", ipv6, ""},
		{"private address behind a captive portal", "10.0.0.1", ipv4, ""},
		{"html error page", "<html><body>403 Forbidden: 12:34:56</body></html>", ipv4, ""},
		{"empty", "", ipv6, ""},
	}
	for _, c := range cases {
		addr, ok := findIP(c.body, c.family)
		if got := ""; ok {
			got = addr.String()
			if got != c.want {
				t.Errorf("%s: got %q, want %q", c.name, got, c.want)
			}
		} else if c.want != "" {
			t.Errorf("%s: found nothing, want %q", c.name, c.want)
		}
	}
}

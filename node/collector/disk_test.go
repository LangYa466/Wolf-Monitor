package collector

import "testing"

func TestSameMount(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"/", "/", true},
		{"C:", `C:\`, true},
		{"D:", `C:\`, false},
		{"/data", "/", false},
	}
	for _, c := range cases {
		if got := sameMount(c.a, c.b); got != c.want {
			t.Errorf("sameMount(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func TestParseSize(t *testing.T) {
	good := map[string]uint64{
		"1073741824": 1 << 30,
		"1G":         1 << 30,
		"1.5GiB":     3 << 29,
		" 512 mb ":   512 << 20,
		"2T":         2 << 40,
		"100B":       100,
	}
	for in, want := range good {
		if got, err := ParseSize(in); err != nil || got != want {
			t.Errorf("ParseSize(%q) = %d, %v, want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "G", "-1G", "0", "abc", "NaN", "Inf", "1e30T"} {
		if got, err := ParseSize(in); err == nil {
			t.Errorf("ParseSize(%q) = %d, want an error", in, got)
		}
	}
}

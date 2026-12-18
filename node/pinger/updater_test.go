package pinger

import "testing"

func TestPickMirror(t *testing.T) {
	mirrors := []string{"https://a", "https://b", "https://c"}
	cases := []struct {
		name string
		up   map[string]bool
		want string
	}{
		{"first reachable", map[string]bool{"https://a": true, "https://b": true}, "https://a"},
		{"skips dead mirror", map[string]bool{"https://b": true}, "https://b"},
		{"none reachable falls back to first", map[string]bool{}, "https://a"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ok := func(url string, _ int) bool {
				for m, up := range tc.up {
					if up && url == m+"/"+installScriptURL {
						return true
					}
				}
				return false
			}
			if got := pickMirror(mirrors, ok); got != tc.want {
				t.Fatalf("pickMirror = %q, want %q", got, tc.want)
			}
		})
	}
}

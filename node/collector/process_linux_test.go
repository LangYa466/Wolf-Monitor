//go:build linux

package collector

import (
	"strings"
	"testing"
	"time"
)

func TestParseProcStat(t *testing.T) {
	const tail = " S 1 2 2 0 -1 4194560 9 8 7 6 150 50 1 1 20 0 3 0 777 1000000 25 184467 1 1 0 0"
	p, ok := parseProcStat([]byte("42 (a) b (c)" + tail))
	if !ok || p.comm != "a) b (c" || p.cpu != 2*time.Second || p.start != 777 || p.memory == 0 || p.memory%25 != 0 {
		t.Errorf("%v %+v", ok, p)
	}
	for _, bad := range []string{"", "42", "42 (x", "42 (x) S 1", ")("} {
		if p, ok := parseProcStat([]byte(bad)); ok {
			t.Errorf("%q: %+v", bad, p)
		}
	}
}

func TestProcessName(t *testing.T) {
	cases := []struct{ comm, cmdline, want string }{
		{"kswapd0", "", "kswapd0"},
		{"kworker/11:3-mm_percpu_wq", "", "kworker"},
		{"systemd-journal", "/usr/lib/systemd/systemd-journald", "systemd-journald"},
		{"pvedaemon worke", "pvedaemon worker", "pvedaemon"},
		{"mongosh mongodb", "mongosh mongodb://root:secret@db/", "mongosh"},
		{"Isolated Web Co", "/usr/lib64/firefox/firefox|-contentproc", "firefox"},
		{"omp daemon", "/opt/omp/19.9.2|daemon", "omp"},
		{"nginx", "nginx: worker process", "nginx"},
		{"postgres", "postgres: wolf wolf 172.18.0.3(51234) idle", "postgres"},
		{"omp", "/opt/omp/19.9.2", "omp"},
		{"node-MainThread", "node|--enable-source-maps|/app/server.mjs|--token=secret", "node server.mjs"},
		{"python3", "/usr/bin/python3|-u|-m|http.server|8000", "python3 http.server"},
		{"fail2ban-server", "/usr/bin/python3|/usr/bin/fail2ban-server|-b", "python3 fail2ban-server"},
		{"java", "java|-Xmx2g|-jar|/srv/app.jar|--db.password=secret", "java app.jar"},
		{"bun", "bun|run|dist/server.js", "bun server.js"},
		{"bash", "-bash", "bash"},
		// Program text can hold anything, including passwords.
		{"sh", "sh|-c|curl -H token:secret https://x/y", "sh"},
		{"bash", "/bin/bash|-lc|PASS=secret run", "bash"},
		{"python3", "python3|-c|import secret", "python3"},
		{"node", "node|-e|secret()", "node"},
		{"node", "node|--eval|secret()", "node"},
		{"perl", "perl|-ne|print secret", "perl"},
	}
	for _, c := range cases {
		if got := processName(c.comm, strings.Split(c.cmdline, "|")); got != c.want {
			t.Errorf("%q: got %q, want %q", c.cmdline, got, c.want)
		}
	}
}

func TestContainerOf(t *testing.T) {
	id := strings.Repeat("0123456789abcdef", 4)
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"var/lib/docker/containers/" + id + "/config.v2.json": `{"ID":"x","Name":"/wolf-master","Config":{}}`})
	moved := t.TempDir()
	writeFiles(t, moved, map[string]string{
		"etc/docker/daemon.json":                          `{"data-root":"/srv/docker","log-driver":"json-file"}`,
		"srv/docker/containers/" + id + "/config.v2.json": `{"Name":"/moved"}`,
	})
	if got := containerOf("0::/system.slice/docker-"+id+".scope", moved); got != "moved" {
		t.Errorf("with another data-root: got %q", got)
	}
	unknown := strings.Repeat("f", 64)
	cases := []struct{ cgroup, want string }{
		{"0::/system.slice/docker-" + id + ".scope", "wolf-master"},
		{"12:cpu:/docker/" + id + "\n0::/system.slice", "wolf-master"},
		{"0::/system.slice/docker-" + unknown + ".scope", "ffffffffffff"},
		{"0::/lxc/101/ns/init.scope", "CT 101"},
		{"0::/qemu.slice/204.scope", "VM 204"},
		{"0::/system.slice/docker.service", ""},
		{"0::/user.slice/user-1000.slice", ""},
		{"", ""},
	}
	for _, c := range cases {
		if got := containerOf(c.cgroup, root); got != c.want {
			t.Errorf("%q: got %q, want %q", c.cgroup, got, c.want)
		}
	}
}

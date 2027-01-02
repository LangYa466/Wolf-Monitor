//go:build linux

package collector

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// clockTick is the unit of CPU times in /proc (USER_HZ).
const clockTick = 10 * time.Millisecond

// readProcesses reads two small files per process, which is what makes this
// affordable on hosts with hundreds of them. gopsutil reads many more.
func readProcesses(context.Context) map[int]procSample {
	dir, err := os.Open(procPath())
	if err != nil {
		return nil
	}
	defer dir.Close()
	names, _ := dir.Readdirnames(-1)
	procs := make(map[int]procSample, len(names))
	buf := make([]byte, 1024)
	for _, name := range names {
		pid, err := strconv.Atoi(name)
		if err != nil {
			continue
		}
		p, ok := parseProcStat(readInto(buf, procPath(name, "stat")))
		if !ok {
			continue
		}
		if p.memory > 0 { // kernel threads have none
			if f := bytes.Fields(readInto(buf, procPath(name, "statm"))); len(f) > 2 {
				p.shared = pages(f[2])
			}
		}
		procs[pid] = p
	}
	return procs
}

// readInto fills buf with the start of a file, skipping the runtime's poller.
func readInto(buf []byte, name string) []byte {
	fd, err := unix.Open(name, unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil
	}
	defer unix.Close(fd)
	n, _ := unix.Read(fd, buf)
	return buf[:max(n, 0)]
}

func pages(field []byte) uint64 {
	n, _ := strconv.ParseUint(string(field), 10, 64)
	return n * uint64(os.Getpagesize())
}

// parseProcStat reads /proc/<pid>/stat. The name is in parentheses and can
// contain spaces and parentheses itself.
func parseProcStat(stat []byte) (procSample, bool) {
	open, end := bytes.IndexByte(stat, '('), bytes.LastIndexByte(stat, ')')
	if open < 0 || end < open {
		return procSample{}, false
	}
	const first = 3 // number of the field after the name
	fields := bytes.Fields(stat[end+1:])
	if len(fields) <= 24-first {
		return procSample{}, false
	}
	num := func(field int) uint64 {
		v, _ := strconv.ParseUint(string(fields[field-first]), 10, 64)
		return v
	}
	return procSample{
		comm:   string(stat[open+1 : end]),
		cpu:    time.Duration(num(14)+num(15)) * clockTick,
		start:  num(22),
		memory: pages(fields[24-first]),
	}, true
}

func describeProcess(pid int, comm string) program {
	dir := strconv.Itoa(pid)
	cmdline := readInto(make([]byte, 4<<10), procPath(dir, "cmdline"))
	return program{
		name:      processName(comm, strings.Split(string(cmdline), "\x00")),
		container: containerOf(readTrimmed(procPath(dir, "cgroup")), "/"),
	}
}

// interpreters run someone else's program, so their own name says little.
// inline lists the flag letters followed by program text instead of a file.
var interpreters = []struct {
	name   *regexp.Regexp
	inline string
}{
	{regexp.MustCompile(`^(ba|da|z|k)?sh$`), "c"},
	{regexp.MustCompile(`^python[\d.]*$`), "c"},
	{regexp.MustCompile(`^(perl|ruby)[\d.]*$`), "eE"},
	{regexp.MustCompile(`^(node|nodejs|bun|deno)$`), "ep"},
	{regexp.MustCompile(`^php[\d.]*$`), "r"},
	{regexp.MustCompile(`^java$`), ""},
}

// processName completes the kernel's 15-character name and adds the script an
// interpreter runs, as in "node server.js". Other arguments never leave the
// machine: they can hold passwords.
func processName(comm string, args []string) string {
	if args[0] == "" { // a kernel thread, often one per core: "kworker/3:1-events"
		name, _, _ := strings.Cut(comm, "/")
		return name
	}
	// Some daemons put a whole status line here ("nginx: worker process").
	title, _, _ := strings.Cut(args[0], " ")
	exe := strings.TrimPrefix(path.Base(strings.TrimSuffix(title, ":")), "-")
	for _, i := range interpreters {
		if i.name.MatchString(exe) {
			return strings.TrimSpace(exe + " " + scriptName(args[1:], i.inline))
		}
	}
	const commLen = 15
	if len(comm) == commLen && strings.HasPrefix(exe, comm) {
		return exe
	}
	// A name with spaces was set by the program and may quote its arguments
	// ("mongosh mongodb://user:pa"). Installers name some binaries by version.
	if name, _, titled := strings.Cut(comm, " "); titled {
		if exe != "" && !strings.ContainsAny(exe[:1], "0123456789") {
			return exe
		}
		return name
	}
	return comm
}

func scriptName(args []string, inline string) string {
	for _, arg := range args {
		long := strings.HasPrefix(arg, "--")
		switch {
		case strings.HasPrefix(arg, "--eval"), strings.HasPrefix(arg, "--print"),
			!long && strings.HasPrefix(arg, "-") && strings.ContainsAny(arg, inline):
			return ""
		case arg == "", arg == "run", strings.HasPrefix(arg, "-"):
			continue
		}
		return path.Base(arg)
	}
	return ""
}

var (
	dockerCgroup  = regexp.MustCompile(`docker[-/]([0-9a-f]{64})`)
	proxmoxCgroup = regexp.MustCompile(`/(lxc|qemu\.slice)/(\d+)`)
)

// containerOf names the Docker container or Proxmox VE guest a cgroup belongs
// to, "" for the host's own processes.
func containerOf(cgroup, root string) string {
	if m := dockerCgroup.FindStringSubmatch(cgroup); m != nil {
		daemon := struct {
			DataRoot string `json:"data-root"`
		}{"/var/lib/docker"}
		readJSON(&daemon, root, "etc/docker/daemon.json")
		var container struct{ Name string }
		readJSON(&container, root, daemon.DataRoot, "containers", m[1], "config.v2.json")
		return cmp.Or(strings.TrimPrefix(container.Name, "/"), m[1][:12])
	}
	if m := proxmoxCgroup.FindStringSubmatch(cgroup); m != nil {
		if m[1] == "lxc" {
			return "CT " + m[2]
		}
		return "VM " + m[2]
	}
	return ""
}

// readJSON leaves v alone when the file is missing or malformed.
func readJSON(v any, elem ...string) {
	if b, err := os.ReadFile(filepath.Join(elem...)); err == nil {
		_ = json.Unmarshal(b, v)
	}
}

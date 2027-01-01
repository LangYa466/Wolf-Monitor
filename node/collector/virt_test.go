package collector

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHypervisor(t *testing.T) {
	cases := []struct {
		guest  bool
		vendor string
		want   string
	}{
		{false, "", ""},
		{false, "KVMKVMKVM", ""}, // a host with kvm loaded is still bare metal
		{true, "KVMKVMKVM", "kvm"},
		{true, "TCGTCGTCGTCG", "qemu"},
		{true, "Microsoft Hv", "microsoft"},
		{true, "VMwareVMware", "vmware"},
		{true, "XenVMMXenVMM", "xen"},
		{true, "VBoxVBoxVBox", "oracle"},
		{true, "SomethingNew", "vm-other"},
	}
	for _, c := range cases {
		if got := hypervisor(c.guest, c.vendor); got != c.want {
			t.Errorf("hypervisor(%v, %q) = %q, want %q", c.guest, c.vendor, got, c.want)
		}
	}
}

func TestContainerRuntime(t *testing.T) {
	id := strings.Repeat("0123456789abcdef", 4)
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"bare metal or VM", map[string]string{"proc/self/cgroup": "0::/system.slice/wolf-node.service\n"}, ""},
		{"host that runs docker", map[string]string{"proc/self/cgroup": "0::/system.slice/docker.service\n"}, ""},
		{"docker marker", map[string]string{".dockerenv": "", "proc/self/cgroup": "0::/\n"}, "docker"},
		{"docker cgroup", map[string]string{"proc/self/cgroup": "0::/system.slice/docker-" + id + ".scope\n12:cpu:/docker/" + id + "\n"}, "docker"},
		{"podman marker", map[string]string{"run/.containerenv": "", "proc/self/cgroup": "0::/\n"}, "podman"},
		{"podman cgroup", map[string]string{"proc/self/cgroup": "0::/machine.slice/libpod-" + id + ".scope\n"}, "podman"},
		{"kubernetes", map[string]string{"proc/self/cgroup": "0::/kubepods.slice/kubepods-pod0a1b2c3d_0a1b_0a1b_0a1b_0a1b2c3d4e5f.slice/x\n"}, "kubernetes"},
		{"lxc", map[string]string{"proc/self/cgroup": "11:memory:/lxc/web\n"}, "lxc"},
	}
	for _, c := range cases {
		root := t.TempDir()
		writeFiles(t, root, c.files)
		if got := containerRuntime(root); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

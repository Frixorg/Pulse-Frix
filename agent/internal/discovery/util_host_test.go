package discovery

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHostNameIsTheHosts(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "etc"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "etc/hostname"), []byte("vps-1\n"), 0o644)
	t.Setenv("PULSE_ROOTFS", root)
	if got := HostName(); got != "vps-1" {
		t.Errorf("host name = %q", got)
	}
	t.Setenv("PULSE_ROOTFS", t.TempDir())
	own, _ := os.Hostname()
	if got := HostName(); got != own {
		t.Errorf("without the file: %q, want %q", got, own)
	}
}

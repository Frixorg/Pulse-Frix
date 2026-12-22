package secretbox

import (
	"bytes"
	"strings"
	"testing"
)

func TestBox(t *testing.T) {
	if _, err := New("short", "p"); err != ErrNoSecret {
		t.Fatalf("short secret: %v", err)
	}
	secret := strings.Repeat("a", 32)
	b, _ := New(secret, "p")
	sealed, err := b.Seal([]byte("key"), "org/srv")
	if err != nil || bytes.Contains(sealed, []byte("key")) {
		t.Fatalf("seal: %q %v", sealed, err)
	}
	if got, err := b.Open(sealed, "org/srv"); err != nil || string(got) != "key" {
		t.Fatalf("open: %q %v", got, err)
	}
	if _, err := b.Open(sealed, "org/other"); err != ErrOpen {
		t.Error("opened for another owner")
	}
	if other, _ := New(secret, "q"); other != nil {
		if _, err := other.Open(sealed, "org/srv"); err != ErrOpen {
			t.Error("opened for another purpose")
		}
	}
	if _, err := b.Open(sealed[:5], "org/srv"); err != ErrOpen {
		t.Error("opened a truncated value")
	}
}

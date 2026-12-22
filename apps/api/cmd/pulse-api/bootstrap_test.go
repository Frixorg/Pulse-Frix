package main

import (
	"io"
	"log/slog"
	"testing"

	"github.com/frix-me/pulse/api/internal/store"
)

// Changing the email in Settings and then restarting the server used to bring
// the .env login back as a second, empty account that asks to connect a server.
func TestRestartAfterEmailChangeAddsNoSecondAccount(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "correct-horse-battery-9")
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	st := store.NewMemory()

	bootstrapOwner(st, log)
	u, m, err := st.FindLoginByEmail("admin@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateUserEmail(m.OrgID, u.ID, "me@example.com"); err != nil {
		t.Fatal(err)
	}

	bootstrapOwner(st, log) // the restart
	if n, _ := st.CountUsers(); n != 1 {
		t.Fatalf("restart left %d accounts, want 1", n)
	}
	if _, _, err := st.FindLoginByEmail("me@example.com"); err != nil {
		t.Fatalf("the changed email no longer signs in: %v", err)
	}
}

//go:build pgx

package store

import (
	"os"
	"testing"
)

// Needs a throwaway database:
//
//	PULSE_TEST_DATABASE_URL=postgres://... go test -tags pgx ./internal/store
func TestPostgresMergeAccounts(t *testing.T) {
	url := os.Getenv("PULSE_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("PULSE_TEST_DATABASE_URL is not set")
	}
	st, err := NewPostgres(url)
	if err != nil {
		t.Fatal(err)
	}
	// Twice: every start applies the schema again.
	for i := 0; i < 2; i++ {
		if err := st.Migrate(); err != nil {
			t.Fatal(err)
		}
	}
	testMergeAccounts(t, st)
}

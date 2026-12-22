package release

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEmbeddedReleases(t *testing.T) {
	all := All()
	for i, r := range all {
		if r.Date == "" || len(r.Changes) == 0 {
			t.Errorf("%s needs a date and changes", r.Version)
		}
		if i > 0 && !Newer(all[i-1].Version, r.Version) {
			t.Errorf("%s must come after %s: newest first", all[i-1].Version, r.Version)
		}
	}
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"0.10.0", "0.9.9", true}, {"0.2.0", "0.2.0", false}, {"0.1.0", "0.2.0", false},
		{"0.2.0", "", true}, {"0.2.0", "0.1.0-dev", true}, {"", "0.2.0", false}, {"", "", false},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q,%q) = %v", c.a, c.b, got)
		}
	}
}

func TestCheckerKeepsTheLastAnswer(t *testing.T) {
	body, calls := `[{"version":"9.0.0","date":"x","changes":["y"]}]`, 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		_, _ = w.Write([]byte(body))
	}))
	defer ts.Close()
	c := NewChecker(ts.URL)
	for range 3 {
		if all, _, err := c.Latest(context.Background(), false); err != nil || all[0].Version != "9.0.0" {
			t.Fatalf("latest = %v, %v", all, err)
		}
	}
	if calls != 1 {
		t.Errorf("asked %d times, want 1", calls)
	}
	body = "<html>not json"
	if all, _, err := c.Latest(context.Background(), true); err == nil || len(all) != 1 {
		t.Errorf("a bad answer must report an error and keep the old list; got %v, %v", all, err)
	}
	if all, _, _ := NewChecker("").Latest(context.Background(), true); all != nil {
		t.Error("a disabled checker asked")
	}
}

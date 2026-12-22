package httpx

import (
	"strings"
	"testing"
)

func TestPreferencesFollowTheAccount(t *testing.T) {
	ts, _ := newTestServer(t)
	defer ts.Close()
	phone, laptop := loginClient(t, ts.URL), loginClient(t, ts.URL)

	if code, body := phone("GET", "/account/preferences", ""); code != 200 || strings.TrimSpace(body) != "{}" {
		t.Fatalf("new account: %d %s", code, body)
	}
	if code, body := phone("PATCH", "/account/preferences", `{"domains-view":"table","stack-groups":{"order":["a"]}}`); code != 200 {
		t.Fatalf("save: %d %s", code, body)
	}
	// The other device sees it, and changing one thing there leaves the rest.
	if code, _ := laptop("PATCH", "/account/preferences", `{"domains-view":null,"range":"24h"}`); code != 200 {
		t.Fatal("second device could not save")
	}
	_, body := phone("GET", "/account/preferences", "")
	if strings.Contains(body, "domains-view") || !strings.Contains(body, `"range":"24h"`) || !strings.Contains(body, `"order":["a"]`) {
		t.Fatalf("merge: %s", body)
	}

	for _, bad := range []string{``, `[]`, `{}`, `{"Bad Key":1}`, `{"a":"` + strings.Repeat("x", maxPreferenceBody) + `"}`} {
		if code, _ := phone("PATCH", "/account/preferences", bad); code < 400 {
			t.Errorf("accepted %.30q", bad)
		}
	}
}

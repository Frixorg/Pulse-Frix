package httpx

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSessionsCanBeListedAndRevoked(t *testing.T) {
	ts, _ := newTestServer(t)
	defer ts.Close()
	first, second := loginClient(t, ts.URL), loginClient(t, ts.URL)

	_, body := first("GET", "/account/sessions", "")
	var page struct{ Data []sessionView }
	_ = json.Unmarshal([]byte(body), &page)
	if len(page.Data) != 2 || page.Data[0].Current == page.Data[1].Current {
		t.Fatalf("want two sessions, one current: %s", body)
	}
	if code, body := first("DELETE", "/account/sessions/others", ""); code != 200 || !strings.Contains(body, `"revoked":1`) {
		t.Fatalf("revoke: %d %s", code, body)
	}
	if code, _ := second("GET", "/auth/session", ""); code != 401 {
		t.Fatalf("revoked session still works: %d", code)
	}
	if code, _ := first("GET", "/auth/session", ""); code != 200 {
		t.Fatalf("current session was signed out: %d", code)
	}
}

func TestAvatarFollowsTheProvider(t *testing.T) {
	s, _, st, _ := newTelegramTest(t)
	s.fetchAvatar = func(_ context.Context, url string) ([]byte, string, error) { return []byte(url), "image/png", nil }
	user, mem, err := st.UpsertOIDCUser("telegram", "42", "", "Ada", "https://cdn.example/1.png")
	if err != nil {
		t.Fatal(err)
	}
	// A later sign-in without a photo keeps the last one; a new photo replaces it.
	_, _, _ = st.UpsertOIDCUser("telegram", "42", "", "Ada", "")
	_, _, _ = st.UpsertOIDCUser("telegram", "42", "", "Ada", "https://cdn.example/2.png")

	rec := httptest.NewRecorder()
	if err := s.issueSession(rec, httptest.NewRequest("GET", "/", nil), mem.OrgID, user.ID); err != nil {
		t.Fatal(err)
	}
	get := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", path, nil)
		req.AddCookie(rec.Result().Cookies()[0])
		out := httptest.NewRecorder()
		s.Handler().ServeHTTP(out, req)
		return out
	}
	var sess struct {
		Name      string `json:"name"`
		AvatarURL string `json:"avatar_url"`
	}
	body := get("/api/v1/auth/session").Body.String()
	_ = json.Unmarshal([]byte(body), &sess)
	if sess.Name != "Ada" || sess.AvatarURL == "" || strings.Contains(body, "cdn.example") {
		t.Fatalf("session payload: %s", body)
	}
	if out := get(sess.AvatarURL); out.Code != http.StatusOK || out.Body.String() != "https://cdn.example/2.png" {
		t.Fatalf("avatar: %d %s", out.Code, out.Body)
	}
	if _, _, err := fetchAvatar(context.Background(), "http://127.0.0.1/x.png"); err == nil {
		t.Fatal("avatar fetch reached an internal address")
	}
}

func TestPublishedDatabaseContainerIsListedOnce(t *testing.T) {
	s := &Server{}
	snap := &agentSnapshot{Resources: []agentResource{
		{Type: "database", ID: "db:postgresql:5432", Name: "postgresql", DetectedBy: "databases",
			Ports: []agentPort{{Host: 5432}}, Attributes: map[string]any{"engine": "postgresql", "exposure": "public"}},
		{Type: "docker_container", ID: "container:aaa", Name: "shop-db-1", Status: "running",
			Ports: []agentPort{{Host: 5432, Container: 5432}}, Attributes: map[string]any{"image": "postgres:16", "memory_bytes": 10.0}},
		{Type: "docker_container", ID: "container:bbb", Name: "blog-db-1", Status: "running",
			Attributes: map[string]any{"image": "postgres:15"}},
	}}
	got := s.databases(snap)
	if len(got) != 2 {
		t.Fatalf("want 2 databases, got %d: %+v", len(got), got)
	}
	if got[0].Name != "shop-db-1" || got[0].Attributes["exposure"] != "public" || got[0].Attributes["memory_bytes"] != 10.0 {
		t.Fatalf("port and container views were not merged: %+v", got[0])
	}
}

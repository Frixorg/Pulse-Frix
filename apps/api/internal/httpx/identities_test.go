package httpx

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/frix-me/pulse/api/internal/auth"
	"github.com/frix-me/pulse/api/internal/config"
	"github.com/frix-me/pulse/api/internal/model"
	"github.com/frix-me/pulse/api/internal/store"
)

// oidcRig is a Pulse Cloud with two identity providers. Like the real ones,
// "google" shares an email address and "telegram" does not.
type oidcRig struct {
	s  *Server
	st *store.Memory
	ts *httptest.Server
}

func newOIDCRig(t *testing.T) *oidcRig {
	t.Helper()
	idp := http.NewServeMux()
	var issuer *httptest.Server
	idp.HandleFunc("GET /{p}/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		base := issuer.URL + "/" + r.PathValue("p")
		_ = json.NewEncoder(w).Encode(map[string]string{"authorization_endpoint": base + "/auth", "token_endpoint": base + "/token"})
	})
	idp.HandleFunc("POST /{p}/token", func(w http.ResponseWriter, r *http.Request) {
		// The code is the subject.
		claims := map[string]any{"sub": r.FormValue("code"), "name": "Ada"}
		if r.PathValue("p") == "google" {
			claims["email"], claims["email_verified"] = r.FormValue("code")+"@example.com", true
		}
		raw, _ := json.Marshal(claims)
		_ = json.NewEncoder(w).Encode(map[string]string{"id_token": "h." + base64.RawURLEncoding.EncodeToString(raw) + ".s"})
	})
	issuer = httptest.NewServer(idp)
	t.Cleanup(issuer.Close)

	cfg := config.Load()
	cfg.Env, cfg.Mode, cfg.SessionSecret = "development", "cloud", strings.Repeat("s", 40)
	cfg.OIDC = []config.OIDCProvider{{Name: "google", Issuer: issuer.URL + "/google"}, {Name: "telegram", Issuer: issuer.URL + "/telegram"}}
	g := &oidcRig{st: store.NewMemory()}
	g.s = New(cfg, g.st, slog.New(slog.NewTextHandler(discard{}, nil)))
	g.ts = httptest.NewServer(g.s.Handler())
	t.Cleanup(g.ts.Close)
	return g
}

// device is a browser with its own cookies.
type device struct {
	t *testing.T
	g *oidcRig
	c *http.Client
}

func (g *oidcRig) device(t *testing.T) *device {
	jar, _ := cookiejar.New(nil)
	return &device{t, g, &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (d *device) do(method, path, body string) (int, string, string) {
	d.t.Helper()
	req, _ := http.NewRequest(method, d.g.ts.URL+"/api/v1"+path, strings.NewReader(body))
	resp, err := d.c.Do(req)
	if err != nil {
		d.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b), resp.Header.Get("Location")
}

func stateOf(t *testing.T, authURL string) string {
	t.Helper()
	u, err := url.Parse(authURL)
	if err != nil || u.Query().Get("state") == "" {
		t.Fatalf("no state in %q", authURL)
	}
	return u.Query().Get("state")
}

func (d *device) signIn(provider, subject string) {
	d.t.Helper()
	_, _, to := d.do("GET", "/auth/"+provider+"/start", "")
	if _, _, to = d.do("GET", "/auth/"+provider+"/callback?code="+subject+"&state="+stateOf(d.t, to), ""); to != "/app" {
		d.t.Fatalf("sign-in ended at %q", to)
	}
}

func (d *device) startLink(provider string) (state string) {
	d.t.Helper()
	code, body, _ := d.do("POST", "/account/identities/"+provider, "")
	var out struct{ URL string }
	_ = json.Unmarshal([]byte(body), &out)
	if code != 200 {
		d.t.Fatalf("link start: %d %s", code, body)
	}
	return stateOf(d.t, out.URL)
}

func (d *device) link(provider, subject string) url.Values {
	d.t.Helper()
	_, _, to := d.do("GET", "/auth/"+provider+"/callback?code="+subject+"&state="+d.startLink(provider), "")
	u, _ := url.Parse(to)
	if u.Path != "/app/settings" {
		d.t.Fatalf("link ended at %q", to)
	}
	return u.Query()
}

func (d *device) servers() int {
	d.t.Helper()
	_, body, _ := d.do("GET", "/servers", "")
	var page struct{ Data []model.Server }
	if json.Unmarshal([]byte(body), &page) != nil {
		d.t.Fatalf("servers: %s", body)
	}
	return len(page.Data)
}

func (g *oidcRig) org(t *testing.T, provider, subject string) model.Membership {
	t.Helper()
	_, mem, err := g.st.FindIdentity(provider, subject)
	if err != nil {
		t.Fatal(err)
	}
	return *mem
}

// The reported problem: a server added on one device is missing on the next,
// where the same person happened to use the other sign-in button.
func TestLinkingBringsServersToTheOtherDevice(t *testing.T) {
	g := newOIDCRig(t)
	laptop, phone := g.device(t), g.device(t)
	laptop.signIn("google", "ada")
	home := g.org(t, "google", "ada")
	srv, agent, err := g.s.registerAgent(home.OrgID, "KEY", "1.0", "web", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if code, body, _ := laptop.do("PUT", "/servers/"+srv.ID+"/ssh/login",
		`{"host":"h","username":"root","private_key":"-----BEGIN OPENSSH PRIVATE KEY-----"}`); code != 200 {
		t.Fatalf("save login: %d %s", code, body)
	}

	phone.signIn("telegram", "42")
	if n := phone.servers(); n != 0 {
		t.Fatalf("separate accounts must not see each other's servers, got %d", n)
	}
	if q := phone.link("google", "ada"); q.Get("linked") != "1" {
		t.Fatalf("link result: %v", q)
	}
	if n := phone.servers(); n != 1 {
		t.Fatalf("phone sees %d servers after linking", n)
	}
	if n := laptop.servers(); n != 1 {
		t.Fatalf("laptop lost its session or its servers: %d", n)
	}
	// The agent keeps its credential, so nothing has to run on the server.
	now := g.org(t, "telegram", "42")
	if a, err := g.st.GetAgentByAgentID(agent.AgentID); err != nil || a.OrgID != now.OrgID {
		t.Fatalf("agent did not move: %+v %v", a, err)
	}
	// The saved SSH key still opens under its new owner.
	p := &auth.Principal{OrgID: now.OrgID, UserID: now.UserID}
	if c, problem := g.s.sshCredentials(p, srv.ID, &sshOpenRequest{AuthMethod: "account", Host: "evil"}); problem != "" || c.Host != "h" || c.PrivateKey == "" {
		t.Fatalf("saved login after the move: %+v %q", c, problem)
	}
	// Either button opens the same account from now on.
	for _, id := range [][2]string{{"google", "ada"}, {"telegram", "42"}} {
		d := g.device(t)
		d.signIn(id[0], id[1])
		if n := d.servers(); n != 1 {
			t.Fatalf("%s sees %d servers", id[0], n)
		}
	}
	if q := phone.link("google", "ada"); q.Get("linked") != "0" {
		t.Fatalf("linking twice: %v", q)
	}
}

func TestLinkingAnUnusedSignIn(t *testing.T) {
	g := newOIDCRig(t)
	d := g.device(t)
	d.signIn("google", "ada")
	if q := d.link("telegram", "42"); q.Get("linked") != "0" {
		t.Fatalf("link: %v", q)
	}
	if g.org(t, "telegram", "42") != g.org(t, "google", "ada") {
		t.Fatal("the two sign-ins open different accounts")
	}
}

// A callback prepared by one account must not work in anybody else's browser.
func TestLinkIsBoundToTheAccountThatStartedIt(t *testing.T) {
	g := newOIDCRig(t)
	attacker, victim, nobody := g.device(t), g.device(t), g.device(t)
	attacker.signIn("telegram", "666")
	victim.signIn("google", "ada")
	for _, d := range []*device{victim, nobody} {
		_, _, to := d.do("GET", "/auth/google/callback?code=ada&state="+attacker.startLink("google"), "")
		if to != "/login?error=link_expired" {
			t.Fatalf("foreign link was accepted: %q", to)
		}
	}
	if g.org(t, "google", "ada") == g.org(t, "telegram", "666") {
		t.Fatal("accounts were merged")
	}
	if code, _, _ := nobody.do("POST", "/account/identities/google", ""); code != 401 {
		t.Fatalf("linking without a session: %d", code)
	}
}

func TestConsoleLoginIsPrivateAndNeverReturned(t *testing.T) {
	g := newOIDCRig(t)
	ada, eve := g.device(t), g.device(t)
	ada.signIn("google", "ada")
	eve.signIn("google", "eve")
	srv, _, _ := g.s.registerAgent(g.org(t, "google", "ada").OrgID, "KEY", "1.0", "web", time.Now())
	path := "/servers/" + srv.ID + "/ssh/login"
	body := `{"host":"h","port":2222,"username":"root","private_key":"-----BEGIN OPENSSH PRIVATE KEY-----SECRET"}`

	if code, _, _ := eve.do("PUT", path, body); code != 404 {
		t.Fatalf("saved a login on somebody else's server: %d", code)
	}
	if code, out, _ := ada.do("PUT", path, body); code != 200 || strings.Contains(out, "SECRET") {
		t.Fatalf("save: %d %s", code, out)
	}
	if _, out, _ := ada.do("GET", path, ""); !strings.Contains(out, `"port":2222`) || strings.Contains(out, "PRIVATE") {
		t.Fatalf("get: %s", out)
	}
	if _, out, _ := eve.do("GET", path, ""); !strings.Contains(out, `"login":null`) {
		t.Fatalf("another account sees the login: %s", out)
	}
	if code, _, _ := ada.do("DELETE", path, ""); code != 200 {
		t.Fatal("could not forget the login")
	}
	if _, out, _ := ada.do("GET", path, ""); !strings.Contains(out, `"login":null`) {
		t.Fatalf("login survived: %s", out)
	}
}

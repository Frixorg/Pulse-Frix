package scanner

import (
	"context"
	"html"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

// findCheck returns a check definition by id, or fails the test.
func findCheck(t *testing.T, id string) checkDef {
	t.Helper()
	for _, d := range registry() {
		if d.meta.ID == id {
			return d
		}
	}
	t.Fatalf("check %q not in registry", id)
	return checkDef{}
}

// runDirect invokes a single check against an input, collecting its findings.
// It bypasses the manager/SSRF client so active checks can hit an httptest
// server on loopback.
func runDirect(t *testing.T, id string, in *Input) []Finding {
	t.Helper()
	d := findCheck(t, id)
	var out []Finding
	emit := func(f Finding) {
		f.CheckID = d.meta.ID
		if f.Category == "" {
			f.Category = d.meta.Category
		}
		out = append(out, f)
	}
	d.run(context.Background(), in, emit, func(string, string) {})
	return out
}

func TestPassiveFindsPublicDatabase(t *testing.T) {
	in := &Input{
		ServerID: "srv_1",
		Resources: []Resource{
			{Type: "database", Name: "postgres", Attributes: map[string]any{"exposure": "public"}},
			{Type: "docker_container", Name: "app", Status: "running", Attributes: map[string]any{"privileged": true}},
		},
	}
	m := NewManager(nil)
	st := m.RunPassiveSync(in)

	if st.Status != ScanDone {
		t.Fatalf("status = %q, want done", st.Status)
	}
	if !hasFinding(st.Findings, "database-postgres") {
		t.Errorf("expected databases finding for public postgres")
	}
	if !hasFinding(st.Findings, "privileged") {
		t.Errorf("expected privileged-container finding")
	}
	// The check that produced a finding must be marked "issues".
	if statusOf(st.Checks, "databases") != StatusIssues {
		t.Errorf("databases check should be 'issues'")
	}
	// With nothing to look at a check has not passed; it was skipped.
	if statusOf(st.Checks, "docker-api") != StatusSkipped {
		t.Errorf("docker-api should be skipped when no ports are known")
	}
	if statusOf(st.Checks, "docker-socket") != StatusPass {
		t.Errorf("docker-socket should pass")
	}
}

func TestActiveHeaderCookieBannerChecks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "nginx/1.21.0")
		http.SetCookie(w, &http.Cookie{Name: "sid", Value: "abc"}) // no Secure/HttpOnly/SameSite
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("<html><body>ok</body></html>"))
	}))
	defer srv.Close()

	in := &Input{
		Targets:    []Target{{URL: srv.URL, FQDN: "test.local", TLS: false}},
		httpClient: &http.Client{Timeout: 5 * time.Second},
	}

	if got := runDirect(t, "headers", in); !hasFinding(got, "headers") || !hasFinding(got, "content-policy") {
		t.Errorf("expected missing protections, got %+v", got)
	}
	if got := runDirect(t, "cookies", in); !hasFinding(got, "cookies") {
		t.Errorf("expected insecure-cookie finding, got %+v", got)
	}
	if got := runDirect(t, "banners", in); !hasFinding(got, "banners") {
		t.Errorf("expected version-banner finding, got %+v", got)
	}
}

func container(name string, attrs map[string]any, ports ...Port) Resource {
	return Resource{Type: "docker_container", Name: name, Status: "running", Attributes: attrs, Ports: ports}
}

func port(n int, proto, address, exposure, process string) Resource {
	return Resource{Type: "listening_port", Name: process, Ports: []Port{{Host: n, Protocol: proto, Address: address}},
		Attributes: map[string]any{"exposure": exposure, "process": process}}
}

// A site that shows a friendly page for every address, repeats the search text
// escaped and sets a language cookie has none of these problems.
func TestQuietOnAHealthySite(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("Server", "nginx")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		http.SetCookie(w, &http.Cookie{Name: "lang", Value: "en"})
		http.SetCookie(w, &http.Cookie{Name: "XSRF-TOKEN", Value: "x"})
		_, _ = w.Write([]byte("<html><body>Nothing found for " + html.EscapeString(r.URL.Query().Get("q")) + " KEY=1</body></html>"))
	}))
	defer srv.Close()
	for _, id := range []string{"exposed-files", "directory-listing", "script-injection", "database-errors", "open-redirect", "cors", "cookies", "headers", "banners"} {
		in := &Input{Targets: []Target{{URL: srv.URL, FQDN: "ok.local"}}, httpClient: srv.Client()}
		if got := runDirect(t, id, in); len(got) != 0 {
			t.Errorf("%s: false alarm %+v", id, got)
		}
	}
}

func TestFindsRealProblems(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if o := r.Header.Get("Origin"); o != "" {
			w.Header().Set("Access-Control-Allow-Origin", o)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
		}
		switch {
		case r.URL.Path == "/.env":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("APP_ENV=prod\nDB_PASSWORD=hunter2\n"))
		case r.URL.Path == "/files/":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<title>Index of /files/</title>"))
		case r.URL.Path != "/":
			http.NotFound(w, r)
		case strings.HasSuffix(q.Get("id"), "'"):
			_, _ = w.Write([]byte("You have an error in your SQL syntax"))
		default:
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<form><input type="password"></form>` + q.Get("q")))
		}
	}))
	defer srv.Close()
	for id, want := range map[string]string{
		"exposed-files": "files-secret", "directory-listing": "folders", "script-injection": "script-injection",
		"database-errors": "database-errors", "cors": "cors", "headers": "login-framed",
	} {
		in := &Input{Targets: []Target{{URL: srv.URL, FQDN: "bad.local"}}, httpClient: srv.Client()}
		got := runDirect(t, id, in)
		if !hasFinding(got, want) {
			t.Errorf("%s: want %s, got %+v", id, want, got)
		}
		for _, f := range got {
			if strings.Contains(f.Evidence+strings.Join(f.Affected, ""), "hunter2") {
				t.Errorf("%s: a secret ended up in the report", id)
			}
		}
	}
}

// A site that does not answer was not checked, so it must not count as fine.
func TestDeadSiteIsNotAPass(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	in := &Input{ServerID: "s", Targets: []Target{{URL: srv.URL, FQDN: "dead.local"}}, httpClient: &http.Client{Timeout: time.Second}}
	defs := selectChecks(ModeActive, nil)
	j := newJob(in, ModeActive, defs)
	NewManager(nil).run(j, in, defs)
	for _, c := range j.snapshot().Checks {
		if c.Status != StatusSkipped || c.Note == "" {
			t.Errorf("%s: %q %q, want skipped with a reason", c.ID, c.Status, c.Note)
		}
	}
}

func TestBadCertificate(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	in := &Input{Targets: []Target{{URL: srv.URL, FQDN: "tls.local", TLS: true}}, httpClient: &http.Client{Timeout: 5 * time.Second}}
	if got := runDirect(t, "certificates", in); !hasFinding(got, "certificates-bad") {
		t.Errorf("an untrusted certificate went unnoticed: %+v", got)
	}
}

func TestPorts(t *testing.T) {
	in := &Input{Resources: []Resource{
		port(443, "tcp", "0.0.0.0", "public", "nginx"),
		port(2222, "tcp", "0.0.0.0", "public", "sshd"),
		port(48211, "udp", "0.0.0.0", "public", "chronyd"),
		port(3000, "tcp", "127.0.0.1", "local", "node"),
		port(8080, "tcp", "0.0.0.0", "public", "docker-proxy"),
		port(8080, "tcp", "::", "public", "docker-proxy"),
		port(9200, "tcp", "0.0.0.0", "public", "java"),
		container("web", map[string]any{"image": "web:1"}, Port{Host: 8080, Container: 80, Address: "0.0.0.0"}),
	}}
	got := runDirect(t, "ports", in)
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	if !reflect.DeepEqual(got[0].Affected, []string{"9200 · java"}) || !reflect.DeepEqual(got[1].Affected, []string{"8080 · web"}) {
		t.Errorf("affected: %v, %v", got[0].Affected, got[1].Affected)
	}
	if !strings.Contains(got[1].Fix.Code, "127.0.0.1:8080:80") {
		t.Errorf("fix: %s", got[1].Fix.Code)
	}
}

func TestSSHLogin(t *testing.T) {
	ssh := func(a map[string]any) *Input {
		return &Input{Resources: []Resource{{Type: "ssh_config", Name: "sshd", Attributes: a}}}
	}
	for want, a := range map[string]map[string]any{
		"":                  {"password_login_available": false, "permit_root_login": "prohibit-password"},
		"ssh-root":          {"password_login_available": false, "permit_root_login": "yes"},
		"ssh-password":      {"password_login_available": true, "permit_root_login": "no"},
		"ssh-root-password": {"password_login_available": true, "permit_root_login": "yes"},
	} {
		got := runDirect(t, "ssh-login", ssh(a))
		if want == "" && len(got) != 0 || want != "" && (len(got) != 1 || got[0].ID != want) {
			t.Errorf("want %q, got %+v", want, got)
		}
	}
}

func TestContainerChecks(t *testing.T) {
	in := &Input{HostMemory: 8e9, Resources: []Resource{
		container("free", map[string]any{"memory_limit": 8e9, "image": "nginx"}),
		container("held", map[string]any{"memory_limit": 5e8, "image": "nginx:1.27"}),
		container("built", map[string]any{"image": "shop-api", "compose_project": "shop", "compose_service": "api"}),
		container("mail", map[string]any{"image": "mailer:2", "blank_password": true}),
	}}
	mem := runDirect(t, "memory-limits", in)
	if len(mem) != 1 || !reflect.DeepEqual(mem[0].Affected, []string{"free"}) {
		t.Errorf("memory: %+v", mem)
	}
	img := runDirect(t, "images", in)
	if len(img) != 1 || !reflect.DeepEqual(img[0].Affected, []string{"nginx"}) {
		t.Errorf("images: %+v", img)
	}
	if got := runDirect(t, "passwords", in); len(got) != 0 {
		t.Errorf("an unused mail password is not a finding: %+v", got)
	}
}

func TestFloating(t *testing.T) {
	for img, want := range map[string]bool{
		"nginx": true, "nginx:latest": true, "localhost:5000/app": true, "nginx:1.27": false,
		"localhost:5000/app:2": false, "nginx@sha256:abc": false, "sha256:abc": false, "0a1b2c3d4e5f": false, "": false,
	} {
		if floating(img) != want {
			t.Errorf("floating(%q) = %v", img, !want)
		}
	}
}

func TestActiveChecksSkippedWithoutTargets(t *testing.T) {
	in := &Input{ServerID: "srv_2"}
	m := NewManager(nil)
	id := m.StartScan(in, ModeActive, nil)

	// Wait for the background scan to finish.
	deadline := time.Now().Add(5 * time.Second)
	var st ScanState
	for time.Now().Before(deadline) {
		s, ok := m.Get(id)
		if ok && s.Status == ScanDone {
			st = s
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if st.Status != ScanDone {
		t.Fatalf("scan did not finish; status=%q", st.Status)
	}
	if len(st.Findings) != 0 {
		t.Errorf("active scan with no targets should produce no findings, got %d", len(st.Findings))
	}
	for _, c := range st.Checks {
		if c.Kind == KindActive && c.Status != StatusSkipped {
			t.Errorf("active check %q should be skipped without targets, got %q", c.ID, c.Status)
		}
	}
}

func TestSqlErrorSignature(t *testing.T) {
	if sqlErrorSignature("... You have an error in your SQL syntax ...") == "" {
		t.Errorf("expected a MySQL signature match")
	}
	if sqlErrorSignature("perfectly normal page") != "" {
		t.Errorf("did not expect a match on clean content")
	}
}

func hasFinding(fs []Finding, id string) bool {
	for _, f := range fs {
		if f.ID == id {
			return true
		}
	}
	return false
}

func statusOf(cs []Check, id string) string {
	for _, c := range cs {
		if c.ID == id {
			return c.Status
		}
	}
	return ""
}

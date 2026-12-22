package scanner

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// maxBody caps how much of a response body we read into memory per probe.
const maxBody = 128 << 10 // 128 KiB

// sitesAtOnce is how many sites a check looks at in parallel.
const sitesAtOnce = 6

// httpResult is a captured HTTP response (headers + a bounded body snippet).
// FinalURL is the URL after any redirects the safe client followed, which lets
// checks reason about redirect targets without an unguarded no-follow client.
type httpResult struct {
	Status   int
	Header   http.Header
	Body     string
	Cookies  []*http.Cookie
	FinalURL string
	TLS      *tls.ConnectionState
	Err      error
}

// doReq performs one safe HTTP request. The client is the SSRF-guarded client,
// so only public hosts are reachable; internal targets fail closed.
func (in *Input) doReq(ctx context.Context, method, rawURL string, headers map[string]string) *httpResult {
	if in.httpClient == nil {
		return &httpResult{Err: fmt.Errorf("no http client")}
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, nil)
	if err != nil {
		return &httpResult{Err: err}
	}
	req.Header.Set("User-Agent", "PulseFrix-SecurityScanner/1.0 (+non-destructive)")
	req.Header.Set("Accept", "text/html,*/*;q=0.8")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := in.httpClient.Do(req)
	if err != nil {
		return &httpResult{Err: err}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	final := rawURL
	if resp.Request != nil && resp.Request.URL != nil {
		final = resp.Request.URL.String()
	}
	return &httpResult{
		Status: resp.StatusCode, Header: resp.Header, Body: string(body),
		Cookies: resp.Cookies(), FinalURL: final, TLS: resp.TLS,
	}
}

func (r *httpResult) html() bool { return strings.Contains(r.Header.Get("Content-Type"), "html") }

// front fetches a site's front page once per scan.
func (in *Input) front(ctx context.Context, t Target) *httpResult {
	in.mu.Lock()
	r := in.pages[t.URL]
	in.mu.Unlock()
	if r != nil {
		return r
	}
	r = in.doReq(ctx, http.MethodGet, t.URL+"/", nil)
	if ctx.Err() != nil {
		return r // says nothing about the site
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	if in.pages == nil {
		in.pages = map[string]*httpResult{}
	}
	in.pages[t.URL] = r
	return r
}

// eachSite calls fn for every site that answers, a few at a time, and returns
// how many did. A site that only redirects to another one is looked at once,
// under the name visitors end up on; one that leads to somebody else's site is
// left out. fn's results come back in the order of the sites.
func eachSite[T any](ctx context.Context, in *Input, fn func(host string, t Target, front *httpResult) []T) (int, []T) {
	fronts := make([]*httpResult, len(in.Targets))
	parallel(len(in.Targets), func(i int) { fronts[i] = in.front(ctx, in.Targets[i]) })

	own := map[string]bool{}
	for _, t := range in.Targets {
		own[strings.ToLower(t.FQDN)] = true
	}
	var pick []int
	seen := map[string]bool{}
	for i, f := range fronts {
		if f.Err != nil {
			continue
		}
		host := hostname(f.FinalURL)
		if len(in.Targets) > 0 && host != hostname(in.Targets[i].URL) && !own[host] {
			continue
		}
		if key := hostOf(f.FinalURL); !seen[key] {
			seen[key] = true
			pick = append(pick, i)
		}
	}
	out := make([][]T, len(pick))
	parallel(len(pick), func(n int) {
		f := fronts[pick[n]]
		u, _ := url.Parse(f.FinalURL)
		t := in.Targets[pick[n]]
		host := hostname(f.FinalURL)
		if host != hostname(t.URL) {
			t = Target{URL: u.Scheme + "://" + u.Host, FQDN: host, TLS: u.Scheme == "https"}
		} else if u.Scheme == "https" {
			t.URL, t.TLS = "https://"+u.Host, true
		}
		out[n] = fn(t.FQDN, t, f)
	})
	var all []T
	for _, o := range out {
		all = append(all, o...)
	}
	return len(pick), all
}

func parallel(n int, fn func(int)) {
	var wg sync.WaitGroup
	slots := make(chan struct{}, sitesAtOnce)
	for i := 0; i < n; i++ {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			fn(i)
		}()
	}
	wg.Wait()
}

func marker() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "pulse" + hex.EncodeToString(b)
}

func hostOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	return strings.ToLower(u.Host)
}

func hostname(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	return strings.ToLower(u.Hostname())
}

const noSites = "No public site answered"

// activeChecks are safe, read-shaped HTTP probes against the server's own public
// endpoints. None of them attempt destructive exploitation.
func activeChecks() []checkDef {
	return []checkDef{
		{
			meta: Check{ID: "certificates", Category: "encryption", Kind: KindActive, Name: "Certificates", OWASP: owaspA02,
				Description: "What each site really sends to browsers"},
			unit: "site", none: "No site with HTTPS was found", run: runCertificates,
		},
		{
			meta: Check{ID: "https", Category: "encryption", Kind: KindActive, Name: "Always HTTPS", OWASP: owaspA02,
				Description: "Plain HTTP visitors are sent to HTTPS"},
			unit: "site", none: noSites, run: runHTTPS,
		},
		{
			meta: Check{ID: "tls-versions", Category: "encryption", Kind: KindActive, Name: "Old TLS versions", OWASP: owaspA02,
				Description: "TLS 1.0 and 1.1 are refused"},
			unit: "site", none: "No site with HTTPS answered", run: runTLSVersions,
		},
		{
			meta: Check{ID: "exposed-files", Category: "websites", Kind: KindActive, Name: "Private files", OWASP: owaspA05,
				Description: "Secrets, backups and source code anyone could download"},
			unit: "site", none: noSites, run: runExposedFiles,
		},
		{
			meta: Check{ID: "directory-listing", Category: "websites", Kind: KindActive, Name: "Folder listings", OWASP: owaspA05,
				Description: "Folders that show everything inside them"},
			unit: "site", none: noSites, run: runDirectoryListing,
		},
		{
			meta: Check{ID: "script-injection", Category: "websites", Kind: KindActive, Name: "Script injection", OWASP: owaspA03,
				Description: "Text from the address that runs as code"},
			unit: "site", none: noSites, run: runReflected,
		},
		{
			meta: Check{ID: "database-errors", Category: "websites", Kind: KindActive, Name: "Database errors", OWASP: owaspA03,
				Description: "Input that reaches the database unfiltered"},
			unit: "site", none: noSites, run: runSQLErrors,
		},
		{
			meta: Check{ID: "open-redirect", Category: "websites", Kind: KindActive, Name: "Redirects", OWASP: owaspA01,
				Description: "Links to your site that lead elsewhere"},
			unit: "site", none: noSites, run: runOpenRedirect,
		},
		{
			meta: Check{ID: "cors", Category: "websites", Kind: KindActive, Name: "Access by other sites", OWASP: owaspA05,
				Description: "Which other sites may read yours for a signed-in visitor"},
			unit: "site", none: noSites, run: runCORS,
		},
		{
			meta: Check{ID: "cookies", Category: "websites", Kind: KindActive, Name: "Cookies", OWASP: owaspA05,
				Description: "Login cookies that could be stolen"},
			unit: "site", none: noSites, run: runCookies,
		},
		{
			meta: Check{ID: "headers", Category: "websites", Kind: KindActive, Name: "Browser protections", OWASP: owaspA05,
				Description: "Safety settings a site gives to the browser"},
			unit: "site", none: noSites, run: runHeaders,
		},
		{
			meta: Check{ID: "banners", Category: "websites", Kind: KindActive, Name: "Version numbers", OWASP: owaspA05,
				Description: "Software versions shown to everyone"},
			unit: "site", none: noSites, run: runBanners,
		},
	}
}

func certProblem(err error) string {
	var invalid x509.CertificateInvalidError
	var host x509.HostnameError
	var unknown x509.UnknownAuthorityError
	var verify *tls.CertificateVerificationError
	switch {
	case errors.As(err, &invalid) && invalid.Reason == x509.Expired:
		return "expired"
	case errors.As(err, &host):
		return "made for another name"
	case errors.As(err, &unknown):
		return "not from a trusted issuer"
	case errors.As(err, &invalid), errors.As(err, &verify):
		return "not valid"
	}
	return ""
}

func runCertificates(ctx context.Context, in *Input, emit emitFunc, log logFunc) int {
	type result struct {
		seen      bool
		bad, soon string
	}
	res := make([]result, len(in.Targets))
	parallel(len(in.Targets), func(i int) {
		t := in.Targets[i]
		if !t.TLS {
			return
		}
		f := in.front(ctx, t)
		if f.Err != nil {
			if why := certProblem(f.Err); why != "" {
				res[i] = result{seen: true, bad: t.FQDN + " · " + why}
			}
			return
		}
		if f.TLS == nil || len(f.TLS.PeerCertificates) == 0 || hostname(f.FinalURL) != strings.ToLower(t.FQDN) {
			res[i].seen = f.TLS != nil
			return
		}
		res[i].seen = true
		if days := int(time.Until(f.TLS.PeerCertificates[0].NotAfter).Hours() / 24); days < renewBy {
			res[i].soon = fmt.Sprintf("%s · %d days", t.FQDN, days)
		}
	})
	n := 0
	var bad, soon []string
	for _, r := range res {
		if r.seen {
			n++
		}
		if r.bad != "" {
			bad = append(bad, r.bad)
		}
		if r.soon != "" {
			soon = append(soon, r.soon)
		}
	}
	if len(bad) > 0 {
		log(LogError, strings.Join(bad, ", "))
		emit(Finding{
			ID: "certificates-bad", Severity: SeverityHigh, CWE: "CWE-295", Certain: true,
			Title: "Browsers refuse the certificate", Affected: bad,
			Detail:         "Visitors see a full-page warning instead of the site.",
			Recommendation: "Get a new certificate that covers this exact name, then reload the proxy.",
			Fix:            renewFix,
		})
	}
	if len(soon) > 0 {
		emit(Finding{
			ID: "certificates-soon", Severity: SeverityMedium, CWE: "CWE-298", Certain: true,
			Title: "A certificate is about to run out", Affected: soon,
			Detail:         "Automatic renewal happens around 30 days before the end, so it seems to have stopped.",
			Recommendation: "Try a renewal and read what it says.",
			Fix:            renewFix,
		})
	}
	return n
}

func runHTTPS(ctx context.Context, in *Input, emit emitFunc, log logFunc) int {
	plain := make([]string, len(in.Targets))
	none := make([]string, len(in.Targets))
	seen := make([]bool, len(in.Targets))
	parallel(len(in.Targets), func(i int) {
		t := in.Targets[i]
		r := in.doReq(ctx, http.MethodGet, "http://"+t.FQDN+"/", nil)
		if r.Err != nil {
			// Nothing listens on port 80, or it leads to HTTPS that fails on its
			// own: neither serves the site in the clear.
			seen[i] = in.front(ctx, t).Err == nil
			return
		}
		seen[i] = true
		if strings.HasPrefix(r.FinalURL, "https://") || r.Status >= 400 {
			return
		}
		if s := in.doReq(ctx, http.MethodGet, "https://"+t.FQDN+"/", nil); s.Err != nil {
			none[i] = t.FQDN
		} else {
			plain[i] = t.FQDN
		}
	})
	n := 0
	for _, s := range seen {
		if s {
			n++
		}
	}
	const why = "Anyone on the same network can read and change what is sent, passwords and cookies included."
	if list := compact(none); len(list) > 0 {
		emit(Finding{
			ID: "https-missing", Severity: SeverityHigh, CWE: "CWE-319", Certain: true,
			Title: "Sites without HTTPS", Affected: list, Detail: why,
			Recommendation: "Get a free certificate. Certbot also sets up the redirect.",
			Fix:            &Fix{Where: "On the server", Shell: true, Code: "sudo certbot --nginx -d " + list[0], Check: "curl -I https://" + list[0]},
		})
	}
	if list := compact(plain); len(list) > 0 {
		log(LogWarn, "no redirect to HTTPS on "+strings.Join(list, ", "))
		emit(Finding{
			ID: "https-redirect", Severity: SeverityMedium, CWE: "CWE-319", Certain: true,
			Title: "Sites also answer without encryption", Affected: list, Detail: why,
			Recommendation: "Send every plain HTTP visitor to the HTTPS address.",
			Fix: &Fix{Where: "nginx", Code: "server {\n  listen 80;\n  server_name " + strings.Join(list, " ") + ";\n  return 301 https://$host$request_uri;\n}",
				Check: "curl -I http://" + list[0]},
		})
	}
	return n
}

func compact(list []string) []string {
	var out []string
	for _, s := range list {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func runTLSVersions(ctx context.Context, in *Input, emit emitFunc, _ logFunc) int {
	if in.dial == nil {
		return 0
	}
	n := 0
	_, old := eachSite(ctx, in, func(host string, t Target, f *httpResult) []string {
		if f.TLS == nil {
			return nil
		}
		in.mu.Lock()
		n++
		in.mu.Unlock()
		conn, err := in.dial(ctx, "tcp", net.JoinHostPort(host, "443"))
		if err != nil {
			return nil
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(perReqTimeout))
		// Only the handshake: nothing is sent, so the certificate, which has its
		// own check, does not matter here.
		c := tls.Client(conn, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS10, MaxVersion: tls.VersionTLS11, InsecureSkipVerify: true}) //nolint:gosec
		if c.HandshakeContext(ctx) != nil {
			return nil
		}
		return []string{host}
	})
	if len(old) > 0 {
		emit(Finding{
			ID: "tls-old", Severity: SeverityLow, CWE: "CWE-326", Certain: true,
			Title: "Outdated TLS is still accepted", Affected: old,
			Detail:         "TLS 1.0 and 1.1 have known weaknesses, and no current browser uses them.",
			Recommendation: "Allow only TLS 1.2 and 1.3.",
			Fix:            &Fix{Where: "nginx, in http { }", Code: "ssl_protocols TLSv1.2 TLSv1.3;", Check: "openssl s_client -tls1_1 -connect " + old[0] + ":443"},
		})
	}
	return n
}

// privateFile is a path that must not be public, with proof that the answer is
// really that file. Many sites answer 200 to any address.
type privateFile struct {
	path, what string
	secret     bool // holds credentials
	is         *regexp.Regexp
}

var privateFiles = []privateFile{
	{"/.env", "settings with passwords", true, regexp.MustCompile(`(?m)^(export )?[A-Z][A-Z0-9_]+\s*=`)},
	{"/.env.local", "settings with passwords", true, regexp.MustCompile(`(?m)^(export )?[A-Z][A-Z0-9_]+\s*=`)},
	{"/.env.production", "settings with passwords", true, regexp.MustCompile(`(?m)^(export )?[A-Z][A-Z0-9_]+\s*=`)},
	{"/.aws/credentials", "AWS keys", true, regexp.MustCompile(`(?i)aws_access_key_id\s*=`)},
	{"/.htpasswd", "password hashes", true, regexp.MustCompile(`(?m)^[^\s:<>]+:(\$|\{SHA\}|[./0-9A-Za-z]{13}$)`)},
	{"/wp-config.php.bak", "WordPress settings", true, regexp.MustCompile(`DB_PASSWORD`)},
	{"/config.php.bak", "a settings backup", true, regexp.MustCompile(`<\?php`)},
	{"/actuator/env", "the app's settings", true, regexp.MustCompile(`"propertySources"`)},
	{"/dump.sql", "a database backup", true, regexp.MustCompile(`(?i)(-- (MySQL|MariaDB|PostgreSQL) (database )?dump|CREATE TABLE|INSERT INTO)`)},
	{"/backup.zip", "a backup", true, regexp.MustCompile(`^PK\x03\x04`)},
	{"/.git/config", "the source code", true, regexp.MustCompile(`(?m)^\[core\]`)},
	{"/.svn/wc.db", "the source code", true, regexp.MustCompile(`^SQLite format 3`)},
	{"/docker-compose.yml", "the server's setup", false, regexp.MustCompile(`(?m)^services:`)},
	{"/phpinfo.php", "PHP details", false, regexp.MustCompile(`<title>.*phpinfo\(\)|PHP Version`)},
	{"/server-status", "who is visiting", false, regexp.MustCompile(`Apache Server Status`)},
	{"/.DS_Store", "file names", false, regexp.MustCompile(`^\x00\x00\x00\x01Bud1`)},
}

func runExposedFiles(ctx context.Context, in *Input, emit emitFunc, log logFunc) int {
	type hit struct {
		at     string
		secret bool
	}
	n, hits := eachSite(ctx, in, func(host string, t Target, _ *httpResult) []hit {
		var out []hit
		for _, f := range privateFiles {
			r := in.doReq(ctx, http.MethodGet, t.URL+f.path, nil)
			if r.Err != nil || r.Status != 200 || hostname(r.FinalURL) != hostname(t.URL) || !f.is.MatchString(r.Body) {
				continue
			}
			// A real settings file is not a web page that happens to match.
			if r.html() && f.secret {
				continue
			}
			out = append(out, hit{host + f.path + " · " + f.what, f.secret})
		}
		return out
	})
	var secret, other []string
	for _, h := range hits {
		log(LogError, h.at)
		if h.secret {
			secret = append(secret, h.at)
		} else {
			other = append(other, h.at)
		}
	}
	fix := &Fix{Where: "nginx, in server { }", Code: "location ~ /\\.(?!well-known) { deny all; }\nlocation ~* \\.(bak|sql|zip|ya?ml)$ { deny all; }"}
	if len(secret) > 0 {
		emit(Finding{
			ID: "files-secret", Severity: SeverityCritical, CWE: "CWE-538", Certain: true,
			Title: "Anyone can download private files", Affected: secret,
			Detail:         "Pulse just did, without signing in. Bots try these addresses on every site, so assume it has been read.",
			Recommendation: "Block it, move it out of the web folder, then change every password and key that was in it.",
			Fix:            fix,
			References:     []string{"https://owasp.org/Top10/A05_2021-Security_Misconfiguration/"},
		})
	}
	if len(other) > 0 {
		emit(Finding{
			ID: "files-internal", Severity: SeverityMedium, CWE: "CWE-538", Certain: true,
			Title: "Internal pages are public", Affected: other,
			Detail:         "They tell an attacker how the server is built.",
			Recommendation: "Block these addresses or remove the files.",
			Fix:            fix,
		})
	}
	return n
}

func runDirectoryListing(ctx context.Context, in *Input, emit emitFunc, _ logFunc) int {
	paths := []string{"/", "/uploads/", "/files/", "/backup/", "/static/", "/assets/", "/images/"}
	n, hits := eachSite(ctx, in, func(host string, t Target, _ *httpResult) []string {
		var out []string
		for _, p := range paths {
			r := in.doReq(ctx, http.MethodGet, t.URL+p, nil)
			if r.Err == nil && r.Status == 200 && (strings.Contains(r.Body, "<title>Index of /") || strings.Contains(r.Body, "<title>Directory listing for")) {
				out = append(out, host+p)
			}
		}
		return out
	})
	if len(hits) > 0 {
		emit(Finding{
			ID: "folders", Severity: SeverityMedium, CWE: "CWE-548", Certain: true,
			Title: "Folders show everything inside them", Affected: hits,
			Detail:         "Visitors can browse the files, including ones no page links to.",
			Recommendation: "Switch the listing off, unless this is a download folder you mean to share.",
			Fix:            &Fix{Where: "nginx, in server { }", Code: "autoindex off;"},
		})
	}
	return n
}

func runReflected(ctx context.Context, in *Input, emit emitFunc, _ logFunc) int {
	n, hits := eachSite(ctx, in, func(host string, t Target, _ *httpResult) []string {
		// A made-up tag. Seeing the text again is normal; seeing it as a tag,
		// with its brackets intact, is not.
		m := marker()
		tag := "<" + m + ">"
		q := url.QueryEscape(tag)
		r := in.doReq(ctx, http.MethodGet, t.URL+"/?q="+q+"&s="+q+"&search="+q, nil)
		if r.Err != nil || !r.html() || !strings.Contains(r.Body, tag) {
			return nil
		}
		return []string{host}
	})
	if len(hits) > 0 {
		emit(Finding{
			ID: "script-injection", Severity: SeverityHigh, CWE: "CWE-79",
			Title: "A link could run code on your site", Affected: hits,
			Detail:         "Text from the address ends up in the page as HTML. An attacker can use that to act as whoever clicks their link.",
			Evidence:       "GET /?q=<pulse…> came back with the tag intact",
			Recommendation: "Find where the page prints the search text and escape it. Most template engines do so unless told not to, so look for v-html, |safe, innerHTML or raw.",
			References:     []string{"https://owasp.org/www-community/attacks/xss/"},
		})
	}
	return n
}

func runSQLErrors(ctx context.Context, in *Input, emit emitFunc, _ logFunc) int {
	n, hits := eachSite(ctx, in, func(host string, t Target, _ *httpResult) []string {
		r := in.doReq(ctx, http.MethodGet, t.URL+"/?id=1%27", nil) // a single quote, non-destructive
		if r.Err != nil {
			return nil
		}
		sig := sqlErrorSignature(r.Body)
		if sig == "" {
			return nil
		}
		// A page that always shows this text, such as an article about SQL.
		if c := in.doReq(ctx, http.MethodGet, t.URL+"/?id=1", nil); c.Err != nil || sqlErrorSignature(c.Body) != "" {
			return nil
		}
		return []string{host + " · " + sig}
	})
	if len(hits) > 0 {
		emit(Finding{
			ID: "database-errors", Severity: SeverityHigh, CWE: "CWE-89",
			Title: "Visitors may be able to query the database", Affected: hits,
			Detail:         "One quote in the address made the database complain, so the input seems to reach it unfiltered.",
			Evidence:       "GET /?id=1' shows a database error, /?id=1 does not",
			Recommendation: "Pass values as parameters instead of building the query from text, and hide error details from visitors.",
			References:     []string{"https://cheatsheetseries.owasp.org/cheatsheets/Query_Parameterization_Cheat_Sheet.html"},
		})
	}
	return n
}

func runOpenRedirect(ctx context.Context, in *Input, emit emitFunc, _ logFunc) int {
	const dest = "https://example.com/"
	params := []string{"next", "url", "redirect", "return", "returnUrl", "r"}
	n, hits := eachSite(ctx, in, func(host string, t Target, _ *httpResult) []string {
		q := url.Values{}
		for _, p := range params {
			q.Set(p, dest)
		}
		if r := in.doReq(ctx, http.MethodGet, t.URL+"/?"+q.Encode(), nil); r.Err != nil || hostname(r.FinalURL) != "example.com" {
			return nil
		}
		for _, p := range params {
			if r := in.doReq(ctx, http.MethodGet, t.URL+"/?"+p+"="+url.QueryEscape(dest), nil); r.Err == nil && hostname(r.FinalURL) == "example.com" {
				return []string{host + "/?" + p + "="}
			}
		}
		return []string{host}
	})
	if len(hits) > 0 {
		emit(Finding{
			ID: "open-redirect", Severity: SeverityMedium, CWE: "CWE-601", Certain: true,
			Title: "Your links can lead anywhere", Affected: hits,
			Detail:         "A link that starts with your domain can send people to a fake login page.",
			Recommendation: "Accept only addresses on your own site, for example ones that start with a single slash.",
		})
	}
	return n
}

func runCORS(ctx context.Context, in *Input, emit emitFunc, _ logFunc) int {
	const evil = "https://pulse-scanner.example"
	n, hits := eachSite(ctx, in, func(host string, t Target, _ *httpResult) []string {
		r := in.doReq(ctx, http.MethodGet, t.URL+"/", map[string]string{"Origin": evil})
		// "*" with credentials is refused by every browser, so it is harmless.
		if r.Err == nil && r.Header.Get("Access-Control-Allow-Origin") == evil && strings.EqualFold(r.Header.Get("Access-Control-Allow-Credentials"), "true") {
			return []string{host}
		}
		return nil
	})
	if len(hits) > 0 {
		emit(Finding{
			ID: "cors", Severity: SeverityHigh, CWE: "CWE-942", Certain: true,
			Title: "Any website can read yours as the visitor", Affected: hits,
			Detail:         "While someone is signed in, another site they open can read their data here.",
			Evidence:       "Origin: " + evil + " was allowed, with credentials",
			Recommendation: "List the exact sites that may do this, instead of repeating whatever asks.",
			References:     []string{"https://portswigger.net/web-security/cors"},
		})
	}
	return n
}

var loginCookie = regexp.MustCompile(`(?i)(sess|\bsid\b|_sid|auth|token|jwt|login|remember)`)
var publicCookie = regexp.MustCompile(`(?i)(csrf|xsrf)`)

func runCookies(ctx context.Context, in *Input, emit emitFunc, _ logFunc) int {
	n, hits := eachSite(ctx, in, func(host string, t Target, f *httpResult) []string {
		var out []string
		for _, c := range f.Cookies {
			// Cookies for a language or a theme are harmless, and a CSRF token
			// has to be readable by the page.
			if !loginCookie.MatchString(c.Name) || publicCookie.MatchString(c.Name) {
				continue
			}
			var lack []string
			if !c.Secure {
				lack = append(lack, "Secure")
			}
			if !c.HttpOnly {
				lack = append(lack, "HttpOnly")
			}
			if len(lack) > 0 {
				out = append(out, host+" · "+c.Name+" without "+strings.Join(lack, " and "))
			}
		}
		return out
	})
	if len(hits) > 0 {
		emit(Finding{
			ID: "cookies", Severity: SeverityMedium, CWE: "CWE-1004", Certain: true,
			Title: "Login cookies are easy to steal", Affected: hits,
			Detail:         "Without Secure they also travel over plain HTTP. Without HttpOnly any script on the page can read them.",
			Recommendation: "Set both where the app creates the cookie.",
			Fix:            &Fix{Where: "The cookie should look like this", Code: "Set-Cookie: session=…; Secure; HttpOnly; SameSite=Lax; Path=/"},
			References:     []string{"https://owasp.org/www-community/controls/SecureCookieAttribute"},
		})
	}
	return n
}

// protections are the headers that are safe to add to nearly any site.
var protections = []struct{ header, label, value string }{
	{"Strict-Transport-Security", "HSTS", "max-age=31536000"},
	{"X-Content-Type-Options", "nosniff", "nosniff"},
	{"X-Frame-Options", "framing", "SAMEORIGIN"},
}

func runHeaders(ctx context.Context, in *Input, emit emitFunc, _ logFunc) int {
	type hit struct {
		host      string
		lack      []string
		login     bool
		noPolicy  bool
		isWebPage bool
	}
	n, hits := eachSite(ctx, in, func(host string, t Target, f *httpResult) []hit {
		csp := strings.ToLower(f.Header.Get("Content-Security-Policy"))
		h := hit{host: host, isWebPage: f.html() && f.Status < 400}
		for _, p := range protections {
			switch {
			case f.Header.Get(p.header) != "":
			case p.label == "HSTS" && !t.TLS: // means nothing without HTTPS
			case p.label == "framing" && (!h.isWebPage || strings.Contains(csp, "frame-ancestors")):
			default:
				h.lack = append(h.lack, p.label)
			}
		}
		h.login = h.isWebPage && strings.Contains(strings.ToLower(f.Body), `type="password"`)
		h.noPolicy = h.isWebPage && csp == ""
		return []hit{h}
	})
	var some, login, policy []string
	missing := map[string]bool{}
	for _, h := range hits {
		if h.noPolicy {
			policy = append(policy, h.host)
		}
		if len(h.lack) == 0 {
			continue
		}
		some = append(some, h.host+" · "+strings.Join(h.lack, ", "))
		for _, l := range h.lack {
			missing[l] = true
			if l == "framing" && h.login {
				login = append(login, h.host)
			}
		}
	}
	if len(login) > 0 {
		emit(Finding{
			ID: "login-framed", Severity: SeverityMedium, CWE: "CWE-1021", Certain: true,
			Title: "Your login page can be put inside another site", Affected: login,
			Detail:         "A fake page can lay itself over yours and catch what people click or type.",
			Recommendation: "Allow only your own site to show it in a frame.",
			Fix:            headerFix(in, map[string]bool{"framing": true}, login[0]),
			References:     []string{"https://owasp.org/www-community/attacks/Clickjacking"},
		})
	}
	if len(some) > 0 {
		emit(Finding{
			ID: "headers", Severity: SeverityLow, CWE: "CWE-693", Certain: true,
			Title: plural(len(some), "site does", "sites do") + " not use all browser protections", Affected: some,
			Detail:         "These tell the browser to insist on HTTPS, not to guess file types, and not to show the site inside others.",
			Recommendation: "Add them once for all sites. If you embed one of your sites elsewhere, leave the framing line out for that one.",
			Fix:            headerFix(in, missing, strings.SplitN(some[0], " ", 2)[0]),
			References:     []string{"https://owasp.org/www-project-secure-headers/"},
		})
	}
	if len(policy) > 0 {
		emit(Finding{
			ID: "content-policy", Severity: SeverityInfo, CWE: "CWE-693", Certain: true,
			Title: "No list of allowed scripts", Affected: policy,
			Detail:         "A content security policy limits the damage when someone manages to slip a script into a page.",
			Recommendation: "Start in report-only mode. It blocks nothing and shows in the browser console what a real one would.",
			Fix: headerSnippet(in, []string{"Content-Security-Policy-Report-Only"},
				[]string{"default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'self'"}, policy[0]),
			References: []string{"https://developer.mozilla.org/docs/Web/HTTP/CSP"},
		})
	}
	return n
}

func headerFix(in *Input, missing map[string]bool, host string) *Fix {
	var names, values []string
	for _, p := range protections {
		if missing[p.label] {
			names, values = append(names, p.header), append(values, p.value)
		}
	}
	return headerSnippet(in, names, values, host)
}

// headerSnippet writes headers the way this server's own proxy wants them.
func headerSnippet(in *Input, names, values []string, host string) *Fix {
	check := "curl -sI https://" + host
	var lines []string
	if len(in.resourcesOfType("caddy_site")) > 0 && len(in.resourcesOfType("nginx_vhost")) == 0 {
		for i, n := range names {
			lines = append(lines, "  "+n+" \""+values[i]+"\"")
		}
		return &Fix{Where: "Caddyfile, in the site's block", Code: "header {\n" + strings.Join(lines, "\n") + "\n}", Check: check}
	}
	if len(in.resourcesOfType("apache_vhost")) > 0 && len(in.resourcesOfType("nginx_vhost")) == 0 {
		for i, n := range names {
			lines = append(lines, "Header always set "+n+" \""+values[i]+"\"")
		}
		return &Fix{Where: "Apache, in the VirtualHost", Code: strings.Join(lines, "\n"), Check: check}
	}
	for i, n := range names {
		lines = append(lines, "add_header "+n+" \""+values[i]+"\" always;")
	}
	return &Fix{Where: "nginx, in server { }", Code: strings.Join(lines, "\n"), Check: check}
}

var hasVersion = regexp.MustCompile(`\d+\.\d+`)

func runBanners(ctx context.Context, in *Input, emit emitFunc, _ logFunc) int {
	type hit struct {
		at      string
		powered bool
	}
	n, hits := eachSite(ctx, in, func(host string, _ Target, f *httpResult) []hit {
		var says []string
		powered := false
		if s := f.Header.Get("Server"); hasVersion.MatchString(s) {
			says = append(says, s)
		}
		if s := f.Header.Get("X-Powered-By"); hasVersion.MatchString(s) {
			says, powered = append(says, s), true
		}
		if len(says) == 0 {
			return nil
		}
		return []hit{{host + " · " + strings.Join(says, ", "), powered}}
	})
	if len(hits) > 0 {
		var at []string
		code := "server_tokens off;"
		for _, h := range hits {
			at = append(at, h.at)
			if h.powered && !strings.Contains(code, "X-Powered-By") {
				code += "\nproxy_hide_header X-Powered-By;"
			}
		}
		sort.Strings(at)
		emit(Finding{
			ID: "banners", Severity: SeverityInfo, CWE: "CWE-200", Certain: true,
			Title: "Software versions are visible to everyone", Affected: at,
			Detail:         "It saves an attacker the guessing when a flaw in that version becomes known. Keeping it updated matters more than hiding it.",
			Recommendation: "Hide the number.",
			Fix:            &Fix{Where: "nginx, in http { }", Code: code, Check: "curl -sI https://" + strings.SplitN(at[0], " ", 2)[0] + " | grep -i server"},
		})
	}
	return n
}

// sqlErrorSignature returns a matched DB error string, or "" if none.
func sqlErrorSignature(body string) string {
	sigs := []string{
		"You have an error in your SQL syntax", "MySQLSyntaxErrorException", "mysql_fetch", "ORA-01756", "ORA-00933",
		"PostgreSQL query failed", "unterminated quoted string at or near", "SQLite3::SQLException", "sqlite3.OperationalError",
		"Unclosed quotation mark", "Microsoft OLE DB Provider for SQL Server", "SQLServer JDBC Driver", "System.Data.SqlClient", "Npgsql.",
	}
	for _, s := range sigs {
		if strings.Contains(body, s) {
			return s
		}
	}
	return ""
}

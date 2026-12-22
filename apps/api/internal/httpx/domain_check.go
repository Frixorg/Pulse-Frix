package httpx

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/frix-me/pulse/api/internal/ssrf"
)

// Live checks of the domains a server publishes: does the site answer, how
// fast, is its certificate good, and what does it look like. The control plane
// makes the request, through the SSRF guard, and only to a domain that is in
// the server's own snapshot.

const (
	siteCheckTTL   = 5 * time.Minute
	siteFailTTL    = 30 * time.Second
	siteCheckMax   = 500 // cached entries
	siteHTMLBytes  = 256 << 10
	siteImageBytes = 3 << 20
)

type siteTLS struct {
	Issuer    string    `json:"issuer"`
	ExpiresAt time.Time `json:"expires_at"`
	DaysLeft  int       `json:"days_left"`
}

type siteCheck struct {
	Reachable   bool   `json:"reachable"`
	Error       string `json:"error,omitempty"`
	Status      int    `json:"status,omitempty"`
	LatencyMS   int64  `json:"latency_ms,omitempty"`
	URL         string `json:"url"` // after redirects
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	ThemeColor  string `json:"theme_color,omitempty"`
	// Embeddable is false when the site tells browsers not to show it in a frame.
	Embeddable bool      `json:"embeddable"`
	HasIcon    bool      `json:"has_icon"`
	HasCover   bool      `json:"has_cover"`
	TLS        *siteTLS  `json:"tls,omitempty"`
	CheckedAt  time.Time `json:"checked_at"`

	icon, cover string
}

type siteChecker struct {
	origin string // the dashboard's own origin, for frame-ancestors
	do     func(*http.Request) (*http.Response, error)
	image  func(ctx context.Context, url string, max int64) ([]byte, string, error)
	slots  chan struct{}

	mu    sync.Mutex
	cache map[string]*siteCheck
}

func newSiteChecker(publicURL string) *siteChecker {
	return &siteChecker{
		origin: strings.TrimRight(publicURL, "/"),
		do:     ssrf.SafeClient(10 * time.Second).Do,
		image:  fetchImage,
		slots:  make(chan struct{}, 8),
		cache:  map[string]*siteCheck{},
	}
}

// check returns a recent result, or makes one.
func (c *siteChecker) check(ctx context.Context, fqdn string, fresh bool) (*siteCheck, error) {
	c.mu.Lock()
	hit := c.cache[fqdn]
	c.mu.Unlock()
	if hit != nil {
		ttl := siteCheckTTL
		if !hit.Reachable {
			ttl = siteFailTTL
		}
		if fresh {
			ttl = 5 * time.Second
		}
		if time.Since(hit.CheckedAt) < ttl {
			return hit, nil
		}
	}
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	// HTTPS first, whatever the vhost says: TLS is often terminated in a
	// separate server block, or in front of the server altogether.
	res := c.fetch(ctx, "https://"+fqdn+"/")
	if !res.Reachable && res.Error != errBadCertificate {
		if plain := c.fetch(ctx, "http://"+fqdn+"/"); plain.Reachable {
			res = plain
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err() // the visitor left; this says nothing about the site
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.cache) >= siteCheckMax {
		for k, v := range c.cache {
			if time.Since(v.CheckedAt) > siteCheckTTL {
				delete(c.cache, k)
			}
		}
		if len(c.cache) >= siteCheckMax {
			c.cache = map[string]*siteCheck{}
		}
	}
	c.cache[fqdn] = res
	return res, nil
}

const errBadCertificate = "The certificate is not valid for this domain."

func siteErrorText(err error) string {
	var invalid x509.CertificateInvalidError
	var host x509.HostnameError
	var unknown x509.UnknownAuthorityError
	var verify *tls.CertificateVerificationError
	switch {
	case errors.As(err, &invalid) && invalid.Reason == x509.Expired:
		return "The certificate has expired."
	case errors.As(err, &host), errors.As(err, &unknown), errors.As(err, &invalid), errors.As(err, &verify):
		return errBadCertificate
	case errors.Is(err, ssrf.ErrBlocked):
		return "This domain points to a private address, so it can't be checked from outside."
	case errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "Client.Timeout"):
		return "The site took too long to answer."
	case strings.Contains(err.Error(), "no such host"):
		return "This domain has no DNS record."
	case strings.Contains(err.Error(), "redirect"):
		return "The site redirects in a loop."
	}
	return "The site did not answer."
}

func (c *siteChecker) fetch(ctx context.Context, target string) *siteCheck {
	res := &siteCheck{URL: target, CheckedAt: time.Now().UTC()}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		res.Error = "This domain name is not valid."
		return res
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; PulseFrix)")
	req.Header.Set("Accept", "text/html,*/*;q=0.8")
	start := time.Now()
	resp, err := c.do(req)
	if err != nil {
		res.Error = siteErrorText(err)
		return res
	}
	defer resp.Body.Close()
	res.LatencyMS = time.Since(start).Milliseconds()
	res.Reachable, res.Status = true, resp.StatusCode
	base := req.URL
	if resp.Request != nil && resp.Request.URL != nil {
		base = resp.Request.URL
	}
	res.URL = base.String()
	res.Embeddable = embeddable(resp.Header, c.origin)
	if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
		cert := resp.TLS.PeerCertificates[0]
		issuer := cert.Issuer.CommonName
		if len(cert.Issuer.Organization) > 0 {
			issuer = cert.Issuer.Organization[0]
		}
		res.TLS = &siteTLS{Issuer: issuer, ExpiresAt: cert.NotAfter.UTC(), DaysLeft: int(time.Until(cert.NotAfter).Hours() / 24)}
	}
	if strings.Contains(resp.Header.Get("Content-Type"), "html") {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, siteHTMLBytes))
		res.describe(string(body), base)
	}
	return res
}

var (
	reTitle = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	reTag   = regexp.MustCompile(`(?is)<(meta|link)\s[^>]*>`)
	reAttr  = regexp.MustCompile(`(?is)([a-z][a-z:-]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	reColor = regexp.MustCompile(`^#[0-9a-fA-F]{3,8}$`)
)

// describe pulls the page's own description of itself out of its head.
func (r *siteCheck) describe(doc string, base *url.URL) {
	text := func(s string, max int) string {
		out := []rune(strings.Join(strings.Fields(html.UnescapeString(s)), " "))
		if len(out) > max {
			out = append(out[:max-1], '…')
		}
		return string(out)
	}
	link := func(ref string) string {
		u, err := base.Parse(strings.TrimSpace(html.UnescapeString(ref)))
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
			return ""
		}
		return u.String()
	}
	if m := reTitle.FindStringSubmatch(doc); m != nil {
		r.Title = text(m[1], 120)
	}
	touch := ""
	for _, tag := range reTag.FindAllStringSubmatch(doc, 200) {
		a := map[string]string{}
		for _, m := range reAttr.FindAllStringSubmatch(tag[0], -1) {
			a[strings.ToLower(m[1])] = m[2] + m[3] + m[4]
		}
		if strings.EqualFold(tag[1], "link") {
			rel, href := strings.ToLower(a["rel"]), a["href"]
			switch {
			case href == "" || strings.Contains(strings.ToLower(href), ".svg"):
			case strings.Contains(rel, "apple-touch-icon"):
				touch = link(href)
			case strings.Contains(" "+rel+" ", " icon "):
				r.icon = link(href)
			}
			continue
		}
		switch strings.ToLower(a["name"] + a["property"]) {
		case "description", "og:description":
			if r.Description == "" {
				r.Description = text(a["content"], 200)
			}
		case "og:title":
			if r.Title == "" {
				r.Title = text(a["content"], 120)
			}
		case "og:image", "twitter:image":
			if r.cover == "" {
				r.cover = link(a["content"])
			}
		case "theme-color":
			if c := strings.TrimSpace(a["content"]); reColor.MatchString(c) {
				r.ThemeColor = c
			}
		}
	}
	if touch != "" {
		r.icon = touch // larger than a favicon
	}
	if r.icon == "" {
		r.icon = link("/favicon.ico")
	}
	r.HasIcon, r.HasCover = r.icon != "", r.cover != ""
}

// embeddable reports whether browsers will show the page inside the dashboard.
func embeddable(h http.Header, origin string) bool {
	found, allowed := false, true
	for _, policy := range h.Values("Content-Security-Policy") {
		for _, directive := range strings.Split(policy, ";") {
			f := strings.Fields(strings.ToLower(directive))
			if len(f) == 0 || f[0] != "frame-ancestors" {
				continue
			}
			found = true
			ok := false
			for _, src := range f[1:] {
				ok = ok || src == "*" || (src == "https:" && strings.HasPrefix(origin, "https:")) ||
					(origin != "" && (src == origin || "https://"+src == origin))
			}
			allowed = allowed && ok
		}
	}
	if found {
		return allowed // supersedes X-Frame-Options
	}
	return h.Get("X-Frame-Options") == ""
}

// ownDomain resolves {fqdn} to a domain this server really publishes, so the
// endpoint cannot be used to make Pulse fetch arbitrary sites.
func (s *Server) ownDomain(w http.ResponseWriter, r *http.Request) (string, bool) {
	p := s.principal(r)
	fqdn := strings.ToLower(r.PathValue("fqdn"))
	if snap, err := s.loadSnapshot(p.OrgID, r.PathValue("id")); err == nil {
		for _, d := range s.domains(snap) {
			if strings.ToLower(d.FQDN) == fqdn && !strings.ContainsAny(fqdn, "*/:@?#~ ") {
				return fqdn, true
			}
		}
	}
	Fail(w, r, http.StatusNotFound, CodeNotFound, "this server does not publish that domain")
	return "", false
}

func (s *Server) handleDomainCheck(w http.ResponseWriter, r *http.Request) {
	fqdn, ok := s.ownDomain(w, r)
	if !ok {
		return
	}
	res, err := s.sites.check(r.Context(), fqdn, r.URL.Query().Get("fresh") == "1")
	if err != nil {
		Fail(w, r, http.StatusGatewayTimeout, CodeInternal, "the check was cancelled")
		return
	}
	JSON(w, http.StatusOK, res)
}

// handleDomainImage relays the site's icon or share image, which keeps the
// dashboard's image policy limited to its own origin.
func (s *Server) handleDomainImage(w http.ResponseWriter, r *http.Request) {
	fqdn, ok := s.ownDomain(w, r)
	if !ok {
		return
	}
	res, err := s.sites.check(r.Context(), fqdn, false)
	if err != nil {
		Fail(w, r, http.StatusGatewayTimeout, CodeInternal, "the check was cancelled")
		return
	}
	src := res.icon
	if r.URL.Query().Get("kind") == "cover" {
		src = res.cover
	}
	if src == "" {
		Fail(w, r, http.StatusNotFound, CodeNotFound, "the site has no such image")
		return
	}
	body, ct, err := s.sites.image(r.Context(), src, siteImageBytes)
	if err != nil {
		Fail(w, r, http.StatusNotFound, CodeNotFound, "the image could not be loaded")
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(body)
}

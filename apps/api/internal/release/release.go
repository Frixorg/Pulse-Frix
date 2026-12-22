// Package release knows which version of Pulse this is and which one is newest.
//
// releases.json is the only place a version is written down. It is built into
// the API, and the copy on the main branch is what installs compare against.
package release

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Path is where releases.json lives in the repository.
const Path = "apps/api/internal/release/releases.json"

//go:embed releases.json
var embedded []byte

// Release is one version and what is new in it.
type Release struct {
	Version string   `json:"version"`
	Date    string   `json:"date"`
	Changes []string `json:"changes"`
}

func parse(raw []byte) ([]Release, error) {
	var all []Release
	if err := json.Unmarshal(raw, &all); err != nil {
		return nil, err
	}
	if len(all) == 0 {
		return nil, errors.New("no releases listed")
	}
	for _, r := range all {
		if _, ok := numbers(r.Version); !ok {
			return nil, fmt.Errorf("%q is not a version", r.Version)
		}
	}
	return all, nil
}

// All returns the releases this build knows, newest first.
func All() []Release {
	all, err := parse(embedded)
	if err != nil {
		panic("release: " + err.Error()) // covered by a test
	}
	return all
}

// Current is the version of this build.
func Current() string { return All()[0].Version }

func numbers(v string) (n [3]int, ok bool) {
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return n, false
	}
	for i, p := range parts {
		x, err := strconv.Atoi(p)
		if err != nil || x < 0 {
			return n, false
		}
		n[i] = x
	}
	return n, true
}

// Newer reports whether version a is newer than b. Anything that is not a
// version, like the empty string an old agent reports, is older than all.
func Newer(a, b string) bool {
	x, okA := numbers(a)
	y, okB := numbers(b)
	if !okA || !okB {
		return okA && !okB
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

const (
	checkEvery = 6 * time.Hour
	retryAfter = 10 * time.Minute
)

// Checker looks up the newest release and remembers the answer.
type Checker struct {
	url    string
	client *http.Client

	mu      sync.Mutex
	known   []Release
	checked time.Time // last success
	tried   time.Time
	err     error
}

// NewChecker reads releases.json from url. An empty url means: never ask.
func NewChecker(url string) *Checker {
	return &Checker{url: url, client: &http.Client{Timeout: 5 * time.Second}}
}

func (c *Checker) Enabled() bool { return c.url != "" }

// Latest returns the releases on the main branch. It asks again when the answer
// is old, or when force is set, and falls back to what it knew before.
func (c *Checker) Latest(ctx context.Context, force bool) (all []Release, checked time.Time, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	due := time.Since(c.checked) > checkEvery && time.Since(c.tried) > retryAfter
	if c.Enabled() && (due || force) {
		c.tried = time.Now()
		got, err := c.fetch(ctx)
		if c.err = err; err == nil {
			c.known, c.checked = got, c.tried
		}
	}
	return c.known, c.checked, c.err
}

func (c *Checker) fetch(ctx context.Context) ([]Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "pulse")
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the release list answered %s", resp.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if err != nil {
		return nil, err
	}
	return parse(raw)
}

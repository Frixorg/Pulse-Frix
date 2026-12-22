package httpx

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTopologyWithoutLinksIsAList(t *testing.T) {
	s, _, st, org := newTelegramTest(t)
	seedServer(t, st, org, "1")
	servers, _ := st.ListServers(org)
	_ = st.SaveDiscovery(org, "srv1", json.RawMessage(`{"topology":{"nodes":[{"id":"a"}],"edges":null}}`))
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	if _, body := loginClient(t, ts.URL)("GET", "/servers/"+servers[0].ID+"/topology", ""); !strings.Contains(body, `"edges":[]`) {
		t.Fatalf("topology: %s", body)
	}
}

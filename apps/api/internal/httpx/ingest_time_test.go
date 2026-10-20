package httpx

import (
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestSampleTimeLiveAndReplayed(t *testing.T) {
	now := time.Now()
	agentNow := now.Add(-40 * time.Second) // agent clock skew must not matter
	req := httptest.NewRequest("POST", "/", nil)
	req.Header.Set("X-Pulse-Timestamp", strconv.FormatInt(agentNow.UnixMilli(), 10))

	live, _ := json.Marshal(map[string]any{"timestamp": agentNow.Add(-2 * time.Second)})
	if ts, isLive := sampleTime(req, live, now); !isLive || ts.Sub(now.Add(-2*time.Second)).Abs() > time.Millisecond {
		t.Fatalf("fresh sample should be live, 2s ago, got %v live=%v", ts, isLive)
	}
	recent, _ := json.Marshal(map[string]any{"timestamp": agentNow.Add(-45 * time.Second)})
	if ts, isLive := sampleTime(req, recent, now); isLive || ts.Sub(now.Add(-45*time.Second)).Abs() > time.Millisecond {
		t.Fatalf("a 45s-old backlog sample keeps its time and is not live, got %v live=%v", ts, isLive)
	}
	old, _ := json.Marshal(map[string]any{"timestamp": agentNow.Add(-3 * time.Hour)})
	ts, isLive := sampleTime(req, old, now)
	if isLive || ts.Sub(now.Add(-3*time.Hour)).Abs() > time.Second {
		t.Fatalf("replayed sample should land 3h ago, got %v live=%v", ts, isLive)
	}
}

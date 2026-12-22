package store

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/frix-me/pulse/api/internal/auth"
	"github.com/frix-me/pulse/api/internal/model"
)

func TestMemoryMergeAccounts(t *testing.T) { testMergeAccounts(t, NewMemory()) }

// testMergeAccounts is run against every Store.
func testMergeAccounts(t *testing.T, st Store) {
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	tag := strings.ToLower(auth.NewID("t")) // emails are stored in lower case
	_, from, err := st.UpsertOIDCUser("google", tag, tag+"@example.com", "Ada", "")
	must(err)
	_, into, err := st.UpsertOIDCUser("telegram", tag, "", "Ada", "")
	must(err)
	now := time.Now().UTC().Truncate(time.Second)

	srv := &model.Server{ServerID: auth.NewID("srv"), Hostname: "web", LastSeenAt: now}
	must(st.UpsertServer(from.OrgID, srv))
	list, err := st.ListServers(from.OrgID)
	must(err)
	id := list[0].ID
	aid := auth.NewID("agt")
	must(st.CreateAgent(&model.Agent{OrgID: from.OrgID, ServerID: srv.ServerID, AgentID: aid, PublicKey: tag, ProtocolVersion: "1.0", LastSeenAt: now}))
	must(st.SaveDiscovery(from.OrgID, srv.ServerID, json.RawMessage(`{"a":1}`)))
	must(st.AppendMetricSample(from.OrgID, srv.ServerID, now, json.RawMessage(`{"cpu_percent":1}`)))
	must(st.AppendLogs(from.OrgID, srv.ServerID, []LogLine{{TS: now, Source: "web", Message: "hi"}}))
	must(st.CreateAlert(&model.Alert{ID: auth.NewID("al"), OrgID: from.OrgID, Name: "CPU", Expr: "cpu > 80", Severity: model.SevWarning}))
	rt := &model.Routine{ID: auth.NewID("rtn"), OrgID: from.OrgID, ServerID: id, Name: "Deploy"}
	must(st.SaveRoutine(rt))
	must(st.SaveRun(&model.RoutineRun{ID: auth.NewID("run"), OrgID: from.OrgID, ServerID: id, Status: model.RunSuccess, StartedAt: now}))
	must(st.SaveServerAccess(&model.ServerAccess{OrgID: from.OrgID, ServerID: id, Host: "h", Key: []byte("k")}))
	must(st.SaveConsoleLogin(&model.ServerAccess{OrgID: from.OrgID, ServerID: id, UserID: from.UserID, Host: "h", Key: []byte("k")}))
	must(st.SaveTelegramLink(&model.TelegramLink{OrgID: from.OrgID, ChatID: 5}))
	must(st.SaveTelegramOperator(&model.TelegramOperator{OrgID: from.OrgID, UserID: from.UserID, TelegramID: 9}))
	must(st.PatchPreferences(from.UserID, Preferences{"both": json.RawMessage(`"from"`), "only": json.RawMessage(`1`)}))
	must(st.PatchPreferences(into.UserID, Preferences{"both": json.RawMessage(`"into"`)}))
	must(st.CreateSession(&model.Session{ID: tag, UserID: from.UserID, OrgID: from.OrgID, ExpiresAt: now.Add(time.Hour), CreatedAt: now}))

	if err := st.LinkIdentity(into.OrgID, into.UserID, "google", tag); !errors.Is(err, ErrAlreadyExists) {
		t.Fatalf("took over a sign-in without merging: %v", err)
	}
	must(st.LinkIdentity(into.OrgID, into.UserID, "google", tag+"-second"))

	resealed := 0
	must(st.MergeAccounts(*from, *into, func(old, now *model.ServerAccess) {
		resealed++
		if old.OrgID != from.OrgID || now.OrgID != into.OrgID || (old.UserID != "" && now.UserID != into.UserID) {
			t.Errorf("reseal %+v -> %+v", old, now)
		}
		now.Key = []byte("new")
	}))
	if resealed != 2 {
		t.Fatalf("resealed %d keys", resealed)
	}

	if l, _ := st.ListServers(into.OrgID); len(l) != 1 || l[0].ID != id {
		t.Fatalf("servers: %+v", l)
	}
	if l, _ := st.ListServers(from.OrgID); len(l) != 0 {
		t.Fatalf("old account still has servers: %+v", l)
	}
	if a, err := st.GetAgentByAgentID(aid); err != nil || a.OrgID != into.OrgID {
		t.Fatalf("agent: %+v %v", a, err)
	}
	if _, err := st.GetDiscovery(into.OrgID, srv.ServerID); err != nil {
		t.Fatal("discovery is missing")
	}
	if h, _ := st.QueryMetricHistory(into.OrgID, srv.ServerID, now.Add(-time.Hour), 10); len(h) != 1 {
		t.Fatalf("metric history: %d", len(h))
	}
	if l, _ := st.QueryLogs(into.OrgID, srv.ServerID, LogQuery{Since: now.Add(-time.Hour), Limit: 10}); len(l) != 1 {
		t.Fatalf("logs: %d", len(l))
	}
	if l, _ := st.ListAlerts(into.OrgID); len(l) != 1 {
		t.Fatalf("alerts: %d", len(l))
	}
	if r, err := st.GetRoutine(into.OrgID, rt.ID); err != nil || r.OrgID != into.OrgID {
		t.Fatalf("routine: %+v %v", r, err)
	}
	if l, _ := st.ListRuns(into.OrgID, id, 5); len(l) != 1 || l[0].OrgID != into.OrgID {
		t.Fatalf("runs: %+v", l)
	}
	if a, err := st.GetServerAccess(into.OrgID, id); err != nil || string(a.Key) != "new" {
		t.Fatalf("routine access: %+v %v", a, err)
	}
	if a, err := st.GetConsoleLogin(into.OrgID, id, into.UserID); err != nil || string(a.Key) != "new" {
		t.Fatalf("console login: %+v %v", a, err)
	}
	if l, err := st.GetTelegramLink(into.OrgID); err != nil || l.OrgID != into.OrgID {
		t.Fatalf("telegram chat: %+v %v", l, err)
	}
	if o, err := st.GetTelegramOperator(into.OrgID, into.UserID); err != nil || o.UserID != into.UserID {
		t.Fatalf("operator: %+v %v", o, err)
	}
	if p, _ := st.GetPreferences(into.UserID); string(p["both"]) != `"into"` || string(p["only"]) != "1" {
		t.Fatalf("preferences: %v", p)
	}
	if s, err := st.GetSession(tag); err != nil || s.UserID != into.UserID || s.OrgID != into.OrgID {
		t.Fatalf("session: %+v %v", s, err)
	}
	if u, err := st.GetUser(into.OrgID, into.UserID); err != nil || u.Email != tag+"@example.com" {
		t.Fatalf("the email did not come along: %+v %v", u, err)
	}
	if ids, _ := st.ListIdentities(into.OrgID, into.UserID); len(ids) != 3 {
		t.Fatalf("identities: %+v", ids)
	}
	if _, m, err := st.FindIdentity("google", tag); err != nil || m.UserID != into.UserID {
		t.Fatalf("google opens %+v %v", m, err)
	}

	// A password login would be lost if the receiving account has an email.
	org, owner, err := st.SeedOrgOwner("P", tag+"-p@example.com", "hash")
	must(err)
	if err := st.MergeAccounts(model.Membership{OrgID: org.ID, UserID: owner.ID}, *into, func(_, _ *model.ServerAccess) {}); !errors.Is(err, ErrHasPassword) {
		t.Fatalf("destroyed a password login: %v", err)
	}
}

package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/frix-me/pulse/api/internal/auth"
	"github.com/frix-me/pulse/api/internal/config"
	"github.com/frix-me/pulse/api/internal/model"
	"github.com/frix-me/pulse/api/internal/sshx"
	"github.com/frix-me/pulse/api/internal/store"
	"github.com/frix-me/pulse/api/internal/telegram"
)

// localShell runs the scripts Pulse sends with this machine's /bin/sh, in a
// temporary home, so the tests cover the real shell code.
type localShell struct {
	home string
	down *atomic.Bool
}

func (l localShell) Close() error { return nil }

func (l localShell) Exec(ctx context.Context, script string) ([]byte, int, error) {
	if l.down.Load() {
		return nil, 0, errors.New("connection lost")
	}
	cmd := exec.CommandContext(ctx, "/bin/sh", "-s")
	cmd.Env = []string{"HOME=" + l.home, "PATH=" + os.Getenv("PATH")}
	cmd.Stdin = strings.NewReader(script)
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return out.Bytes(), ee.ExitCode(), nil
	}
	return out.Bytes(), 0, err
}

type routineRig struct {
	s    *Server
	fake *fakeTelegram
	st   *store.Memory
	org  string
	user string
	srv  string
	home string
	down *atomic.Bool
}

func newRoutineRig(t *testing.T) *routineRig {
	t.Helper()
	s, fake, st, org := newTelegramTest(t)
	seedServer(t, st, org, "10")
	servers, _ := st.ListServers(org)
	u, _, err := st.FindLoginByEmail("owner@example.com")
	if err != nil {
		t.Fatal(err)
	}
	g := &routineRig{s: s, fake: fake, st: st, org: org, user: u.ID, srv: servers[0].ID, home: t.TempDir(), down: &atomic.Bool{}}
	g.attach(s)
	key, err := s.routines.box.Seal([]byte("PRIVATE"), accessOwner(org, g.srv))
	if err != nil {
		t.Fatal(err)
	}
	_ = st.SaveServerAccess(&model.ServerAccess{OrgID: org, ServerID: g.srv, Host: "h", Port: 22, User: "root", Key: key})
	return g
}

// attach points a Server at the rig's fake host.
func (g *routineRig) attach(s *Server) {
	s.cfg.SessionSecret = strings.Repeat("s", 40)
	s.routines = newRoutineRunner(s)
	s.routines.poll = 10 * time.Millisecond
	s.telegram.editEvery = 20 * time.Millisecond
	s.routines.dial = func(_ context.Context, c sshx.Credentials) (sshx.Shell, error) {
		if c.PrivateKey != "PRIVATE" {
			return nil, sshx.ErrAuth
		}
		if g.down.Load() {
			return nil, errors.New("connection refused")
		}
		return localShell{g.home, g.down}, nil
	}
}

func (g *routineRig) routine(t *testing.T, dir string, steps ...string) *model.Routine {
	t.Helper()
	rt := &model.Routine{ID: auth.NewID("rtn"), OrgID: g.org, ServerID: g.srv, Name: "Redeploy <shop>", Dir: dir, Telegram: true, TimeoutMinutes: 5}
	for _, s := range steps {
		rt.Steps = append(rt.Steps, model.RoutineStep{Name: s, Run: s})
	}
	if err := g.st.SaveRoutine(rt); err != nil {
		t.Fatal(err)
	}
	return rt
}

func (g *routineRig) run(t *testing.T, rt *model.Routine) *model.RoutineRun {
	t.Helper()
	run, err := g.s.routines.start(rt, runRequest{Source: "dashboard", Actor: "a"})
	if err != nil {
		t.Fatal(err)
	}
	return run
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func (g *routineRig) finished(t *testing.T, id string) *model.RoutineRun {
	t.Helper()
	var run *model.RoutineRun
	waitFor(t, "the run to finish", func() bool {
		run, _ = g.st.GetRun(g.org, id)
		return run != nil && run.Status != model.RunRunning
	})
	return run
}

func TestRoutineRunsInItsFolder(t *testing.T) {
	g := newRoutineRig(t)
	dir := filepath.Join(g.home, "apps", "it's a shop")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "deploy.sh"), []byte("#!/bin/sh\nprintf '\\033[32mdeployed\\033[0m from '; basename \"$PWD\"\necho warn >&2\n"), 0o755)
	run := g.finished(t, g.run(t, g.routine(t, "apps/it's a shop", "echo 'one $HOME' && false || true", "./deploy.sh")).ID)
	if run.Status != model.RunSuccess || run.Error != "" {
		t.Fatalf("status %s: %s", run.Status, run.Error)
	}
	if got := run.Steps[0].Output; got != "one $HOME\n" {
		t.Errorf("step 1 printed %q", got)
	}
	if got := run.Steps[1].Output; got != "deployed from it's a shop\nwarn\n" {
		t.Errorf("step 2 printed %q", got)
	}
	left, _ := os.ReadDir(filepath.Join(g.home, ".pulse", "runs"))
	if len(left) != 0 {
		t.Errorf("run files left on the server: %v", left)
	}
}

func TestRoutineStopsAtFirstFailure(t *testing.T) {
	g := newRoutineRig(t)
	run := g.finished(t, g.run(t, g.routine(t, "", "echo broken\nexit 7\n", "touch ran")).ID)
	if run.Status != model.RunFailed || run.Steps[0].Status != model.RunFailed || *run.Steps[0].ExitCode != 7 || run.Steps[1].Status != model.RunSkipped {
		t.Fatalf("got %+v", run)
	}
	if !strings.HasSuffix(run.Error, "exit code 7, right after printing: broken") {
		t.Errorf("message: %q", run.Error)
	}
	if _, err := os.Stat(filepath.Join(g.home, "ran")); err == nil {
		t.Fatal("the step after a failure ran")
	}
	run = g.finished(t, g.run(t, g.routine(t, "no/such/folder", "touch ran")).ID)
	if run.Status != model.RunFailed || !strings.Contains(run.Steps[0].Output, "no/such/folder") {
		t.Fatalf("missing folder: %+v", run)
	}
}

// A script made executable on the server used to block every later pull.
func TestRoutinePullKeepsLocalChanges(t *testing.T) {
	g := newRoutineRig(t)
	sh := func(script string) string {
		t.Helper()
		cmd := exec.Command("sh", "-ec", script)
		cmd.Dir = g.home
		cmd.Env = append(os.Environ(), "HOME="+g.home)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", script, err, out)
		}
		return string(out)
	}
	sh(`git config --global user.email a@b.c; git config --global user.name A; git config --global protocol.file.allow always
git init -q -b main up; cd up; printf 'one\ntwo\n' > deploy.sh; chmod 644 deploy.sh; git add .; git commit -qm 1; cd ..
git clone -q up site; chmod +x site/deploy.sh
cd up; printf 'one\nTWO\n' > deploy.sh; git commit -qam 2`)
	rt := g.routine(t, "~/site", "git pull", "test -x deploy.sh && grep TWO deploy.sh")
	if run := g.finished(t, g.run(t, rt).ID); run.Status != model.RunSuccess {
		t.Fatalf("a mode change blocked the pull: %+v", run)
	}

	// An edit to the same line cannot be put back: fail, keep it, stay clean.
	sh(`printf 'one\nmine\n' > site/deploy.sh; cd up; printf 'one\nthree\n' > deploy.sh; git commit -qam 3`)
	run := g.finished(t, g.run(t, rt).ID)
	if run.Status != model.RunFailed || !strings.Contains(run.Error, "clash with the update: deploy.sh") {
		t.Fatalf("status %s, error %q, output %q", run.Status, run.Error, run.Steps[0].Output)
	}
	if got := sh(`cd site; cat deploy.sh; git status --short; git stash show -p`); !strings.HasPrefix(got, "one\nthree\ndiff") || !strings.Contains(got, "+mine") {
		t.Fatalf("folder left in a bad state:\n%s", got)
	}
}

func TestRoutineStop(t *testing.T) {
	g := newRoutineRig(t)
	rt := g.routine(t, "", "echo up; sleep 30; touch late")
	run := g.run(t, rt)
	waitFor(t, "output", func() bool {
		r, _ := g.s.routines.get(g.org, run.ID)
		return strings.Contains(r.Steps[0].Output, "up")
	})
	if _, err := g.s.routines.start(rt, runRequest{}); !errors.Is(err, errRunBusy) {
		t.Fatalf("a second run was allowed: %v", err)
	}
	if g.s.routines.requestStop("other-org", run.ID) {
		t.Fatal("another organisation could stop it")
	}
	begun := time.Now()
	g.s.routines.requestStop(g.org, run.ID)
	if got := g.finished(t, run.ID); got.Status != model.RunStopped || time.Since(begun) > 10*time.Second {
		t.Fatalf("got %s after %s", got.Status, time.Since(begun))
	}
}

func TestRoutineTimeLimit(t *testing.T) {
	g := newRoutineRig(t)
	rt := g.routine(t, "", "sleep 30")
	rt.TimeoutMinutes = 0
	if got := g.finished(t, g.run(t, rt).ID); got.Status != model.RunFailed || !strings.Contains(got.Error, "time limit") {
		t.Fatalf("got %s %q", got.Status, got.Error)
	}
}

// A routine that redeploys Pulse takes the API down with it. The commands carry
// on, and the next API process reports how they ended.
func TestRoutineSurvivesRestartAndDroppedConnection(t *testing.T) {
	g := newRoutineRig(t)
	run := g.run(t, g.routine(t, "", "echo first", "echo a; sleep 1; echo b", "echo third"))
	waitFor(t, "step 2", func() bool {
		r, _ := g.s.routines.get(g.org, run.ID)
		return strings.Contains(r.Steps[1].Output, "a")
	})
	g.s.routines.cancel()
	time.Sleep(50 * time.Millisecond)
	if r, _ := g.st.GetRun(g.org, run.ID); r.Status != model.RunRunning {
		t.Fatalf("shutdown ended the run: %s %s", r.Status, r.Error)
	}

	next := New(g.s.cfg, g.st, g.s.logger)
	g.attach(next)
	g.down.Store(true) // and the network is away for a moment too
	next.routines.resume()
	time.Sleep(100 * time.Millisecond)
	g.down.Store(false)
	got := g.finished(t, run.ID)
	if got.Status != model.RunSuccess || got.Steps[0].Output != "first\n" || got.Steps[1].Output != "a\nb\n" || got.Steps[2].Output != "third\n" {
		t.Fatalf("got %s %q %+v", got.Status, got.Error, got.Steps)
	}
}

func TestRoutineNotStartedBeforeRestartNeverRuns(t *testing.T) {
	g := newRoutineRig(t)
	_ = g.st.SaveRun(&model.RoutineRun{ID: "run_x", OrgID: g.org, ServerID: g.srv, Status: model.RunRunning, StartedAt: time.Now(), TimeoutMinutes: 5,
		Steps: []model.RunStep{{Name: "a", Run: "touch ran", Status: model.RunPending}}})
	g.s.routines.resume()
	if got := g.finished(t, "run_x"); got.Status != model.RunFailed {
		t.Fatal(got.Status)
	}
	if _, err := os.Stat(filepath.Join(g.home, "ran")); err == nil {
		t.Fatal("it ran after the restart")
	}
}

func TestOutputCleaner(t *testing.T) {
	raw := "\x1b[1;31mré\x1b[0m\r\n10%\r20%\r\n\x1b]0;title\x07ok\x00"
	for size := 1; size < 8; size++ {
		var c outputCleaner
		got := ""
		for i := 0; i < len(raw); i += size {
			end := min(i+size, len(raw))
			got += c.feed([]byte(raw[i:end]), end == len(raw))
		}
		if got != "ré\n10%\n20%\nok" {
			t.Errorf("chunks of %d: %q", size, got)
		}
	}
	var st model.RunStep
	appendOutput(&st, strings.Repeat("é", maxStepOutput))
	if len(st.Output) > maxStepOutput || st.Dropped+int64(len(st.Output)) != 2*maxStepOutput {
		t.Errorf("kept %d dropped %d", len(st.Output), st.Dropped)
	}
	tail := outputTail("x\nDB_PASSWORD=hunter2 ok\nhttps://me:tok@github.com/a\n", 5, 80)
	if strings.Contains(tail, "hunter2") || strings.Contains(tail, "tok@") {
		t.Errorf("secret in message: %q", tail)
	}
}

func TestRoutineAPI(t *testing.T) {
	g := newRoutineRig(t)
	ts := httptest.NewServer(g.s.Handler())
	defer ts.Close()
	call := loginClient(t, ts.URL)

	for _, bad := range []string{
		`{"name":"","steps":[{"run":"ls"}]}`, `{"name":"a","steps":[]}`, `{"name":"a","steps":[{"run":" "}]}`,
		`{"name":"a","dir":"~bob/x","steps":[{"run":"ls"}]}`, `{"name":"a","timeout_minutes":999,"steps":[{"run":"ls"}]}`,
	} {
		if code, body := call("POST", "/servers/"+g.srv+"/routines", bad); code != 400 {
			t.Errorf("%s: %d %s", bad, code, body)
		}
	}
	code, body := call("POST", "/servers/"+g.srv+"/routines", `{"name":"Hello","steps":[{"run":"echo héllo; echo more"}]}`)
	if code != 201 {
		t.Fatal(code, body)
	}
	var rt model.Routine
	_ = json.Unmarshal([]byte(body), &rt)
	if rt.TimeoutMinutes != 20 || rt.Steps[0].Name != "echo héllo; echo more" {
		t.Errorf("defaults: %+v", rt)
	}
	code, body = call("POST", "/routines/"+rt.ID+"/run", "")
	if code != 201 {
		t.Fatal(code, body)
	}
	var run model.RoutineRun
	_ = json.Unmarshal([]byte(body), &run)
	g.finished(t, run.ID)
	if _, body = call("GET", "/routine-runs/"+run.ID+"?step=0&offset=7", ""); !strings.Contains(body, `"output":"more\n"`) {
		t.Errorf("incremental read: %s", body)
	}
	code, body = call("GET", "/servers/"+g.srv+"/routines", "")
	if code != 200 || strings.Contains(body, "PRIVATE") || strings.Contains(body, `"key"`) || strings.Contains(body, "héllo\\n") {
		t.Errorf("list: %d %s", code, body)
	}

	// Another organisation sees none of it.
	hash, _ := auth.HashPassword("supersecret123")
	other, _, _ := g.st.SeedOrgOwner("Other", "other@example.com", hash)
	if _, err := g.st.GetRoutine(other.ID, rt.ID); err == nil {
		t.Error("routine visible across organisations")
	}
	if _, err := g.s.routines.get(other.ID, run.ID); err == nil {
		t.Error("run visible across organisations")
	}
	if _, err := g.s.routines.credentials(other.ID, g.srv); err == nil {
		t.Error("key usable across organisations")
	}
}

func TestRoutinesNeedASecret(t *testing.T) {
	s := New(&config.Config{EnableSSHConsole: true, SessionSecret: "short"}, store.NewMemory(), slog.New(slog.NewTextHandler(discard{}, nil)))
	if _, err := s.routines.start(&model.Routine{}, runRequest{}); err == nil {
		t.Fatal("ran without a secret to protect the keys")
	}
}

func press(from, chat, msg int64, data string) telegram.Update {
	return telegram.Update{Callback: &telegram.Callback{ID: "1", From: telegram.User{ID: from}, Data: data,
		Message: &telegram.Message{ID: msg, Chat: telegram.Chat{ID: chat, Type: "private"}}}}
}

func (g *routineRig) said(what string) bool {
	g.fake.mu.Lock()
	defer g.fake.mu.Unlock()
	return strings.Contains(strings.Join(append(append([]string{}, g.fake.sent...), g.fake.edits...), "\x00"), what)
}

func (g *routineRig) button(t *testing.T, prefix string) string {
	t.Helper()
	g.fake.mu.Lock()
	defer g.fake.mu.Unlock()
	m := regexp.MustCompile(regexp.QuoteMeta(prefix) + `[^"]*`).FindString(g.fake.rows)
	if m == "" || len(m) > 64 {
		t.Fatalf("no usable %q button in %s", prefix, g.fake.rows)
	}
	return m
}

func TestRoutineFromTelegram(t *testing.T) {
	g := newRoutineRig(t)
	ctx := context.Background()
	rt := g.routine(t, "", "echo building; sleep 0.2", "echo API_TOKEN=abc123; false")
	const me = int64(42)
	private := func(from int64, text string) telegram.Update {
		return telegram.Update{Message: &telegram.Message{Chat: telegram.Chat{ID: from, Type: "private"}, From: &telegram.User{ID: from, FirstName: "Sam"}, Text: text}}
	}
	runs := func() int { all, _ := g.st.ListRuns(g.org, g.srv, 50); return len(all) }

	// A stranger gets nothing, whatever they press.
	g.s.telegram.handleUpdate(ctx, private(me, "/routines"))
	g.s.telegram.handleUpdate(ctx, press(me, me, 7, "rt:r:"+rt.ID))
	if runs() != 0 || !g.said("Use from Telegram") || g.said("Redeploy") {
		t.Fatalf("stranger: %q", g.fake.sent)
	}

	inv, _ := g.s.telegram.invite(g.org, g.user, "owner@example.com")
	g.s.telegram.handleUpdate(ctx, private(me, "/start "+inv.Code))
	if !g.said("Linked to owner@example.com") || !g.said("What should I run?") {
		t.Fatalf("link: %q", g.fake.sent)
	}
	pick := g.button(t, "rt:r:")
	g.s.telegram.handleUpdate(ctx, private(99, "/start "+inv.Code))
	if ops, _ := g.st.FindTelegramOperators(99); len(ops) != 0 {
		t.Fatal("the code worked twice")
	}

	g.s.telegram.handleUpdate(ctx, press(me, me, 7, pick))
	if !g.said("Run it now?") {
		t.Fatalf("confirm: %q", g.fake.edits)
	}
	goButton := g.button(t, "rt:go:")
	// Not in a group, not an old button, not somebody else.
	g.s.telegram.handleUpdate(ctx, press(me, -100, 7, goButton))
	g.s.telegram.handleUpdate(ctx, press(99, 99, 7, goButton))
	g.s.telegram.handleUpdate(ctx, press(me, me, 7, "rt:go:"+rt.ID+":1"))
	if runs() != 0 {
		t.Fatal("a press that must not count started a run")
	}
	g.s.telegram.handleUpdate(ctx, press(me, me, 7, goButton))
	if runs() != 1 {
		t.Fatalf("not started: %q", g.fake.answers)
	}
	waitFor(t, "the result message", func() bool { return g.said("Redeploy &lt;shop&gt; failed") })
	if !g.said("building") || !g.said("▰") || g.said("abc123") {
		t.Errorf("progress wrong: %q", g.fake.edits)
	}
	// Telegram delivers the same press again.
	g.s.telegram.handleUpdate(ctx, press(me, me, 7, goButton))
	if runs() != 1 {
		t.Fatal("one confirmation started two runs")
	}

	// Switched off for the bot.
	rt.Telegram = false
	_ = g.st.SaveRoutine(rt)
	g.s.telegram.handleUpdate(ctx, press(me, me, 8, goButton))
	rt.Telegram = true
	_ = g.st.SaveRoutine(rt)
	// Demoted: the link is still there, the right is not.
	_, member, _ := g.st.FindLoginByEmail("owner@example.com")
	member.Role = model.RoleViewer
	g.s.telegram.handleUpdate(ctx, press(me, me, 9, goButton))
	if runs() != 1 {
		t.Fatal("ran without permission")
	}
}

func TestRoutineFolders(t *testing.T) {
	g := newRoutineRig(t)
	for _, d := range []string{"apps/my shop/.git", "apps/api/.git", "apps/node_modules/x/.git", "plain"} {
		_ = os.MkdirAll(filepath.Join(g.home, d), 0o755)
	}
	_ = os.WriteFile(filepath.Join(g.home, "apps/my shop/deploy.sh"), nil, 0o755)
	_ = os.WriteFile(filepath.Join(g.home, "apps/api/compose.yml"), nil, 0o644)
	out, _, err := localShell{g.home, g.down}.Exec(context.Background(), foldersScript)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]routineFolder{}
	for _, f := range parseFolders(out) {
		if !strings.HasPrefix(f.Path, "/") {
			got[f.Path] = f
		}
	}
	if len(got) != 2 || !got["apps/my shop"].Deploy || got["apps/my shop"].Compose || !got["apps/api"].Compose {
		t.Fatalf("got %+v", got)
	}
}

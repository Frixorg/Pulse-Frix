package httpx

import (
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/frix-me/pulse/api/internal/model"
)

// A routine runs on the server on its own, not inside Pulse's connection. Each
// run has a directory there with its script, one log and one exit code per
// step; Pulse starts it and then reads along. So a dropped connection does not
// stop a deploy half way, and neither does a routine that redeploys Pulse.

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func runDir(id string) string { return `"$HOME/.pulse/runs/"` + shQuote(id) }

// homePath turns a routine's folder into a shell word. Anything that is not
// absolute is relative to the home directory.
func homePath(dir string) string {
	if strings.HasPrefix(dir, "/") {
		return shQuote(path.Clean(dir))
	}
	dir = strings.TrimPrefix(strings.TrimPrefix(dir, "~"), "/")
	if dir == "" {
		return `"$HOME"`
	}
	return `"$HOME"/` + shQuote(path.Clean(dir))
}

// launchScript writes the run's files and starts it detached.
func launchScript(run *model.RoutineRun) string {
	var b strings.Builder
	b.WriteString("umask 077\nD=" + runDir(run.ID) + "\n")
	b.WriteString("[ -e \"$D/pid\" ] && exit 0\nmkdir -p \"$D\" || exit 3\n")
	for i, s := range run.Steps {
		// A step stops at its first failing line, like the routine itself.
		body := "cd " + homePath(run.Dir) + " || exit 1\nset -e\n" + s.Run + "\n"
		fmt.Fprintf(&b, "printf '%%s' %s > \"$D/%d.sh\" || exit 3\n", shQuote(body), i)
	}
	// A login shell, because that is where tools like nvm and pnpm are set up.
	// Nothing can be typed, so prompts fail at once instead of hanging.
	b.WriteString("cat > \"$D/run.sh\" <<'PULSE_RUN'\n" + `D=$1
N=$2
export GIT_TERMINAL_PROMPT=0 DEBIAN_FRONTEND=noninteractive TERM=dumb
if command -v bash >/dev/null 2>&1; then S=bash; else S=sh; fi
i=0
while [ "$i" -lt "$N" ]; do
  "$S" -l "$D/$i.sh" > "$D/$i.log" 2>&1 < /dev/null
  x=$?
  echo "$x" > "$D/$i.tmp" && mv "$D/$i.tmp" "$D/$i.exit"
  [ "$x" = 0 ] || exit 0
  i=$((i+1))
done
PULSE_RUN
cd "$HOME"
if command -v setsid >/dev/null 2>&1; then P=setsid; else P=nohup; fi
`)
	fmt.Fprintf(&b, "$P sh \"$D/run.sh\" \"$D\" %d > /dev/null 2>&1 < /dev/null &\necho $! > \"$D/pid\"\n", len(run.Steps))
	return b.String()
}

const pollChunk = 64 << 10

// pollScript prints one line of state, then the step's output from offset on.
// The exit code is read before the log, so once it is there the log is whole.
func pollScript(id string, step int, offset int64) string {
	return fmt.Sprintf(`D=%[1]s
[ -e "$D/pid" ] || { echo gone; exit 0; }
x=$(cat "$D/%[2]d.exit" 2>/dev/null)
if [ -z "$x" ] && ! kill -0 "$(cat "$D/pid")" 2>/dev/null; then
  x=$(cat "$D/%[2]d.exit" 2>/dev/null)
  [ -n "$x" ] || x=dead
fi
echo "${x:--}"
tail -c +%[3]d "$D/%[2]d.log" 2>/dev/null | head -c %[4]d
`, runDir(id), step, offset+1, pollChunk)
}

type pollState struct {
	Gone bool // the run's directory does not exist
	Dead bool // the run ended without an exit code: killed, or a reboot
	Exit *int
	Out  []byte
}

func parsePoll(out []byte) (pollState, bool) {
	head, rest, ok := strings.Cut(string(out), "\n")
	if !ok {
		return pollState{}, false
	}
	switch st := (pollState{Out: []byte(rest)}); head {
	case "gone":
		return pollState{Gone: true}, true
	case "dead":
		st.Dead = true
		return st, true
	case "-":
		return st, true
	default:
		n, err := strconv.Atoi(head)
		st.Exit = &n
		return st, err == nil
	}
}

// stopScript ends the run and everything it started that is still attached to
// it. With setsid the run leads its own process group.
func stopScript(id string) string {
	return "p=$(cat " + runDir(id) + `/pid) || exit 0
[ -n "$p" ] || exit 0
kill -TERM -- "-$p" 2>/dev/null || kill -TERM "$p" 2>/dev/null
for _ in 1 2 3 4 5; do kill -0 "$p" 2>/dev/null || break; sleep 1; done
kill -KILL -- "-$p" 2>/dev/null
exit 0
`
}

func cleanScript(id string) string { return "rm -rf " + runDir(id) + "\n" }

// foldersScript lists the git checkouts in the usual places, one per line:
// flags, a tab, then the path (relative when it is in the home directory).
const foldersScript = `
look() {
  [ -d "$1" ] && find "$1" -maxdepth "$2" \( -name node_modules -o -name .cache -o -name .npm -o -name .pulse \) -prune -o -name .git -prune -print 2>/dev/null
}
{ look "$HOME" 4; look /opt 3; look /srv 3; look /var/www 3; } | head -n 60 | while IFS= read -r g; do
  d=${g%/.git}
  f=g
  [ -f "$d/deploy.sh" ] && f=${f}d
  for c in compose.yml compose.yaml docker-compose.yml docker-compose.yaml; do
    [ -f "$d/$c" ] && { f=${f}c; break; }
  done
  case $d in "$HOME") continue ;; "$HOME"/*) d=${d#"$HOME"/} ;; esac
  printf '%s\t%s\n' "$f" "$d"
done
`

type routineFolder struct {
	Path    string `json:"path"`
	Deploy  bool   `json:"deploy"`  // has a deploy.sh
	Compose bool   `json:"compose"` // has a Compose file
}

func parseFolders(out []byte) []routineFolder {
	list, seen := []routineFolder{}, map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		flags, p, ok := strings.Cut(line, "\t")
		if !ok || p == "" || seen[p] {
			continue
		}
		seen[p] = true
		list = append(list, routineFolder{Path: strings.ToValidUTF8(p, "?"), Deploy: strings.Contains(flags, "d"), Compose: strings.Contains(flags, "c")})
	}
	return list
}

package httpx

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/frix-me/pulse/api/internal/model"
)

const maxStepOutput = 64 << 10 // the newest part of a longer log is kept

var (
	ansiSeq = regexp.MustCompile("\x1b(?:\\[[0-9;?]*[ -/]*[@-~]|\\][^\x07\x1b]*(?:\x07|\x1b\\\\)|[@-Z\\\\^_=>()][0-9A-B]?)")
	// Best effort, for text that leaves Pulse: NAME=secret and user:pass@host.
	secretPair = regexp.MustCompile(`(?i)([a-z0-9_-]*(?:password|passwd|secret|token|api_?key|private_?key)[a-z0-9_-]*["']?\s*[=:]\s*)("[^"]*"|'[^']*'|\S+)`)
	secretURL  = regexp.MustCompile(`(://[^\s/:@]*:)[^\s/@]+@`)
)

// outputCleaner turns raw command output into plain lines. It holds back a
// trailing partial escape sequence, character or carriage return until the rest
// arrives.
type outputCleaner struct{ rest string }

func (c *outputCleaner) feed(p []byte, final bool) string {
	s := c.rest + string(p)
	c.rest = ""
	if !final {
		cut := len(s)
		if i := strings.LastIndexByte(s, 0x1b); i >= 0 && len(s)-i < 32 && ansiSeq.FindStringIndex(s[i:]) == nil {
			cut = i
		}
		for n := 1; n < utf8.UTFMax && n <= cut; n++ {
			if b := s[cut-n]; utf8.RuneStart(b) {
				if !utf8.FullRuneInString(s[cut-n : cut]) {
					cut -= n
				}
				break
			}
		}
		if cut > 0 && s[cut-1] == '\r' {
			cut--
		}
		s, c.rest = s[:cut], s[cut:]
	}
	s = ansiSeq.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ToValidUTF8(s, "\uFFFD")
	return strings.Map(func(r rune) rune {
		if r < 32 && r != '\n' && r != '\t' || r == 127 {
			return -1
		}
		return r
	}, s)
}

func appendOutput(st *model.RunStep, s string) {
	st.Output += s
	if over := len(st.Output) - maxStepOutput; over > 0 {
		for over < len(st.Output) && !utf8.RuneStart(st.Output[over]) {
			over++
		}
		st.Output = strings.Clone(st.Output[over:])
		st.Dropped += int64(over)
	}
}

// outputTail returns the last lines of a log, short enough for a message and
// with anything that looks like a credential masked.
func outputTail(s string, lines, width int) string {
	var keep []string
	all := strings.Split(strings.TrimSpace(s), "\n")
	for i := len(all) - 1; i >= 0 && len(keep) < lines; i-- {
		l := strings.TrimRight(all[i], " \t")
		if l == "" {
			continue
		}
		l = secretPair.ReplaceAllString(l, "${1}•••")
		l = secretURL.ReplaceAllString(l, "${1}•••@")
		if r := []rune(l); len(r) > width {
			l = string(r[:width-1]) + "…"
		}
		keep = append([]string{l}, keep...)
	}
	return strings.Join(keep, "\n")
}

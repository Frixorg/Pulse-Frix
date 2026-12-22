//go:build !nosshconsole

package sshx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"

	gossh "golang.org/x/crypto/ssh"
)

type sshShell struct{ client *gossh.Client }

// Connect signs in to a host to run scripts on it.
func Connect(ctx context.Context, c Credentials) (Shell, error) {
	client, _, err := dialClient(ctx, c)
	if err != nil {
		return nil, err
	}
	go keepAlive(client)
	return &sshShell{client: client}, nil
}

func (s *sshShell) Close() error { return s.client.Close() }

func (s *sshShell) Exec(ctx context.Context, script string) ([]byte, int, error) {
	// Opening the channel can block for ever on a dead link, so it is inside
	// the part that ctx can abandon.
	type result struct {
		out  []byte
		exit int
		err  error
	}
	done := make(chan result, 1)
	go func() {
		session, err := s.client.NewSession()
		if err != nil {
			done <- result{err: err}
			return
		}
		defer session.Close()
		var out bytes.Buffer
		session.Stdin = strings.NewReader(script)
		session.Stdout = &out // stderr is discarded: scripts redirect what matters
		err = session.Run("/bin/sh -s")
		var ee *gossh.ExitError
		if errors.As(err, &ee) {
			done <- result{out: out.Bytes(), exit: ee.ExitStatus()}
			return
		}
		done <- result{out: out.Bytes(), err: err}
	}()
	select {
	case r := <-done:
		return r.out, r.exit, r.err
	case <-ctx.Done():
		_ = s.client.Close()
		return nil, 0, ctx.Err()
	}
}

// Uninstall removes the public half of privatePEM from the login user's
// authorized_keys. Nothing else in the file changes.
func Uninstall(ctx context.Context, sh Shell, privatePEM string) error {
	signer, err := gossh.ParsePrivateKey([]byte(privatePEM))
	if err != nil {
		return ErrBadKey
	}
	// "ssh-ed25519 AAAA…": the key itself, whatever its comment is.
	blob := strings.TrimSpace(string(gossh.MarshalAuthorizedKey(signer.PublicKey())))
	_, code, err := sh.Exec(ctx, fmt.Sprintf(`umask 077
f="$HOME/.ssh/authorized_keys"
[ -f "$f" ] || exit 0
t="$f.pulse-tmp"
grep -vF -- %s "$f" > "$t"
[ $? -le 1 ] || { rm -f "$t"; exit 1; }
cat "$t" > "$f" || exit 1
rm -f "$t"
`, shellQuote(blob)))
	if err == nil && code != 0 {
		err = errors.New("could not update authorized_keys")
	}
	return err
}

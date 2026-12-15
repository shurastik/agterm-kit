package harness

import (
	"context"
	"io"
	"os"
)

// caffeinateExec wraps inner so the inner exec runs under caffeinate -i: the
// process name is caffeinate, the args are -i, the original name and the
// original args. dir, env, stdin and out pass through unchanged and the inner
// error is returned as is. With an empty caffeinate path it calls inner
// unchanged.
func caffeinateExec(caffeinate string, inner StreamExec) StreamExec {
	if caffeinate == "" {
		return inner
	}
	return func(ctx context.Context, name string, args []string, dir string, env []string, stdin io.Reader, out io.Writer) error {
		return inner(ctx, caffeinate, append([]string{"-i", name}, args...), dir, env, stdin, out)
	}
}

// caffeinatePath resolves the macOS caffeinate utility: present and
// executable, else empty.
func caffeinatePath(isExec func(string) bool) string {
	if isExec("/usr/bin/caffeinate") {
		return "/usr/bin/caffeinate"
	}
	return ""
}

// isExecutable reports whether p is a regular, executable file.
func isExecutable(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular() && fi.Mode()&0o111 != 0
}

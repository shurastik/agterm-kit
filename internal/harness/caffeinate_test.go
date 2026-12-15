package harness

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

var errInner = errors.New("inner error")

// TestCaffeinateExecWrapsTheInnerExec checks that the wrapper runs the inner
// exec with caffeinate as the process name and -i, the original name and the
// original args as its arguments, passing dir, env, stdin and out through
// unchanged and returning the inner error as is.
func TestCaffeinateExecWrapsTheInnerExec(t *testing.T) {
	var gotName string
	var gotArgs []string
	var gotDir string
	var gotEnv []string
	var gotStdin string
	var gotOut io.Writer
	inner := func(_ context.Context, name string, args []string, dir string, env []string, stdin io.Reader, out io.Writer) error {
		gotName, gotArgs, gotDir, gotEnv = name, args, dir, env
		b, _ := io.ReadAll(stdin)
		gotStdin = string(b)
		gotOut = out
		return errInner
	}
	dir := t.TempDir()
	env := []string{"A=1"}
	stdin := strings.NewReader("PROMPT")
	var out bytes.Buffer
	err := caffeinateExec("/usr/bin/caffeinate", inner)(context.Background(), "claude", []string{"--model=m", "hi"}, dir, env, stdin, &out)
	if !errors.Is(err, errInner) {
		t.Fatalf("err = %v", err)
	}
	if gotName != "/usr/bin/caffeinate" {
		t.Errorf("name = %q", gotName)
	}
	if !reflect.DeepEqual(gotArgs, []string{"-i", "claude", "--model=m", "hi"}) {
		t.Errorf("args = %v", gotArgs)
	}
	if gotDir != dir {
		t.Errorf("dir = %q", gotDir)
	}
	if !reflect.DeepEqual(gotEnv, env) {
		t.Errorf("env = %v", gotEnv)
	}
	if gotStdin != "PROMPT" {
		t.Errorf("stdin = %q", gotStdin)
	}
	if gotOut != &out {
		t.Errorf("out = %v", gotOut)
	}
}

// TestCaffeinateExecEmptyPathCallsInnerUnchanged checks that with an empty
// caffeinate path the wrapper calls the inner exec unchanged.
func TestCaffeinateExecEmptyPathCallsInnerUnchanged(t *testing.T) {
	var gotName string
	var gotArgs []string
	inner := func(_ context.Context, name string, args []string, _ string, _ []string, _ io.Reader, _ io.Writer) error {
		gotName, gotArgs = name, args
		return nil
	}
	err := caffeinateExec("", inner)(context.Background(), "claude", []string{"--model=m", "hi"}, t.TempDir(), nil, strings.NewReader(""), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if gotName != "claude" {
		t.Errorf("name = %q", gotName)
	}
	if !reflect.DeepEqual(gotArgs, []string{"--model=m", "hi"}) {
		t.Errorf("args = %v", gotArgs)
	}
}

// writeCaffeinateStandIn writes a temp script standing in for caffeinate: it
// drops the -i flag and execs the remaining args.
func writeCaffeinateStandIn(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "caffeinate")
	script := "#!/bin/sh\nif [ \"$1\" = \"-i\" ]; then shift; fi\nexec \"$@\"\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestCaffeinateExecNonZeroExitIsAnError checks that a non-zero exit of the
// wrapped command still comes back as an error.
func TestCaffeinateExecNonZeroExitIsAnError(t *testing.T) {
	standIn := writeCaffeinateStandIn(t)
	var out bytes.Buffer
	err := caffeinateExec(standIn, RunStreaming)(context.Background(), "sh", []string{"-c", "exit 3"}, t.TempDir(), os.Environ(), strings.NewReader(""), &out)
	if err == nil {
		t.Fatal("non-zero exit of the wrapped command must return an error")
	}
}

// TestCaffeinateExecCancellationStopsTheWholeGroup checks that cancellation of
// the wrapped command stops the whole process group.
func TestCaffeinateExecCancellationStopsTheWholeGroup(t *testing.T) {
	shortGraces(t)
	standIn := writeCaffeinateStandIn(t)
	ctx, cancel := context.WithCancel(context.Background())
	var out bytes.Buffer
	done := make(chan error, 1)
	go func() {
		done <- caffeinateExec(standIn, RunStreaming)(ctx, "sh", []string{"-c", "(sleep 30; echo late) & echo started; wait"}, t.TempDir(), os.Environ(), strings.NewReader(""), &out)
	}()
	time.Sleep(300 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("cancelled run must return an error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("RunStreaming still blocked 5s after cancel")
	}
	if strings.Contains(out.String(), "late") {
		t.Fatal("grandchild survived")
	}
}

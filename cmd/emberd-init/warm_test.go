package main

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/hdprajwal/emberd/pkg/proto"
)

// newTestWarm starts a warm interpreter for a test. Runs are double-forked and
// reparent to PID 1 in the guest; here the test process becomes a subreaper so
// they reparent to it instead.
func newTestWarm(t *testing.T) (*childReaper, *warmInterpreter) {
	t.Helper()
	if err := unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0); err != nil {
		t.Skipf("cannot become child subreaper: %v", err)
	}
	r := newChildReaper()
	r.start()
	w := newWarmInterpreter(r, "python3")
	if w == nil {
		t.Fatal("newWarmInterpreter returned nil for python3")
	}
	t.Cleanup(func() {
		select {
		case c := <-w.spare:
			c.conn.Close()
		default:
		}
		w.mu.Lock()
		s := w.server
		w.mu.Unlock()
		if s != nil {
			s.stop()
			<-s.dead
		}
		r.stop()
		_ = unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 0, 0, 0, 0)
	})
	return r, w
}

// runWarm runs req and fails the test if it had to fall back.
func runWarm(t *testing.T, r *childReaper, w *warmInterpreter, req proto.ExecRequest) proto.ExecResult {
	t.Helper()
	if w.acquire(context.Background()) == nil {
		t.Fatal("warm interpreter unavailable")
	}
	// An interpreter that does not exist makes a fallback visible as an error.
	return runExec(context.Background(), r, w, "no-such-interpreter", req)
}

func TestNewWarmInterpreterOnlyForPython(t *testing.T) {
	if w := newWarmInterpreter(newChildReaper(), "/bin/sh"); w != nil {
		t.Error("got a warm interpreter for /bin/sh")
	}
	if w := newWarmInterpreter(nil, "python3"); w != nil {
		t.Error("got a warm interpreter without a reaper")
	}
}

// TestWarmMatchesPython runs each program both warm and under a freshly started
// python3. Whatever the program prints and returns must be the same.
func TestWarmMatchesPython(t *testing.T) {
	r, w := newTestWarm(t)

	cases := []struct {
		name, code, stdin string
	}{
		{name: "stdout", code: "print('hello')"},
		{name: "stdin", code: "import sys; print(sys.stdin.readline(), sys.stdin.read().upper())", stdin: "a\nb\nc"},
		{name: "stdin not consumed", code: "print('ok')", stdin: strings.Repeat("y", 1<<20)},
		{name: "large output", code: "print('x' * (1 << 20))"},
		{name: "exit code", code: "import sys; sys.exit(3)"},
		{name: "exit none", code: "import sys; sys.exit()"},
		{name: "exit negative", code: "import sys; sys.exit(-1)"},
		{name: "exit message", code: "import sys; sys.exit('bad')"},
		{name: "os._exit", code: "import os; os._exit(4)"},
		{name: "killed", code: "import os; os.kill(os.getpid(), 9)"},
		{name: "keyboard interrupt", code: "print('x'); raise KeyboardInterrupt"},
		{name: "traceback", code: "def f():\n    1/0\nf()"},
		{name: "chained traceback", code: "try:\n    1/0\nexcept Exception as e:\n    raise ValueError('v') from e"},
		{name: "syntax error", code: "x = = 1"},
		{name: "source encoding", code: "# -*- coding: latin-1 -*-\nprint(len('\xe9'))"},
		{name: "custom excepthook", code: "import sys\nsys.excepthook = lambda t, v, tb: print('hook', t.__name__)\n1/0"},
		{name: "main guard", code: "if __name__ == '__main__': print('main')"},
		{name: "main attributes", code: "import sys\nprint(__file__ == sys.argv[0], len(sys.argv), __spec__, __package__, type(__loader__).__name__, type(__builtins__))\nprint(sys.modules['__main__'].__dict__ is globals())"},
		{name: "sys.path", code: "import sys, os; print(sys.path[0] == os.path.dirname(__file__), len(sys.path))"},
		{name: "streams", code: "import sys\nfor s in sys.stdin, sys.stdout, sys.stderr: print(s.encoding, s.errors, s.line_buffering, s.seekable(), s.isatty())"},
		{name: "blocking stdio", code: "import os; print([os.get_blocking(i) for i in range(3)])"},
		{name: "no extra descriptors", code: "import os\nfor fd in range(3, 64):\n    try: os.fstat(fd)\n    except OSError: continue\n    print('open', fd)"},
		{name: "process group leader", code: "import os; print(os.getpgid(0) == os.getpid())"},
		{name: "signals", code: "import signal; print(signal.getsignal(signal.SIGINT), signal.getsignal(signal.SIGTERM), signal.pthread_sigmask(signal.SIG_BLOCK, []))"},
		{name: "atexit", code: "import atexit; atexit.register(print, 'bye')"},
		{name: "thread outlives main", code: "import threading, time\nthreading.Thread(target=lambda: (time.sleep(.05), print('done'))).start()"},
		{name: "daemon thread", code: "import threading, time\nthreading.Thread(target=time.sleep, args=(60,), daemon=True).start(); print('ok')"},
		{name: "executor", code: "from concurrent.futures import ThreadPoolExecutor\nThreadPoolExecutor().submit(print, 'ran')"},
		{name: "finalizer", code: "class A:\n    def __del__(self): print('del', helper())\ndef helper(): return 1\na = A()"},
		{name: "c stdio", code: "import ctypes; ctypes.CDLL(None).printf(b'from c')"},
		{name: "subprocess", code: "import subprocess, sys; print(subprocess.run([sys.executable, '-c', 'print(6*7)'], capture_output=True, text=True).stdout)"},
		{name: "fork", code: "import os\npid = os.fork()\nif pid: os.waitpid(pid, 0)\nprint('child' if pid == 0 else 'parent')"},
		{name: "multiprocessing", code: "import multiprocessing as mp\ndef f(x): return x * x\nif __name__ == '__main__':\n    with mp.get_context('fork').Pool(2) as p: print(p.map(f, range(4)))"},
		{name: "multiprocessing spawn", code: "import multiprocessing as mp\ndef f(x): return x * x\nif __name__ == '__main__':\n    with mp.get_context('spawn').Pool(1) as p: print(p.map(f, range(4)))"},
		{name: "pickle main class", code: "import pickle\nclass A: pass\nprint(type(pickle.loads(pickle.dumps(A()))) is A)"},
	}
	// The code file has a random name and shows up in tracebacks.
	normalize := func(s string) string {
		for {
			i := strings.Index(s, "emberd-code-")
			if i < 0 {
				return s
			}
			j := i + len("emberd-code-")
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
			s = s[:i] + "CODE" + s[j:]
		}
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := proto.ExecRequest{Code: tc.code, Stdin: tc.stdin, TimeoutMs: 20000}
			want := runExec(context.Background(), r, nil, "python3", req)
			for _, spare := range []bool{false, true} {
				if spare {
					w.refill()
					if len(w.spare) != 1 {
						t.Fatal("refill did not leave a spare child")
					}
				}
				got := runWarm(t, r, w, req)
				if got.ExitCode != want.ExitCode || got.Error != want.Error {
					t.Errorf("spare=%t: exit = %d (error %q), want %d (error %q)", spare, got.ExitCode, got.Error, want.ExitCode, want.Error)
				}
				if g, w := normalize(got.Stdout), normalize(want.Stdout); g != w {
					t.Errorf("spare=%t: stdout = %.400q, want %.400q", spare, g, w)
				}
				if g, w := normalize(got.Stderr), normalize(want.Stderr); g != w {
					t.Errorf("spare=%t: stderr = %q, want %q", spare, g, w)
				}
			}
		})
	}
}

// TestWarmFlushesOpenFiles checks that data written to a file the program never
// closed reaches the file, wherever the program left the reference.
func TestWarmFlushesOpenFiles(t *testing.T) {
	r, w := newTestWarm(t)
	for name, code := range map[string]string{
		"global":             "f = open(PATH, 'w'); f.write('data')",
		"reference cycle":    "f = open(PATH, 'w'); f.write('data'); g = lambda: f",
		"binary":             "f = open(PATH, 'wb'); f.write(b'data')",
		"imported module":    "import sys, types\nm = sys.modules['m'] = types.ModuleType('m')\nm.f = open(PATH, 'w'); m.f.write('data')",
		"preloaded module":   "import json\njson.f = open(PATH, 'w'); json.f.write('data')",
		"after exception":    "f = open(PATH, 'w'); f.write('data'); 1/0",
		"daemon thread live": "import threading, time\nthreading.Thread(target=time.sleep, args=(60,), daemon=True).start()\nf = open(PATH, 'w'); f.write('data')",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "out")
			res := runWarm(t, r, w, proto.ExecRequest{Code: "PATH = " + strconv.Quote(path) + "\n" + code, TimeoutMs: 20000})
			if b, err := os.ReadFile(path); string(b) != "data" {
				t.Errorf("file holds %q (%v), want %q; result %+v", b, err, "data", res)
			}
		})
	}
}

// TestWarmRunsAreIsolated checks that Python state set by one run is not visible
// to the next.
func TestWarmRunsAreIsolated(t *testing.T) {
	r, w := newTestWarm(t)
	runWarm(t, r, w, proto.ExecRequest{Code: "import builtins, json, os\nleak = builtins.leak = json.leak = 1\nos.environ['LEAK'] = '1'\nos.chdir('/tmp')"})
	res := runWarm(t, r, w, proto.ExecRequest{Code: "import builtins, json, os\nprint('leak' in globals(), hasattr(builtins, 'leak'), hasattr(json, 'leak'), 'LEAK' in os.environ, os.getcwd() == '/tmp')"})
	if want := "False False False False False\n"; res.Stdout != want {
		t.Fatalf("stdout = %q (stderr %q), want %q", res.Stdout, res.Stderr, want)
	}
}

// TestWarmRandomDiverges guards against children sharing the server's
// random-number state.
func TestWarmRandomDiverges(t *testing.T) {
	r, w := newTestWarm(t)
	req := proto.ExecRequest{Code: "import random; print(random.random())"}
	a, b := runWarm(t, r, w, req), runWarm(t, r, w, req)
	if a.Stdout == "" || a.Stdout == b.Stdout {
		t.Fatalf("two runs drew %q and %q", a.Stdout, b.Stdout)
	}
}

func TestWarmConcurrentRuns(t *testing.T) {
	r, w := newTestWarm(t)
	if w.acquire(context.Background()) == nil {
		t.Fatal("warm interpreter unavailable")
	}
	start := time.Now()
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Go(func() {
			res := runExec(context.Background(), r, w, "no-such-interpreter", proto.ExecRequest{
				Code:  "import sys, time; time.sleep(.3); print(sys.stdin.read()); sys.exit(int(sys.argv is None))",
				Stdin: strconv.Itoa(i),
			})
			if want := strconv.Itoa(i) + "\n"; res.Stdout != want || res.Error != "" {
				t.Errorf("run %d: stdout %q, error %q, stderr %q", i, res.Stdout, res.Error, res.Stderr)
			}
		})
	}
	wg.Wait()
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("16 concurrent 0.3s runs took %s; they are not running in parallel", d)
	}
}

// TestWarmTimeout checks that a timeout is prompt and kills what the run
// spawned, including when only a background process still holds the output pipe.
func TestWarmTimeout(t *testing.T) {
	r, w := newTestWarm(t)
	for name, code := range map[string]string{
		"main process":       "import time; time.sleep(30)",
		"child process":      "import subprocess; subprocess.run(['sleep', '30'])",
		"background process": "import subprocess; subprocess.Popen(['sleep', '30'])",
		"escaped group":      "import subprocess; subprocess.Popen(['sleep', '5'], start_new_session=True)",
	} {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			res := runWarm(t, r, w, proto.ExecRequest{Code: code, TimeoutMs: 300})
			if d := time.Since(start); d > 3*time.Second {
				t.Errorf("took %s", d)
			}
			if res.ExitCode != -1 || res.Error != "execution timed out" {
				t.Errorf("exit = %d, error = %q", res.ExitCode, res.Error)
			}
		})
	}
}

// serverPid finds this process's warm server child in /proc.
func serverPid(t *testing.T) int {
	t.Helper()
	self := strconv.Itoa(os.Getpid())
	entries, err := os.ReadDir("/proc")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		cmdline, _ := os.ReadFile("/proc/" + e.Name() + "/cmdline")
		stat, _ := os.ReadFile("/proc/" + e.Name() + "/stat")
		fields := strings.Fields(string(stat[strings.LastIndex(string(stat), ")")+1:]))
		if strings.Contains(string(cmdline), "emberd-warm-") && len(fields) > 1 && fields[1] == self {
			return pid
		}
	}
	t.Fatal("server process not found")
	return 0
}

// TestWarmServerKilled checks that code which kills the server still completes,
// the following run falls back, and a replacement then takes over.
func TestWarmServerKilled(t *testing.T) {
	r, w := newTestWarm(t)
	first := w.acquire(context.Background())
	if first == nil {
		t.Fatal("warm interpreter unavailable")
	}
	pid := serverPid(t)
	res := runWarm(t, r, w, proto.ExecRequest{
		Code: "import os, time; os.kill(" + strconv.Itoa(pid) + ", 9); time.sleep(.2); print('alive'); raise SystemExit(5)",
	})
	if res.Stdout != "alive\n" || res.ExitCode != 5 {
		t.Fatalf("run that killed the server: exit %d, stdout %q, error %q", res.ExitCode, res.Stdout, res.Error)
	}
	<-first.dead

	if res := runExec(context.Background(), r, w, "python3", proto.ExecRequest{Code: "print('fallback')"}); res.Stdout != "fallback\n" {
		t.Fatalf("fallback run: %+v", res)
	}
	if res := runWarm(t, r, w, proto.ExecRequest{Code: "print('again')"}); res.Stdout != "again\n" {
		t.Fatalf("run after replacement: %+v", res)
	}
}

// TestWarmSpareKilled checks that a run survives its spare child having been
// killed, and that the code still runs exactly once.
func TestWarmSpareKilled(t *testing.T) {
	r, w := newTestWarm(t)
	w.refill()
	c := <-w.spare
	if err := syscall.Kill(c.pid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	w.spare <- c
	res := runWarm(t, r, w, proto.ExecRequest{Code: "print('ok')"})
	if res.Stdout != "ok\n" || res.ExitCode != 0 {
		t.Fatalf("result = %+v", res)
	}
}

// TestWarmServerStuck checks that a stopped server delays one run by the
// handshake timeout, does not make that run execute twice, and is replaced.
func TestWarmServerStuck(t *testing.T) {
	r, w := newTestWarm(t)
	first := w.acquire(context.Background())
	if first == nil {
		t.Fatal("warm interpreter unavailable")
	}
	if err := syscall.Kill(serverPid(t), syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "marker")
	res := runExec(context.Background(), r, w, "python3", proto.ExecRequest{
		Code: "open(" + strconv.Quote(marker) + ", 'a').write('x'); print('ok')",
	})
	if res.Stdout != "ok\n" {
		t.Fatalf("run against a stopped server: %+v", res)
	}
	<-first.dead
	if b, _ := os.ReadFile(marker); string(b) != "x" {
		t.Fatalf("code ran %d times, want once", len(b))
	}
	runExec(context.Background(), r, w, "python3", proto.ExecRequest{Code: "pass"})
	if res := runWarm(t, r, w, proto.ExecRequest{Code: "print('again')"}); res.Stdout != "again\n" {
		t.Fatalf("run after replacement: %+v", res)
	}
}

// TestWarmServerCannotStart checks that an interpreter unable to run the server
// disables it for good instead of retrying on every exec.
func TestWarmServerCannotStart(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "python3")
	if err := os.WriteFile(bad, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := newChildReaper()
	r.start()
	defer r.stop()
	w := newWarmInterpreter(r, bad)
	if w == nil {
		t.Fatal("newWarmInterpreter returned nil")
	}
	for range 2 {
		if res := runExec(context.Background(), r, w, "python3", proto.ExecRequest{Code: "print('ok')"}); res.Stdout != "ok\n" {
			t.Fatalf("result = %+v", res)
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.server != nil {
		t.Error("server still set after failing to start")
	}
}

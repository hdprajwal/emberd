package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// warmPythonSource is the server program; its docstring describes the protocol.
//
//go:embed warm_python.py
var warmPythonSource string

// errWarmUnavailable means the warm interpreter did not run the code and never
// will, so the caller can safely start an interpreter the ordinary way.
var errWarmUnavailable = errors.New("warm interpreter unavailable")

// warmHandshakeTimeout bounds how long to wait for the server to fork.
const warmHandshakeTimeout = 2 * time.Second

// warmStartTimeout bounds how long a run waits for a starting server.
const warmStartTimeout = 10 * time.Second

// warmInterpreter keeps an already-started Python process that forks a child
// per exec, which skips interpreter startup. It also keeps one child forked
// ahead, so a run usually does not wait for the fork either. Both are part of
// the guest's memory image, so a restored sandbox wakes with them already there.
//
// Submitted code is root in the guest and can kill the server. That costs only
// speed: the run in progress is unaffected, the next one falls back to a normal
// interpreter start, and a replacement server starts in the background.
type warmInterpreter struct {
	interpreter string
	reaper      *childReaper

	mu     sync.Mutex
	server *warmServer // nil once the interpreter proved unable to run it

	refilling sync.Mutex
	spare     chan *warmChild // at most one child, forked ahead of need
}

// warmServer is one incarnation of the server process.
type warmServer struct {
	control *net.UnixConn
	ready   chan struct{}      // closed when the server can take requests
	dead    chan struct{}      // closed when the server process is gone
	stop    context.CancelFunc // kills the server process
}

// newWarmInterpreter starts a warm server for interpreter, or returns nil when
// the interpreter is not Python. It does not wait for the server to be ready.
// The reaper is required: runs are reparented to PID 1 and only it sees them
// exit.
func newWarmInterpreter(reaper *childReaper, interpreter string) *warmInterpreter {
	if reaper == nil || !strings.HasPrefix(filepath.Base(interpreter), "python3") {
		return nil
	}
	w := &warmInterpreter{interpreter: interpreter, reaper: reaper, spare: make(chan *warmChild, 1)}
	server, err := w.startServer()
	if err != nil {
		log.Printf("warm interpreter: %v", err)
		return nil
	}
	w.server = server
	return w
}

// startServer launches a server process and returns without waiting for it.
func (w *warmInterpreter) startServer() (*warmServer, error) {
	control, remote, err := socketPair(unix.SOCK_SEQPACKET)
	if err != nil {
		return nil, err
	}
	// Run from a file rather than -c so the program text does not show up in the
	// process's command line, where a `pkill -f` pattern could match it.
	script, err := os.CreateTemp("", "emberd-warm-*")
	if err == nil {
		_, err = script.WriteString(warmPythonSource)
		err = errors.Join(err, script.Close())
	}
	if err != nil {
		control.Close()
		remote.Close()
		return nil, fmt.Errorf("write server program: %w", err)
	}

	// Give the server pipes for stdio, as a run will have. Python caches
	// properties of these streams at startup and the children inherit them.
	cmd := exec.Command(w.interpreter, script.Name())
	cmd.Stdin = strings.NewReader("")
	cmd.Stdout = io.Discard
	cmd.Stderr = log.Writer()
	cmd.ExtraFiles = []*os.File{remote} // fd 3

	ctx, stop := context.WithCancel(context.Background())
	s := &warmServer{control: control, ready: make(chan struct{}), dead: make(chan struct{}), stop: stop}
	go func() {
		defer os.Remove(script.Name())
		var b [1]byte
		if _, err := control.Read(b[:]); err == nil {
			close(s.ready)
		}
	}()
	go func() {
		if _, err := w.reaper.run(ctx, cmd); err != nil {
			log.Printf("warm interpreter: %v", err)
		}
		stop()
		remote.Close()
		control.Close()
		close(s.dead)
	}()
	return s, nil
}

// acquire returns a server that is ready to fork, or nil if there is none. It
// waits for one that is still starting, since that takes about as long as
// starting an interpreter would.
func (w *warmInterpreter) acquire(ctx context.Context) *warmServer {
	w.mu.Lock()
	s := w.server
	w.mu.Unlock()
	if s == nil {
		return nil
	}

	timeout := time.NewTimer(warmStartTimeout)
	defer timeout.Stop()
	select {
	case <-s.ready:
	case <-s.dead:
	case <-ctx.Done():
		return nil
	case <-timeout.C:
		s.stop()
		return nil
	}
	select {
	case <-s.dead:
		w.replace(s)
		return nil
	default:
		return s
	}
}

// replace starts a successor for a dead server. One that never became ready is
// not replaced: the interpreter cannot run it, and trying again would only fail
// again.
func (w *warmInterpreter) replace(old *warmServer) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.server != old {
		return // another run already did
	}
	w.server = nil
	select {
	case <-old.ready:
	default:
		log.Printf("warm interpreter: server exited before it was ready; disabled")
		return
	}
	next, err := w.startServer()
	if err != nil {
		log.Printf("warm interpreter: %v", err)
		return
	}
	w.server = next
}

// refill forks a child ahead of the next run, if there is not one already. Call
// it when the guest is otherwise idle.
func (w *warmInterpreter) refill() {
	if !w.refilling.TryLock() {
		return
	}
	defer w.refilling.Unlock()
	if len(w.spare) > 0 {
		return
	}
	if c, err := w.fork(context.Background()); err == nil {
		w.spare <- c // has room: refill is the only sender
	}
}

// run executes the code file in a child of the warm server. It has the same
// contract as launchAndWait, plus errWarmUnavailable when the code was not run
// at all.
func (w *warmInterpreter) run(ctx context.Context, codePath, stdin string, stdout, stderr *bytes.Buffer) (exitCode int, err error) {
	stdio, err := newStdioPipes()
	if err != nil {
		return -1, errWarmUnavailable
	}
	defer stdio.closeLocal()

	c, err := w.startChild(ctx, codePath, stdio)
	stdio.closeRemote()
	if err != nil {
		return -1, err
	}

	go func() {
		_, _ = io.WriteString(stdio.stdin, stdin)
		_ = stdio.stdin.Close()
	}()
	copied := make(chan struct{})
	go func() {
		defer close(copied)
		var wg sync.WaitGroup
		wg.Go(func() { _, _ = io.Copy(stdout, stdio.stdout) })
		wg.Go(func() { _, _ = io.Copy(stderr, stdio.stderr) })
		wg.Wait()
	}()

	ws := waitChild(ctx, c.pid, c.exited)

	// Something the run left in the background may still hold the output pipes.
	// Wait for it like os/exec does, but not past the deadline.
	select {
	case <-copied:
	case <-ctx.Done():
		_ = syscall.Kill(-c.pid, syscall.SIGKILL)
		_ = stdio.stdout.SetReadDeadline(time.Now())
		_ = stdio.stderr.SetReadDeadline(time.Now())
		<-copied
	}
	return exitStatus(ws), nil
}

// startChild starts the code in the spare child if it is usable, otherwise in a
// newly forked one.
func (w *warmInterpreter) startChild(ctx context.Context, codePath string, stdio *stdioPipes) (*warmChild, error) {
	select {
	case c := <-w.spare:
		// Submitted code may have killed the spare while it waited.
		if err := w.start(ctx, c, codePath, stdio); !errors.Is(err, errWarmUnavailable) {
			return c, err
		}
	default:
	}
	c, err := w.fork(ctx)
	if err != nil {
		return nil, err
	}
	return c, w.start(ctx, c, codePath, stdio)
}

// warmChild is a forked process waiting to be given code. Its pid is registered
// with the reaper.
type warmChild struct {
	conn   *net.UnixConn
	pid    int
	exited <-chan syscall.WaitStatus
}

// fork asks the server for a child. The only error is errWarmUnavailable.
func (w *warmInterpreter) fork(ctx context.Context) (*warmChild, error) {
	s := w.acquire(ctx)
	if s == nil {
		return nil, errWarmUnavailable
	}
	conn, remote, err := socketPair(unix.SOCK_SEQPACKET)
	if err != nil {
		return nil, errWarmUnavailable
	}
	deadline := time.Now().Add(warmHandshakeTimeout)
	_ = s.control.SetWriteDeadline(deadline)
	_, _, err = s.control.WriteMsgUnix([]byte("F"), unix.UnixRights(int(remote.Fd())), nil)
	remote.Close()

	var pid [4]byte
	if err == nil {
		_ = conn.SetReadDeadline(deadline)
		_, err = io.ReadFull(conn, pid[:])
	}
	if err != nil {
		// If the server is stuck, get rid of it so the next run replaces it.
		if errors.Is(err, os.ErrDeadlineExceeded) {
			s.stop()
		}
		conn.Close() // a child that is merely late sees this and exits
		return nil, errWarmUnavailable
	}
	_ = conn.SetReadDeadline(time.Time{})

	c := &warmChild{conn: conn, pid: int(binary.LittleEndian.Uint32(pid[:]))}
	c.exited = w.reaper.register(c.pid)
	return c, nil
}

// start gives the child its code and returns once it is about to run it. The
// child is used up whether or not this succeeds.
func (w *warmInterpreter) start(ctx context.Context, c *warmChild, codePath string, stdio *stdioPipes) error {
	defer c.conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = c.conn.SetDeadline(time.Now()) })
	defer stop()

	_, _, err := c.conn.WriteMsgUnix([]byte(codePath), stdio.rights(), nil)
	if err == nil {
		// The code may start from here on, so only a closed socket proves that it
		// did not. A timeout must not fall back, or the code could run twice.
		var started [1]byte
		_, err = io.ReadFull(c.conn, started[:])
	}
	if err == nil {
		return nil
	}
	w.reaper.unregister(c.pid)
	if ctx.Err() != nil {
		_ = syscall.Kill(-c.pid, syscall.SIGKILL)
		return ctx.Err()
	}
	return errWarmUnavailable
}

// stdioPipes holds both ends of a run's three standard streams.
type stdioPipes struct {
	stdin, stdout, stderr                *os.File // emberd-init's ends
	childStdin, childStdout, childStderr *os.File
}

func newStdioPipes() (*stdioPipes, error) {
	var p stdioPipes
	var errs [3]error
	p.childStdin, p.stdin, errs[0] = os.Pipe()
	p.stdout, p.childStdout, errs[1] = os.Pipe()
	p.stderr, p.childStderr, errs[2] = os.Pipe()
	if err := errors.Join(errs[:]...); err != nil {
		p.closeLocal()
		p.closeRemote()
		return nil, err
	}
	// Go makes pipes non-blocking for its own poller; programs expect blocking
	// standard streams.
	for _, f := range []*os.File{p.childStdin, p.childStdout, p.childStderr} {
		_ = unix.SetNonblock(int(f.Fd()), false)
	}
	return &p, nil
}

// rights encodes the child's ends for sending over a Unix socket.
func (p *stdioPipes) rights() []byte {
	return unix.UnixRights(int(p.childStdin.Fd()), int(p.childStdout.Fd()), int(p.childStderr.Fd()))
}

// Closing a nil *os.File only returns an error, so a partly built set is fine.
func (p *stdioPipes) closeLocal()  { closeAll(p.stdin, p.stdout, p.stderr) }
func (p *stdioPipes) closeRemote() { closeAll(p.childStdin, p.childStdout, p.childStderr) }

func closeAll(files ...*os.File) {
	for _, f := range files {
		_ = f.Close()
	}
}

// socketPair returns a connected Unix socket pair: one end for this process, the
// other as a file to hand to a child. Both are close-on-exec.
func socketPair(sockType int) (*net.UnixConn, *os.File, error) {
	fds, err := unix.Socketpair(unix.AF_UNIX, sockType|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("create socket pair: %w", err)
	}
	local := os.NewFile(uintptr(fds[0]), "warm-local")
	remote := os.NewFile(uintptr(fds[1]), "warm-remote")
	conn, err := net.FileConn(local) // dups the descriptor
	local.Close()
	if err != nil {
		remote.Close()
		return nil, nil, fmt.Errorf("wrap socket: %w", err)
	}
	return conn.(*net.UnixConn), remote, nil
}

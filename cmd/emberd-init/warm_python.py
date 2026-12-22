"""Warm Python server run by emberd-init (see warm.go).

Starting python3 costs several milliseconds per exec, nearly all of it
interpreter startup. This process pays that once, then forks a child for every
run. A child gets a fresh __main__ and its own process, so no Python state
carries over from one run to the next.

Protocol. fd 3 is a SOCK_SEQPACKET control socket. The server sends b"R" when it
is ready to fork. Each message after that asks for one child and carries one end
of a SOCK_SEQPACKET run socket.

The child is double-forked so that it reparents to PID 1, whose reaper already
collects exit statuses. It sends its pid on the run socket and waits, possibly
for a long time: emberd-init forks a child ahead of need. To use it, emberd-init
sends the path of the code file with stdin, stdout, and stderr attached, and the
child answers one byte just before it runs the code. If emberd-init sees the run
socket close without that byte, it knows the code never started and can safely
run it the ordinary way.
"""
import sys

# Drop the script's own directory (/tmp) before importing anything: an earlier
# run may have left a json.py there, and it must not end up in the server.
del sys.path[0]

import _thread
import atexit
import gc
import io
import os
import signal
import socket
import struct
import threading
import types

# Common, cheap, and free of side effects. Runs get these for the price of a
# dict lookup.
import collections, datetime, functools, itertools, json, math, random, re  # noqa: E401,F401

CONTROL_FD = 3


def serve():
    """Fork a child per request. Returns the code path, in a child only."""
    control = socket.socket(fileno=CONTROL_FD)
    control.set_inheritable(False)
    control.send(b"R")
    while True:
        msg, fds, _, _ = socket.recv_fds(control, 1, 1)
        if not msg:
            os._exit(0)  # emberd-init closed the control socket
        try:
            pid = os.fork()
        except OSError:
            pid = -1  # closing the run socket below tells emberd-init
        if pid == 0:
            try:
                if os.fork():
                    os._exit(0)
                control.close()
                return wait_for_run(fds[0])
            except BaseException:
                os._exit(1)
        for fd in fds:
            os.close(fd)
        if pid > 0:
            os.waitpid(pid, 0)


def wait_for_run(fd):
    """Wait to be given code to run, take over its stdio, and return its path."""
    os.setpgid(0, 0)  # own group, so a timeout kills everything the run spawns
    with socket.socket(fileno=fd) as run:
        run.send(struct.pack("<I", os.getpid()))
        path, fds, _, _ = socket.recv_fds(run, 4096, 3)
        if not path:
            os._exit(0)  # not needed after all
        for target, fd in enumerate(fds):
            os.dup2(fd, target)
            os.close(fd)
        # This child may have been forked before the sandbox snapshot was taken.
        # Without a new seed, every sandbox would draw the same numbers.
        random.seed()
        run.send(b"S")
    return os.fsdecode(path)


def run_code(path):
    """Run the file as `python3 path` would and return its exit code."""
    main = types.ModuleType("__main__")
    main.__file__ = path
    main.__cached__ = None
    main.__annotations__ = {}
    main.__builtins__ = sys.modules["builtins"]
    main.__loader__ = type(json.__loader__)("__main__", path)
    sys.modules["__main__"] = main
    sys.argv = [path]
    sys.orig_argv = [sys.orig_argv[0], path]
    sys.path.insert(0, os.path.dirname(path))
    try:
        with open(path, "rb") as f:
            source = f.read()
        exec(compile(source, path, "exec", dont_inherit=True), main.__dict__)
    except SystemExit as e:
        if e.code is None:
            return 0
        if isinstance(e.code, int):
            return e.code & 0xFF
        print(e.code, file=sys.stderr)
        return 1
    except BaseException as e:
        # Skip this function's own frame so tracebacks look like the user's.
        tb = e.__traceback__.tb_next
        sys.excepthook(type(e), e.with_traceback(tb), tb)
        if isinstance(e, KeyboardInterrupt):
            flush_std()
            signal.signal(signal.SIGINT, signal.SIG_DFL)
            os.kill(os.getpid(), signal.SIGINT)
        return 1
    return 0


def needs_full_exit(preloaded):
    """Report whether skipping interpreter teardown could lose something.

    Live daemon threads may hold file locks, and native code outside the
    standard library may have output sitting in C stdio buffers.
    """
    if _thread._count():
        return True
    for name in set(sys.modules) - preloaded:
        if name == "_ctypes":
            return True
        origin = getattr(getattr(sys.modules[name], "__spec__", None), "origin", None)
        if isinstance(origin, str) and origin.endswith(".so") and "/lib-dynload/" not in origin:
            return True
    return False


def flush_files():
    """Flush every file the run still has open."""
    # The server's own objects are frozen, so this sees only the run's. Text
    # layers go first because they flush into the binary ones.
    files = [o for o in gc.get_objects() if isinstance(o, io.IOBase)]
    for kind in (io.TextIOWrapper, (io.BufferedWriter, io.BufferedRandom)):
        for f in files:
            if isinstance(f, kind):
                try:
                    f.flush()
                except Exception:
                    pass


def flush_std():
    """Flush the standard streams; report whether stdout made it out."""
    ok = True
    for stream in (sys.stdout, sys.__stdout__, sys.stderr, sys.__stderr__):
        try:
            if stream is not None and not stream.closed:
                stream.flush()
        except Exception:
            ok = ok and stream not in (sys.stdout, sys.__stdout__)
    return ok


def finish(code, preloaded):
    """Exit with code, doing the parts of interpreter shutdown that matter.

    Full teardown costs more than the fork did, so it is skipped when that is
    safe: join threads, run atexit hooks, drop __main__ so its objects are
    finalized, and flush any file the run left open.
    """
    threading._shutdown()
    atexit._run_exitfuncs()
    if needs_full_exit(preloaded):
        sys.exit(code)
    # Flush before collecting: the collector may close a file's inner buffer
    # before its text layer has flushed into it. Flush again after, because
    # finalizers can write too.
    flush_files()
    sys.modules.pop("__main__", None)
    gc.collect()
    flush_files()
    if not flush_std() and code == 0:
        code = 120  # what python3 reports when it cannot flush stdout
    os._exit(code)


# The first compile() in a process builds the AST types, which takes about a
# millisecond. Do it here so children do not each repeat it.
compile("pass", "<warm>", "exec")

preloaded = set(sys.modules)
gc.collect()
gc.freeze()  # keep the collector from dirtying pages shared with children
finish(run_code(serve()), preloaded)

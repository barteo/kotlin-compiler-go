"""Times compiles on kc -serve, as the Gradle init script runs them: one
server per kc binary, compiling the same arguments again and again.

    python3 bench/serve.py [-n ROUNDS] [--keep | --delete] [--profile DIR] [--out DIR] \
        [label=]KC[,arg...]... -- kc arguments...

Each KC is a kc binary, optionally labeled (base=/tmp/kc-old), and
optionally followed by arguments of its own, separated by commas
(new=/tmp/kc-new,-sync-output). In each round every binary compiles
once, in turn, on its own server, so drift in the machine's speed
affects them alike. The first two rounds are left out. Before each
compile the output directory is deleted, as
tools/gradle/use-kc.init.gradle.kts deleted it before kc had
-sync-output, unless --keep or the binary's arguments have -sync-output.
--delete deletes it before every compile, and times the deletion with
the compile, as Gradle does when it reruns a task (--rerun-tasks). In a
binary's arguments, {out} is its output directory, so that
new=/tmp/kc-new,-shadow-dir,{out}.shadow keeps a shadow directory next
to it.

The kc arguments must not have -d: each binary writes to OUT/<label>
(--out, default $TMPDIR/kc-serve-out). Put OUT on a tmpfs, such as
/dev/shm, to leave out the file system.

It prints, for each binary, the median, minimum and maximum wall time of
a compile, the server's CPU time per compile and its peak resident set
size (Linux), and whether its last output is byte for byte the first
binary's.

--profile DIR writes a CPU profile of each timed compile to DIR and then
prints where the time went, with bench/kcprofile.py.
"""
import argparse
import hashlib
import json
import os
import shutil
import statistics
import subprocess
import sys
import tempfile
import time

p = argparse.ArgumentParser(usage=__doc__)
p.add_argument('-n', type=int, default=20, help='rounds, of which the first 2 are left out')
p.add_argument('--keep', action='store_true', help="don't delete the output directory before each compile")
p.add_argument('--delete', action='store_true', help='delete the output directory before every compile, and time the deletion')
p.add_argument('--profile', help='directory for a CPU profile of each timed compile')
p.add_argument('--out', default=os.path.join(tempfile.gettempdir(), 'kc-serve-out'))
p.add_argument('kc', nargs='+')
argv = sys.argv[1:]
if '--' not in argv:
    p.error('no kc arguments: put them after --')
i = argv.index('--')
opts, kc_args = p.parse_args(argv[:i]), argv[i + 1:]
if opts.n < 3:
    p.error('-n must be 3 or more: the first 2 are left out')
if '-d' in kc_args:
    p.error('the kc arguments must not have -d: each binary writes to --out/<label>')

clk = os.sysconf('SC_CLK_TCK') if hasattr(os, 'sysconf') else 100


def cpu(pid):
    """The process's user and system CPU time in seconds, or None."""
    try:
        with open(f'/proc/{pid}/stat') as f:
            fields = f.read().rsplit(')', 1)[1].split()
        return (int(fields[11]) + int(fields[12])) / clk
    except OSError:
        return None


def peak_rss(pid):
    """The process's peak resident set size in MB, or None."""
    try:
        with open(f'/proc/{pid}/status') as f:
            for line in f:
                if line.startswith('VmHWM:'):
                    return int(line.split()[1]) / 1024
    except OSError:
        return None


def digest(d):
    """A hash of the files under d, their paths and bytes."""
    h = hashlib.sha256()
    for root, dirs, files in os.walk(d):
        dirs.sort()
        for name in sorted(files):
            path = os.path.join(root, name)
            h.update(os.path.relpath(path, d).encode() + b'\0')
            with open(path, 'rb') as f:
                h.update(f.read())
    return h.hexdigest()


class Server:
    def __init__(self, label, binary, extra):
        self.out = os.path.join(opts.out, label)
        self.label, self.binary = label, binary
        self.extra = [a.replace('{out}', self.out) for a in extra]
        self.keep = not opts.delete and (opts.keep or '-sync-output' in extra)
        self.proc = subprocess.Popen([binary, '-serve'], stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
        self.walls, self.cpus, self.profiles = [], [], []

    def compile(self, rnd):
        start = time.perf_counter()
        if not self.keep:
            shutil.rmtree(self.out, ignore_errors=True)
        if not opts.delete:
            start = time.perf_counter()
        args = ['-d', self.out, *self.extra]
        timed = rnd >= 2
        if opts.profile and timed:
            prof = os.path.join(opts.profile, f'{self.label}-{rnd}.pb.gz')
            self.profiles.append(prof)
            args += ['-cpuprofile', prof]
        c = cpu(self.proc.pid)
        self.proc.stdin.write(json.dumps(args + kc_args) + '\n')
        self.proc.stdin.flush()
        line = self.proc.stdout.readline()
        wall = time.perf_counter() - start
        if not line:
            sys.exit(f'serve.py: {self.label}: the server exited')
        answer = json.loads(line)
        if answer['code'] != 0:
            sys.exit(f'serve.py: {self.label}: the compile failed\n{answer["out"][-3000:]}')
        if timed:
            self.walls.append(wall * 1000)
            c2 = cpu(self.proc.pid)
            if c is not None and c2 is not None:
                self.cpus.append((c2 - c) * 1000)

    def close(self):
        self.rss = peak_rss(self.proc.pid)
        self.proc.stdin.close()
        self.proc.wait()


servers = []
for spec in opts.kc:
    label, _, rest = spec.rpartition('=')
    binary, *extra = rest.split(',')
    label = label or os.path.basename(binary) or binary
    if any(s.label == label for s in servers):
        p.error(f'two binaries labeled {label}: label them, label=path')
    servers.append(Server(label, binary, extra))
if opts.profile:
    os.makedirs(opts.profile, exist_ok=True)
for rnd in range(opts.n):
    for s in servers:
        s.compile(rnd)
for s in servers:
    s.close()

first = digest(servers[0].out)
print(f'{opts.n - 2} compiles each, after 2 left out; output in {opts.out}\n')
print('| Binary | Output directory | Median | Min | Max | CPU per compile | Server peak RSS | Output |')
print('|:---|:---|---:|---:|---:|---:|---:|:---|')
for s in servers:
    cpu_ms = f'{statistics.median(s.cpus):,.0f} ms' if s.cpus else '?'
    rss = f'{s.rss:,.0f} MB' if s.rss else '?'
    same = 'reference' if s is servers[0] else ('same' if digest(s.out) == first else 'DIFFERENT')
    out = 'kept' if s.keep else 'deleted first, timed' if opts.delete else 'deleted first'
    print(f'| {s.label} | {out} | {statistics.median(s.walls):,.0f} ms | {min(s.walls):,.0f} ms | {max(s.walls):,.0f} ms '
          f'| {cpu_ms} | {rss} | {same} |')
if opts.profile:
    here = os.path.dirname(os.path.abspath(__file__))
    for s in servers:
        print(f'\n## {s.label}\n', flush=True)
        subprocess.run([sys.executable, os.path.join(here, 'kcprofile.py'), s.binary, *s.profiles], check=True)

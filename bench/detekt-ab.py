"""Times builds of detekt on kc against each other, round robin, and checks
that they find the same.

    python3 bench/detekt-ab.py save NAME
    python3 bench/detekt-ab.py run OUT RUNS NAME[:JAVA_OPTS]... -- DETEKT_ARGS...

"save" copies what jvm/detekt/build.sh last built (detekt.jar, the fork's
run.sh and class path, and this checkout's kc-aa.jar and libkc.so) to
$KC_AB/NAME (default /tmp/kc-ab/NAME), so that a later build of another
commit can be timed against it. KC_DETEKT_OUT names another build than
jvm/detekt/build, and DETEKT_SRC the fork's clone it was built from.

"run" runs each saved build NAME on DETEKT_ARGS (detekt-cli's, as for the
fork's kc/run.sh: -i ... --analysis-mode full --all-rules -cp ...
--jdk-home ..., with compiler options such as -opt-in last), once to write
its class-data sharing archive and then RUNS times, the builds in turn.
JAVA_OPTS after a colon go to that run's JVM (KC_JAVA_OPTS), so that one
build can be timed with and without an option, as base and base:-Dx=y.
It prints, for each, the median, minimum and maximum wall time, the median
CPU time, the median peak resident set (the JVM's, which includes the Go
runtime's heap) and whether every run's findings, as file, line, column
and rule, are the first build's first run's. Logs and reports go to OUT.
"""
import os
import resource
import shutil
import statistics
import subprocess
import sys
import time
import xml.etree.ElementTree as ET

root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
saved = os.environ.get('KC_AB', '/tmp/kc-ab')


def save(name):
    build = os.environ.get('KC_DETEKT_OUT', os.path.join(root, 'jvm/detekt/build'))
    src = os.environ.get('DETEKT_SRC', os.path.join(build, 'detekt'))
    dst = os.path.join(saved, name)
    shutil.rmtree(dst, ignore_errors=True)
    os.makedirs(os.path.join(dst, 'kc'))
    cp = open(os.path.join(build, 'classpath.txt')).read().strip().split(':')
    out = []
    for p in cp:
        b = os.path.basename(p)
        if b in ('detekt.jar', 'kc-aa.jar'):
            shutil.copy(p, os.path.join(dst, b))
            if b == 'kc-aa.jar':
                lib = os.path.join(os.path.dirname(p), 'libkc.so')
                shutil.copy(lib, os.path.join(dst, 'libkc.so'))
            p = os.path.join(dst, b)
        out.append(p)
    open(os.path.join(dst, 'classpath.txt'), 'w').write(':'.join(out) + '\n')
    shutil.copy(os.path.join(src, 'kc/run.sh'), os.path.join(dst, 'kc/run.sh'))
    print(dst)


def findings(path):
    found = set()
    for f in ET.parse(path).getroot().iter('file'):
        for e in f.iter('error'):
            found.add((f.get('name'), e.get('line'), e.get('column'), e.get('source')))
    return found


def run(out, runs, variants, args):
    os.makedirs(out, exist_ok=True)

    def one(v, i):
        name, _, opts = v.partition(':')
        log = os.path.join(out, f'{v.replace(":", "_").replace(" ", "_")}.{i}')
        d = os.path.join(saved, name)
        env = dict(os.environ, KC_DETEKT_OUT=d, KC_JAVA_OPTS=opts)
        before = resource.getrusage(resource.RUSAGE_CHILDREN)
        start = time.monotonic()
        with open(log + '.out', 'w') as o, open(log + '.err', 'w') as e:
            p = subprocess.Popen([os.path.join(d, 'kc/run.sh'), *args, '-r', f'checkstyle:{log}.xml'], stdout=o, stderr=e, env=env)
            _, _, ru = os.wait4(p.pid, 0)
        wall = time.monotonic() - start
        return wall, ru.ru_utime + ru.ru_stime, ru.ru_maxrss / 1024, log + '.xml'

    for v in variants:
        one(v, 'warm')
    res = {v: [] for v in variants}
    for i in range(1, runs + 1):
        for v in variants:
            res[v].append(one(v, i))
    ref = None
    for v in variants:
        rs = res[v]
        walls = sorted(r[0] for r in rs)
        fs = [findings(r[3]) for r in rs]
        ref = ref if ref is not None else fs[0]
        same = all(f == ref for f in fs)
        print(f'{v:24s} wall {statistics.median(walls):5.2f} s (min {walls[0]:.2f}, max {walls[-1]:.2f})'
              f'  cpu {statistics.median(r[1] for r in rs):5.1f} s  peak RSS {statistics.median(r[2] for r in rs):5.0f} MB'
              f'  findings {len(fs[0])}, same: {"yes" if same else "NO"}')


if len(sys.argv) >= 3 and sys.argv[1] == 'save':
    save(sys.argv[2])
elif len(sys.argv) >= 5 and sys.argv[1] == 'run' and '--' in sys.argv:
    k = sys.argv.index('--')
    run(sys.argv[2], int(sys.argv[3]), sys.argv[4:k], sys.argv[k + 1:])
else:
    sys.exit(__doc__)

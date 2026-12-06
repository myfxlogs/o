#!/usr/bin/env python3
# pipewatch_step_test.py —— O-70200 验证车间步进盲根修桩测：
#   systemd-run --user transient unit 起假 check_all（fd/1=journal
#   socket 非文件，── 步骤头走 stderr→journal）→pipewatch scan 实证
#   unit 名解析+cgroup 叶件；verify_raw 走 journalctl 径断言 hdrs
#   非空+curstep 正确；文件径优先级阴性对照在案。
# skip=systemd-run --user 不可达（rc0——环境缺席非败）。
import os, sys, time, glob, shutil, signal, subprocess, importlib.util

PW = os.path.join(os.path.dirname(os.path.abspath(__file__)), 'pipewatch.py')
UNIT = f'pwstep-{os.getpid()}'
WT = f'/tmp/pwstep{os.getpid()%100000:05d}'
PASS = 0; FAIL = 0
def ok(m):  global PASS; PASS += 1; print(f'  ok   {m}')
def bad(m): global FAIL; FAIL += 1; print(f'  FAIL {m}')

spec = importlib.util.spec_from_file_location('pipewatch', PW)
_pw = importlib.util.module_from_spec(spec)
_argv = sys.argv[:]; sys.argv = ['pipewatch']
sys.dont_write_bytecode = True  # __pycache__ 毒化工作树=脏树拒盖戳同坑防
import contextlib, io
with contextlib.redirect_stdout(io.StringIO()):
    spec.loader.exec_module(_pw)
sys.argv = _argv

# 假验证单元：cwd 含票号形 wt 名，cmdline 含 scripts/check_all.sh，
# 步骤头走 stderr（与真 check_all step() 同径——journal 双流皆收）。
os.makedirs(f'{WT}/scripts', exist_ok=True)
with open(f'{WT}/scripts/check_all.sh', 'w') as f:
    f.write('#!/usr/bin/env bash\n'
            'echo "── fake-alpha-step" >&2\nsleep 1\n'
            'echo "── fake-beta-step" >&2\nsleep 30\n')
os.chmod(f'{WT}/scripts/check_all.sh', 0o755)

def cleanup():
    subprocess.run(['systemctl', '--user', 'stop', UNIT],
                   capture_output=True, timeout=10)
    shutil.rmtree(WT, ignore_errors=True)
    shutil.rmtree(os.path.join(os.path.dirname(PW), '__pycache__'),
                  ignore_errors=True)
try:
    probe = subprocess.run(['systemd-run', '--user', '--unit=' + UNIT,
                            '--collect', '--property=WorkingDirectory=' + WT,
                            'bash', 'scripts/check_all.sh'],
                           capture_output=True, text=True, timeout=15)
    if probe.returncode != 0:
        print('  SKIP systemd-run --user 不可达——桩测跳过')
        sys.exit(0)

    wtname = os.path.basename(WT)
    d = None
    deadline = time.time() + 25
    while time.time() < deadline:
        try:
            w = _pw.scan()
            if wtname in w['verify']:
                d = w['verify'][wtname]
                break
        except Exception:
            pass
        time.sleep(0.5)
    if d is None:
        bad('scan 未收假验证单元')
    else:
        # 取证断言：fd/1 非文件（socket/pipe）+unit 名已解析
        if not d['log'].startswith('/'):
            ok(f"fd/1 非文件径在案（{d['log'][:24]}…——socket 形实证）")
        else:
            bad(f"fd/1 意外落文件 {d['log']}——桩失真")
        if d.get('unit', '').endswith('.service'):
            ok(f"cgroup 叶件→unit 解析（{d['unit']}）")
        else:
            bad(f"unit 未解析（{d.get('unit')!r}）")

        # journalctl 径：hdrs 非空+curstep 正确（轮询等 journal 落账）
        raw = ''; hdrs = []
        deadline = time.time() + 25
        while time.time() < deadline:
            try:
                raw = _pw.verify_raw(d)
                hdrs = [l for l in raw.splitlines() if l.startswith('── ')]
            except Exception:
                hdrs = []
            if len(hdrs) >= 2:
                break
            time.sleep(0.7)
        if len(hdrs) >= 2:
            ok(f"journal 径 hdrs 非空（{len(hdrs)} 条——{hdrs[0][:30]} / {hdrs[-1][:30]}）")
            cur = hdrs[-1][3:].split('——')[0][:26]
            if 'fake-beta-step' in cur:
                ok(f"curstep 正确（{cur}）")
            else:
                bad(f"curstep 漂移（{cur!r}）")
        else:
            bad(f"journal 径 hdrs 空/不足（{len(hdrs)}）——步进仍盲")

    # 对照组：文件径优先级不破（log=真文件→走文件不读 journal）
    lf = f'{WT}/fake.log'
    with open(lf, 'w') as f:
        f.write('── file-step-one\nnoise\n')
    fr = _pw.verify_raw({'log': lf, 'pid': '1', 'unit': ''})
    if 'file-step-one' in fr:
        ok('文件径优先级对照（真文件 log→文件径）')
    else:
        bad('文件径对照失效')

    # 空集对照：无文件无 unit→空串不炸
    er = _pw.verify_raw({'log': 'socket:[1]', 'pid': '1', 'unit': ''})
    if er == '':
        ok('无源对照（socket+无unit→空串不炸）')
    else:
        bad(f'无源对照异常（{er[:40]!r}）')
finally:
    cleanup()

print(f'── pipewatch_step_test: PASS={PASS} FAIL={FAIL}')
sys.exit(1 if FAIL else 0)

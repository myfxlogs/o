#!/usr/bin/env python3
# pipewatch_landpipe_test.py —— O-100016⑤ 链条在动面桩测：
#   ①scan_landpipe：result件 verdict在=终态/无verdict=在飞+末步行解析；
#   ②scan_digest：systemctl/journalctl 桩面→在飞/闲/下拍/末动票；
#   ③render：digest拍行+落地在飞行+疑似断链行上屏断言，w缺键不炸
#   （lifecycle_test 同配方——w 手构不走 scan）。
import os, sys, time, tempfile, importlib.util, contextlib, io

PW = os.path.join(os.path.dirname(os.path.abspath(__file__)), 'pipewatch.py')
PASS = 0; FAIL = 0
def ok(m):  global PASS; PASS += 1; print(f'  ok   {m}')
def bad(m): global FAIL; FAIL += 1; print(f'  FAIL {m}')

spec = importlib.util.spec_from_file_location('pipewatch', PW)
_pw = importlib.util.module_from_spec(spec)
_argv = sys.argv[:]; sys.argv = ['pipewatch']
sys.dont_write_bytecode = True
with contextlib.redirect_stdout(io.StringIO()):
    spec.loader.exec_module(_pw)
sys.argv = _argv

_tmp = tempfile.mkdtemp()
_pw.LANDPIPE_RESULT_GLOB = os.path.join(_tmp, 'landpipe-*.result')
_pw.STATUS = os.path.join(_tmp, 'status.txt')
_pw.psql = lambda sql: ''

NOW = time.time()
def mkresult(tk, body, age=60):
    p = os.path.join(_tmp, f'landpipe-{tk}.result')
    open(p, 'w').write(body)
    os.utime(p, (NOW - age, NOW - age))
    return p

# ── 案① scan_landpipe 解析 ──
mkresult('O-11111',
    '2026-12-11T10:00:00+08:00 step=bind state=ok detail=\n'
    '2026-12-11T10:05:00+08:00 step=verify state=ok detail=stamp=x\n'
    'verdict=landed sha=abc merge=abc deploy=ok ts=2026-12-11T10:20:00+08:00\n')
mkresult('O-22222',
    '2026-12-11T11:00:00+08:00 step=sync state=ok detail=M=x\n'
    '2026-12-11T11:10:00+08:00 step=verify state=ok detail=stamp=y\n', age=300)
mkresult('O-33333',
    '2026-12-10T01:00:00+08:00 step=push state=ok detail=\n', age=40000)  # >6h无verdict=疑似断链
mkresult('O-44444',
    '2026-12-11T09:00:00+08:00 step=sync state=fail detail=x\n'
    'verdict=failed step=sync ts=2026-12-11T09:01:00+08:00\n', age=7200)
lp = _pw.scan_landpipe()
if lp.get('O-11111', {}).get('verdict', '').startswith('verdict=landed'):
    ok('verdict=landed 判终态')
else: bad(f'landed 判误: {lp.get("O-11111")}')
v = lp.get('O-22222', {})
if not v.get('verdict') and 'step=verify' in v.get('last', '') and v.get('ts') == '2026-12-11T11:10:00':
    ok('无verdict=在飞+末步=verify+ts取末行')
else: bad(f'在飞解析误: {v}')
if not lp.get('O-33333', {}).get('verdict') and lp['O-33333']['age'] >= 21600:
    ok('超6h无verdict=stale候选')
else: bad('stale 判误')

# ── 案② scan_digest 桩面 ──
_real_sh = _pw.sh
def fake_sh(cmd):
    if 'NextElapseUSecRealtime' in cmd: return 'Fri 2026-12-11 11:30:00 CST\n'
    if 'o-landpipe-digest.service' in cmd and 'ActiveState' in cmd:
        return ('ActiveState=activating\nSubState=start\nResult=success\n'
                'ExecMainStartTimestamp=Fri 2026-12-11 11:19:09 CST\n')
    if 'journalctl' in cmd and 'o-landpipe-digest' in cmd:
        return '[landpipe] 跳 O-100017——票态=deployed 非待消化（负闸）\n[landpipe] ▶ 消化 O-100020 br=x 尖=y\n'
    return ''
_pw.sh = fake_sh
dg = _pw.scan_digest()
_pw.sh = _real_sh
if dg.get('active') == 'activating' and dg.get('since') == '11:19:09' and dg.get('next'):
    ok('digest在飞面:active+since+next')
else: bad(f'digest在飞解析误: {dg}')
if dg.get('last') == 'O-100020消化':
    ok('digest末动票=消化目标')
else: bad(f'末动票误: {dg.get("last")}')

# 闲态桩面
def fake_sh_idle(cmd):
    if 'NextElapseUSecRealtime' in cmd: return 'Fri 2026-12-11 11:35:00 CST\n'
    if 'ActiveState' in cmd: return 'ActiveState=inactive\nSubState=dead\nResult=success\nExecMainStartTimestamp=\n'
    if 'journalctl' in cmd: return ''
    return ''
_pw.sh = fake_sh_idle
dg2 = _pw.scan_digest()
_pw.sh = _real_sh
if dg2.get('active') == 'inactive' and dg2.get('result') == 'success':
    ok('digest闲态面:inactive+rc')
else: bad(f'digest闲态误: {dg2}')

# ── 案③ render 上屏（sh 全桩——organblock/git 面不炸不慢） ──
_pw.sh = lambda c: ''
def render_once(w_extra):
    st = {'firsts': {}}
    w = {'verify': {}, 'worktrees': {}, 'branches': {},
         'master': 'a'*40, 'local': 'a'*40, 'stamps': set()}
    w.update(w_extra)
    _pw.render(st, w)
    return open(_pw.STATUS).read()

body = render_once({
    'digest': {'active': 'activating', 'since': '11:19:09', 'result': 'success',
               'next': 'Fri 2026-12-11 11:30:00 CST', 'last': 'O-100020消化'},
    'landpipe': lp})
if '落地digest拍' in body and '在飞' in body and 'O-100020消化' in body:
    ok('digest拍行在飞上屏(末动票可见)')
else: bad('digest拍行缺')
if '落地在飞' in body and 'O-22222' in body and 'step=verify' in body:
    ok('landpipe在飞步进上屏')
else: bad('landpipe在飞行缺')
if 'O-33333' in body and '疑似断链' in body:
    ok('超6h无verdict=断链警示上屏')
else: bad('断链警示缺')
if 'O-44444' in body and '败@sync' in body:
    ok('24h内败件上屏')
else: bad('败件行缺')
if 'O-11111 — ' in body:
    bad('landed终态误入在飞面')
else:
    ok('landed终态不占在飞面')

# w 缺键不炸（旧调用方/测试兼容）
body2 = render_once({})
if '落地digest拍' not in body2 and '落地在飞' not in body2:
    ok('w缺键零渲染不炸')
else: bad('缺键仍渲染')

print(f'PASS={PASS} FAIL={FAIL}')
sys.exit(1 if FAIL else 0)

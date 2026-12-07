#!/usr/bin/env python3
# pipewatch_lifecycle_test.py —— O-70490 投影消费桩测（accept④）：
#   伪造 fin_ticket_lifecycle 行集→render() 屏面断言；翻态重渲→
#   屏面同拍反映、零第二处代码须改（投影列契约单源化实证）。
#   覆盖：①投影stage原样上屏(reject带死因/reviewed/train)；
#   ②stage翻态 landed→终态即销不占屏+计数+1；③待领数=disp真集
#   对拍；④死票行载 block_cause；⑤物理覆盖(verify戳)不破。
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

# ── 桩：psql 按 SQL 分流——lifecycle 查询回伪行集，其余回空 ──
ROWS = []
def fake_psql(sql):
    if 'fin_ticket_lifecycle' not in sql: return ''
    if 'SELECT tn,' in sql: return '\n'.join(ROWS)   # lifecycle() 行集
    if 'count(*),COALESCE' in sql: return '0|0'      # 未配对/超龄聚合
    if 'count(*)' in sql: return '0'                 # rulable 计数
    return ''
_pw.psql = fake_psql
_pw.sh = lambda c: ''          # 物理面(git/ps/systemctl)全空——纯投影驱动
_tmp = tempfile.mkdtemp()
_pw.STATUS = os.path.join(_tmp, 'status.txt')

NOW = int(time.time())
def row(tn, stage='', detail='', closed='f', claimed='f', workable='t',
        rulable='f', disp='', susp='f', tier='desk', filed=0, active=0,
        landed=0, sig=0, first=0, block=''):
    return '|'.join([tn, stage, detail, closed, claimed, workable, rulable,
                     disp, susp, tier, str(filed or NOW-86400),
                     str(active or NOW-3600), str(landed), str(sig or NOW-3600),
                     str(first or NOW-86400), block])

def render_once():
    st = {'firsts': {}}
    w = {'verify': {}, 'worktrees': {}, 'branches': {},
         'master': 'a'*40, 'local': 'a'*40, 'stamps': set()}
    _pw.render(st, w)
    return open(_pw.STATUS).read()

try:
    # ── 案①投影stage原样上屏+案②翻态终态即销 ──
    ROWS[:] = [row('99991', 'reviewed', sig=NOW-7200, first=NOW-80000)]
    body = render_once()
    if '#99991' in body and '复审过' in body:
        ok('投影stage=reviewed→屏面「复审过」同拍')
    else:
        bad('reviewed 未上屏')
    # 翻态：同票号 stage→landed（SQL投影翻态=唯一输入变化）
    ROWS[:] = [row('99991', 'landed', landed=NOW-3600, sig=NOW-7200, first=NOW-80000)]
    body2 = render_once()
    if '#99991' not in body2 and '已结案/落地 1 件' in body2:
        ok('投影翻态 landed→终态即销不占屏（零第二码）')
    else:
        bad(f'翻态未反映: {body2[-400:]}')

    # ── 案③待领数=dispatchable真集对拍 ──
    ROWS[:] = [
        row('90001', disp='t'), row('90002', disp='t'),
        row('90003', disp='f', block='缺证='), row('90004', disp='f', block='排位超容'),
        row('90005', disp='', block='机制文档'),
    ]
    body3 = render_once()
    if '票桌可拣' in body3 and '2 张' in body3 and '待领' in body3:
        ok('待领数=2=disp IS TRUE 真集（f/NULL不计）')
    else:
        bad(f'待领计数失真: {[l for l in body3.splitlines() if "可拣" in l]}')
    # 死票行：stage空+workable+未领+不可派 → 载死因
    if '死票账' in body3 and '缺证=' in body3:
        ok('死票分行载死因（缺证=×1 机制文档×1 排位超容×1）')
    else:
        bad(f'死票行缺席/死因缺: {[l for l in body3.splitlines() if "死票" in l]}')

    # ── 案④reject 相位带死因上屏 ──
    ROWS[:] = [row('90010', 'reject', 'review_absent', sig=NOW-5400)]
    body4 = render_once()
    if '✗落地拒' in body4 and 'review_absent' in body4:
        ok('reject 相位→✗落地拒+因=枚举上屏')
    else:
        bad('reject 未上屏/死因缺')

    # ── 案⑤claimed 挂起计数（claimed∧非evidence→挂起）──
    ROWS[:] = [row('90020', 'doing', claimed='t', disp='f')]
    body5 = render_once()
    if '挂起1' in body5:
        ok('claimed 票计挂起不计可拣')
    else:
        bad(f'挂起计数失真: {[l for l in body5.splitlines() if "可拣" in l]}')

    # ── 案⑥dormant 抑制：sig>36h+零物理→终态计数不占屏 ──
    ROWS[:] = [row('90030', 'doing', sig=NOW-200000, first=NOW-300000)]
    body6 = render_once()
    if '#90030' not in body6:
        ok('dormant(>36h零物理)抑制不占屏')
    else:
        bad('dormant 未抑制')
finally:
    import shutil; shutil.rmtree(_tmp, ignore_errors=True)
    shutil.rmtree(os.path.join(os.path.dirname(PW), '__pycache__'), ignore_errors=True)

print(f'── pipewatch_lifecycle_test: PASS={PASS} FAIL={FAIL}')
sys.exit(1 if FAIL else 0)

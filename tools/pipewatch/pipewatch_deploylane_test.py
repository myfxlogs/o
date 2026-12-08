#!/usr/bin/env python3
# pipewatch_deploylane_test.py —— O-70770 部署泳道桩测：
#   解析面纯函数钉形(inspect tag/StartedAt、git 票提取 FIFO 去重、
#   pgrep 两形 landpipe/deploy_at_sha);deployblock() 活环境冒烟
#   (ssh sg/git/pgrep 真实读面——断言行数与三段头在场,读败=?合法)。
import os, sys, importlib.util

PW = os.path.join(os.path.dirname(os.path.abspath(__file__)), 'pipewatch.py')
PASS = 0; FAIL = 0
def ok(m):  global PASS; PASS += 1; print(f'  ok   {m}')
def bad(m): global FAIL; FAIL += 1; print(f'  FAIL {m}')

spec = importlib.util.spec_from_file_location('pipewatch', PW)
pw = importlib.util.module_from_spec(spec)
sys.dont_write_bytecode = True
_argv = sys.argv[:]; sys.argv = ['pipewatch']
spec.loader.exec_module(pw)
sys.argv = _argv

# ── ① inspect 输出解析 ──
tag, started = pw.deploy_img_tag('o-core:44d21c98516a|2026-12-08T13:39:14.614425835Z')
if tag == '44d21c98516a' and started.startswith('2026-12-08'):
    ok('inspect→(tag,StartedAt)')
else: bad(f'inspect 解析败 {tag}|{started}')
if pw.deploy_img_tag('') == ('', '') and pw.deploy_img_tag('garbage') == ('', ''):
    ok('inspect 空/坏形不炸')
else: bad('inspect 边界形败')

# ── ② 在途票提取——真 git 对拍(产镜像=44d21c98516a 实跑验证) ──
full = pw.sh("git -C /opt/o rev-parse 44d21c98516a 2>/dev/null").strip()
if len(full) == 40:
    tr = pw.deploy_tickets_in_transit(full)
    if isinstance(tr, list) and all(t.startswith('O-') for t in tr):
        ok(f'在途票提取形合法 n={len(tr)} 首={tr[:3]}')
    else: bad(f'在途票提取形败 {tr}')
    # 非祖先基准=空不炸
    if pw.deploy_tickets_in_transit('deadbeefdeadbeefdeadbeefdeadbeefdeadbeef') == []:
        ok('非祖先/不存在 sha→空集不炸')
    else: bad('不存在 sha 未返空')
else:
    bad(f'git rev-parse 44d21c98516a 败 {full!r}——对拍基准缺')

# ── ③ 进程解析两形 ──
ps_out = """3753499 bash scripts/landpipe.sh O-81783 0bb0c200dd76fe1ab1660441954d8832156d3b14
111 deploy_at_sha.sh 44d21c98516a439954b6191183eec9cad1fa4a60
222 /usr/bin/python3 /opt/o/tools/pipewatch/pipewatch.py gen"""
procs = pw.deploy_parse_procs(ps_out)
kinds = [(k, t, s) for k, t, s, _ in procs]
if ('landpipe', 'O-81783', '0bb0c200') in kinds and ('deploy', '', '44d21c98') in kinds and len(procs) == 2:
    ok('pgrep 两形解析(landpipe票+sha/deploy sha)')
else: bad(f'pgrep 解析败 {procs}')
if pw.deploy_parse_procs('') == [] and pw.deploy_parse_procs('999 cat /etc/passwd') == []:
    ok('pgrep 空/无关键字行→空集')
else: bad('pgrep 边界形败')

# ── ④ deployblock 活环境冒烟——三段头在场+行数≤4(头+三行) ──
lines = pw.deployblock()
hdr = [l for l in lines if '钱在哪一步' in l]
if hdr and len(lines) <= 5:
    ok(f'deployblock 冒烟: {len(lines)}行 头在场')
    for l in lines: print('      ' + l)
else: bad(f'deployblock 形败 lines={lines}')

print(f'\nPASS={PASS} FAIL={FAIL}')
sys.exit(1 if FAIL else 0)

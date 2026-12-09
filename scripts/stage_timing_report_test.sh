#!/usr/bin/env bash
# stage_timing_report_test.sh —— O-71070 计时账桩测：
# ①stage_timing.sh 库 begin/mark/end→JSONL 行形/字段/dur 序锚；
# ②stage_timing_report.py P50/P90 聚合数值锚（线性插值钉死——
#   1000..10000ms 十样本 p50=5500ms→5.5s p90=9100ms→9.1s）；
# ③--ticket/--pipe/--since-hours 过滤面+缺账件/坏行容错；
# ④游离 mark/end（未 begin）不落账——双桶防污染锚。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
T=$(mktemp -d /tmp/stg-test-XXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

# ── ① 库自测：JSONL 行形+字段+段时序 ──────────────────────────
export O_STAGE_TIMING_LOG="$T/stage.jsonl"
. "$HERE/stage_timing.sh"
stg_mark orphan ok "未begin游离mark"   # ④锚：应静默不落
stg_end orphan_end "游离end"            # ④锚：应静默不落
stg_begin landpipe O-99999 deadbeef
stg_mark bind ok "br=feat/x lane=direct"
stg_mark verify fail "check_all 红"
stg_end fail "step=verify check_all 红"
N=$(wc -l < "$T/stage.jsonl" | tr -d ' ')
[ "$N" = "4" ] && ok "库落行数=4（_begin+2mark+_run；游离2行拒落）" || bad "库落行数=$N 应=4"
python3 - "$T/stage.jsonl" <<'PY' && ok "JSONL 全行可解析+字段齐" || bad "JSONL 行形/字段坏"
import json,sys
rows=[json.loads(l) for l in open(sys.argv[1]) if l.strip()]
assert len(rows)==4, rows
assert [r["stage"] for r in rows]==["_begin","bind","verify","_run"], rows
assert all(r["pipe"]=="landpipe" and r["ticket"]=="O-99999" for r in rows)
assert rows[2]["state"]=="fail" and rows[3]["state"]=="fail"
assert all(isinstance(r["dur_ms"],int) and r["dur_ms"]>=0 for r in rows[1:])
assert rows[3]["dur_ms"]>=rows[1]["dur_ms"]+rows[2]["dur_ms"], "段时和应≤全程"
PY

# ── ② report 聚合数值锚 ──────────────────────────────────────
FX="$T/fix.jsonl"
python3 - "$FX" <<'PY'
import json,sys
out=open(sys.argv[1],"w")
def w(pipe,ticket,stage,state,dur,detail=""):
    out.write(json.dumps({"ts":"2026-12-09T10:00:00+08:00","pipe":pipe,
        "ticket":ticket,"stage":stage,"state":state,"dur_ms":dur,
        "detail":detail})+"\n")
for i in range(1,11): w("ptest","O-1","alpha","ok",i*1000)   # 1000..10000 →p50 5.5s p90 9.1s
for i in range(1,4):  w("ptest","O-1","beta","ok",i*60000)    # 60000..180000 →p90 2.8m
w("ptest","O-1","gamma","fail",500)                          # fail 计数锚（独立段不污 alpha 分位）
w("ptest","O-1","_run","ok",999999)
w("ptest","O-2","alpha","ok",777)                            # 他票——过滤锚
w("other","O-1","alpha","ok",888)                            # 他pipe——过滤锚
out.write("{bad json\n")                                      # 坏行容错锚
out.close()
PY
R="$HERE/stage_timing_report.py"
# 过滤面取锚：--ticket O-1 --pipe ptest → alpha 恰 10 样本
OUT=$(python3 "$R" --file "$FX" --ticket O-1 --pipe ptest 2>&1)
ALPHA=$(echo "$OUT" | grep -E '^ptest +alpha ')
echo "$ALPHA" | grep -qE ' +10 +5\.5s +9\.1s' \
  && ok "alpha n=10 p50=5.5s p90=9.1s（线性插值锚）" \
  || { bad "alpha 分位锚错"; echo "$ALPHA"; }
echo "$OUT" | grep -E '^ptest +gamma ' | grep -qE ' +1$' \
  && ok "gamma fail=1" || bad "gamma fail 计数错"
echo "$OUT" | grep -q "beta" && ok "beta 段在表" || bad "beta 段缺"
# p90 降序：beta(2.8m) 应排 alpha(9.1s) 前
python3 - "$OUT" <<'PY' && ok "段表 p90 降序（beta 先 alpha 后）" || bad "段表排序错"
import sys
lines=[l for l in sys.argv[1].splitlines()
       if l.startswith("ptest") and (" alpha " in l or " beta " in l)]
assert lines and "beta" in lines[0] and "alpha" in lines[1], lines[:3]
PY
# 全账默认面：alpha=10(O-1)+1(O-2)+1(other)=12 样本
echo "$OUT" > "$T/out_filtered.txt"
OUTALL=$(python3 "$R" --file "$FX" 2>/dev/null)
echo "$OUTALL" | grep -E '^ptest +alpha |^other +alpha ' | awk '{s+=$3} END{exit !(s==12)}' \
  && ok "全账 alpha 合计 n=12（跨票跨 pipe 聚合）" || bad "全账聚合 n 错"
# _run 整跑表+逐段流水
OUT2=$(python3 "$R" --file "$FX" --ticket O-1 2>/dev/null)
echo "$OUT2" | grep -q "_run" && ok "整跑表含 _run 行" || bad "整跑表缺 _run"
echo "$OUT2" | grep -q "逐段流水" && ok "单票逐段流水段在" || bad "逐段流水缺"
# ── ③ 过滤面/容错 ──
OUT3=$(python3 "$R" --file "$FX" --ticket O-1 --pipe ptest --since-hours 0.0001 2>/dev/null)
echo "$OUT3" | grep -q "（无段行" && ok "--since-hours 窄窗滤空" || bad "since 过滤失效"
python3 "$R" --file "$T/nonexistent.jsonl" >/dev/null 2>&1
[ $? = 1 ] && ok "缺账件 rc=1" || bad "缺账件未显式红"
echo "$OUT" | grep -q "坏行跳过 1" && ok "坏行计数=1" || bad "坏行跳过计数缺"

echo "── stage_timing_report_test: PASS=$PASS FAIL=$FAILN ──"
[ "$FAILN" = 0 ]

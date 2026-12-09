#!/usr/bin/env python3
# stage_timing_report.py —— O-71070 阶段耗时聚合视图：
# 「慢在哪」一眼答——读 stage_timing.sh 落的 append-only JSONL 账，
# 按 (pipe,stage) 聚合 n/P50/P90/avg/max/fail 率；_run 行另列整跑
# 终态账。百分位=线性插值法（(n-1)*p 取整+邻位插值——numpy 默认同式）。
#
# 用法：
#   stage_timing_report.py                     # 全账聚合（段表+整跑表）
#   stage_timing_report.py --ticket O-71070    # 单票逐段+整跑明细
#   stage_timing_report.py --pipe deploy_image # 单管道段表
#   stage_timing_report.py --since-hours 24    # 只看近 24h
#   stage_timing_report.py --top 15            # 段表行数上限（按 p90 降序）
#
# 账件：${O_STAGE_TIMING_LOG:-/opt/o-research/artifacts/stage_timing.jsonl}
#   每行 {ts,pipe,ticket,stage,state,dur_ms,detail}；stage=_begin/_run
#   为起止锚行（_begin 不入段统计，_run 入整跑表）。坏行跳过计数。
import argparse
import json
import os
import sys
from collections import defaultdict
from datetime import datetime, timezone

DEFAULT_LOG = os.environ.get(
    "O_STAGE_TIMING_LOG",
    "/opt/o-research/artifacts/stage_timing.jsonl")


def pct(vals, p):
    """线性插值百分位：sorted vals, k=(n-1)*p."""
    if not vals:
        return None
    v = sorted(vals)
    n = len(v)
    if n == 1:
        return v[0]
    k = (n - 1) * p
    f = int(k)
    c = min(f + 1, n - 1)
    return v[f] + (v[c] - v[f]) * (k - f)


def fmt_ms(ms):
    if ms is None:
        return "-"
    s = ms / 1000.0
    if s >= 3600:
        return f"{s/3600:.1f}h"
    if s >= 60:
        return f"{s/60:.1f}m"
    if s >= 1:
        return f"{s:.1f}s"
    return f"{s*1000:.0f}ms"


def parse_ts(s):
    try:
        return datetime.fromisoformat(s)
    except Exception:
        return None


def load(path, since_hours=None, ticket=None, pipe=None):
    stages = defaultdict(list)   # (pipe,stage) -> [dur_ms]
    fails = defaultdict(int)     # (pipe,stage) -> fail 行数
    runs = []                    # _run 行 dict
    skipped = 0
    cutoff = None
    if since_hours is not None:
        cutoff = datetime.now(timezone.utc).timestamp() - since_hours * 3600
    if not os.path.exists(path):
        return stages, fails, runs, skipped, f"账件缺席 {path}（无跑次或 O_STAGE_TIMING_LOG 未指）"
    with open(path, "r", encoding="utf-8", errors="replace") as f:
        for ln, raw in enumerate(f, 1):
            raw = raw.strip()
            if not raw:
                continue
            try:
                r = json.loads(raw)
            except Exception:
                skipped += 1
                continue
            st = r.get("stage", "")
            if st in ("_begin", ""):
                continue
            if ticket and r.get("ticket") != ticket:
                continue
            if pipe and r.get("pipe") != pipe:
                continue
            if cutoff is not None:
                t = parse_ts(r.get("ts", ""))
                if t is None or t.timestamp() < cutoff:
                    continue
            if st == "_run":
                runs.append(r)
                continue
            try:
                dur = float(r.get("dur_ms", 0))
            except Exception:
                skipped += 1
                continue
            key = (r.get("pipe", "?"), st)
            stages[key].append(dur)
            if r.get("state") not in (None, "", "ok", "skip"):
                fails[key] += 1
    return stages, fails, runs, skipped, None


def main():
    ap = argparse.ArgumentParser(description="O-71070 阶段耗时 P50/P90 聚合视图")
    ap.add_argument("--file", default=DEFAULT_LOG, help="JSONL 账件径")
    ap.add_argument("--pipe", default=None, help="只看某管道（landpipe/deploy_image/deploy_at_sha）")
    ap.add_argument("--ticket", default=None, help="只看某票（含 digest）")
    ap.add_argument("--since-hours", type=float, default=None, help="只看近 N 小时")
    ap.add_argument("--top", type=int, default=30, help="段表行数上限（p90 降序）")
    args = ap.parse_args()

    stages, fails, runs, skipped, err = load(
        args.file, args.since_hours, args.ticket, args.pipe)
    if err:
        print(f"⚠️ {err}", file=sys.stderr)
        return 1

    # ── 段表：p90 降序（慢段在顶——「慢在哪」直答）────────────────
    rows = []
    for (pipe, stage), durs in stages.items():
        n = len(durs)
        rows.append({
            "pipe": pipe, "stage": stage, "n": n,
            "p50": pct(durs, 0.50), "p90": pct(durs, 0.90),
            "avg": sum(durs) / n, "max": max(durs),
            "fail": fails.get((pipe, stage), 0),
        })
    rows.sort(key=lambda r: (r["p90"] or 0), reverse=True)

    scope = " ".join(x for x in [
        f"pipe={args.pipe}" if args.pipe else "",
        f"ticket={args.ticket}" if args.ticket else "",
        f"since={args.since_hours}h" if args.since_hours else "",
    ] if x) or "全账"
    print(f"═══ 阶段耗时聚合（{scope}；账={args.file}）═══")
    print(f"{'pipe':<15} {'stage':<18} {'n':>4} {'p50':>8} {'p90':>8} {'avg':>8} {'max':>8} {'fail':>4}")
    for r in rows[:args.top]:
        print(f"{r['pipe']:<15} {r['stage']:<18} {r['n']:>4} "
              f"{fmt_ms(r['p50']):>8} {fmt_ms(r['p90']):>8} "
              f"{fmt_ms(r['avg']):>8} {fmt_ms(r['max']):>8} {r['fail']:>4}")
    if len(rows) > args.top:
        print(f"… 另 {len(rows)-args.top} 段（--top 放大）")
    if not rows:
        print("（无段行——账空或过滤面过窄）")

    # ── 整跑表：_run 终态行按 ts 倒序 ────────────────────────────
    runs.sort(key=lambda r: r.get("ts", ""), reverse=True)
    shown = runs[:args.top] if args.ticket else runs[:15]
    if shown:
        print(f"\n═══ 整跑终态（_run 行，{'ticket 过滤' if args.ticket else '末15'}）═══")
        print(f"{'ts':<26} {'pipe':<15} {'ticket':<10} {'state':<12} {'dur':>8}  detail")
        for r in shown:
            print(f"{r.get('ts','')[:26]:<26} {r.get('pipe','?'):<15} "
                  f"{r.get('ticket',''):<10} {r.get('state','?'):<12} "
                  f"{fmt_ms(float(r.get('dur_ms',0))):>8}  {r.get('detail','')[:60]}")

    # ── 单票明细：该票全部段行按 ts 升序（段间 dur 已是分段值）────
    if args.ticket:
        detail = []
        with open(args.file, "r", encoding="utf-8", errors="replace") as f:
            for raw in f:
                raw = raw.strip()
                if not raw:
                    continue
                try:
                    r = json.loads(raw)
                except Exception:
                    continue
                if r.get("ticket") == args.ticket and r.get("stage") not in ("_begin", ""):
                    detail.append(r)
        detail.sort(key=lambda r: r.get("ts", ""))
        print(f"\n═══ {args.ticket} 逐段流水（{len(detail)} 行）═══")
        for r in detail:
            print(f"  {r.get('ts','')[11:19]} {r.get('pipe','?'):<15} "
                  f"{r.get('stage','?'):<18} {r.get('state','?'):<6} "
                  f"{fmt_ms(float(r.get('dur_ms',0))):>8}  {r.get('detail','')[:60]}")

    if skipped:
        print(f"\n（坏行跳过 {skipped}）", file=sys.stderr)
    return 0


if __name__ == "__main__":
    sys.exit(main())

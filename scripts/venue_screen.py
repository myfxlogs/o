#!/usr/bin/env python3
# venue_screen.py —— venue_inst_new 机筛环本体（工单O-70890，o-vcscreen.timer 驱）
#
# 环:ops_esc_pending esc_class='venue_inst_new'（o-core instcensus tier1 已知类
# 新品事实帧——契约归唤知会话常规面但无消费件,84帧/7d积压单调涨实证）
# → OKX公共tickers实测流动性/波动 → 机筛处置:
#   下架(全部instId不在live ticker面)/零成交/锚定资产(24h区间<1%——USDC族
#   实证0.04-0.07%)/流动性不足(vol24h<LOW_USDT) → 处置行销账(研究席·源普查径)
#   其余 → 留pending=机筛后净面 + 机筛注行载 vol/range/class_hint/费算草稿
# 防洪:单拍处置≤VCSCREEN_CAP（缺省60——首跑排水84用,稳态日增~12不触）
# fail-closed:OKX双拉任一败=本拍全让位(禁拿缺角数据产假销)
# 冻结闸:cognition.autonomy/budget 同 esc_auto_file 先例
# 全env可调:VCSCREEN_DSN/VCSCREEN_TICKETS_DB/VCSCREEN_ENVF/VCSCREEN_DRY/
#   VCSCREEN_CAP/VCSCREEN_LOW_USDT/VCSCREEN_RANGE_PCT/VCSCREEN_SPOT_JSON/
#   VCSCREEN_SWAP_JSON(测试注入点)
import json
import os
import re
import subprocess
import sys
import time
import urllib.request

ENVF = os.environ.get("VCSCREEN_ENVF", "/opt/o-research/env")
DRY = os.environ.get("VCSCREEN_DRY", "") == "1"
CAP = int(os.environ.get("VCSCREEN_CAP", "60"))
LOW_USDT = float(os.environ.get("VCSCREEN_LOW_USDT", "100000"))
RANGE_PCT = float(os.environ.get("VCSCREEN_RANGE_PCT", "1.0"))
BACKLOG_TH = int(os.environ.get("VCSCREEN_BACKLOG_TH", "50"))
SEAT = "研究机"
DISP_SEAT = "研究席"  # 处置矩阵白名单席——源普查:% note_like 闸

# 锚定/收益型资产族（stablecoin/LST/法币金属token——range<1% 主判据的名录面,
# 仅作 class_hint 标注;判据本身不靠名录——新锚定资产漏网由 range 兜住）
STABLE_HINT = re.compile(
    r"^(USDC|RLUSD|USDG|PYUSD|USDS|USAT|DAI|FDUSD|TUSD|USDD|USD1|BFUSD|XUSD|"
    r"EURC|EURI|EURT|AEUR|XAUT|PAXG|BRL1|AUDF|AUDM|XAG|KAG|UGOLD|"
    r"STETH|WSTETH|RETH|CBETH|JITOSOL|OKSOL|WEETH|EZETH|FRXETH|SFRXETH|"
    r"METH|SWBTC|FBTC|TBTC|CBBTC|SOLVBTC|STBTC|LBTC|EBTC|UNIBTC)", re.I)

OKX_TICKERS = [
    "https://www.okx.com/api/v5/market/tickers?instType=SPOT",
    "https://www.okx.com/api/v5/market/tickers?instType=SWAP",
]


def log(msg):
    print(f"[vcscreen {time.strftime('%H:%M:%S')}] {msg}", flush=True)


def dsn():
    if os.environ.get("VCSCREEN_DSN"):
        return os.environ["VCSCREEN_DSN"]
    try:
        for line in open(ENVF):
            if line.startswith("FIN_PG_DSN="):
                return line.split("=", 1)[1].strip().strip('"')
    except OSError:
        pass
    return ""


DSN = dsn()


def psql(sql, timeout=30):
    if not DSN:
        raise RuntimeError("FIN_PG_DSN 读不出——fail-closed")
    r = subprocess.run(["psql", DSN, "-qAt", "-v", "ON_ERROR_STOP=1",
                        "-c", sql], capture_output=True, text=True,
                       timeout=timeout)
    if r.returncode != 0:
        raise RuntimeError(f"psql败: {r.stderr.strip()[:200]}")
    return [ln for ln in r.stdout.splitlines() if ln != ""]


def psql_exec(sql, timeout=30):
    if not DSN:
        raise RuntimeError("FIN_PG_DSN 读不出——fail-closed")
    r = subprocess.run(["psql", DSN, "-qAt", "-v", "ON_ERROR_STOP=1",
                        "-c", sql], capture_output=True, text=True,
                       timeout=timeout)
    if r.returncode != 0:
        raise RuntimeError(f"psql写败: {r.stderr.strip()[:200]}")
    return r.stdout.strip()


def lit(s):
    return "'" + s.replace("'", "''") + "'"


def ops_event_insert(seat, event, ticket, note, esc_class="", esc_scope=""):
    cols = "seat,event,ticket,note"
    vals = f"{lit(seat)},{lit(event)},{lit(ticket)},{lit(note)}"
    if esc_class or esc_scope:
        cols += ",esc_class,esc_scope"
        vals += f",{lit(esc_class)},{lit(esc_scope)}"
    if DRY:
        log(f"  [DRY] ops_event {event} seat={seat} ticket={ticket} "
            f"note={note[:80]}")
        return "dry"
    return psql_exec(f"INSERT INTO ops_event({cols}) VALUES({vals}) RETURNING id")


def fetch_tickers():
    """OKX SPOT+SWAP live ticker 面→{instId:row}；测试可经 env 注入 JSON 文件。"""
    out = {}
    for idx, url in enumerate(OKX_TICKERS):
        envj = os.environ.get(f"VCSCREEN_{'SPOT' if idx == 0 else 'SWAP'}_JSON")
        try:
            if envj and os.path.isfile(envj):
                data = json.load(open(envj))["data"]
            else:
                req = urllib.request.Request(
                    url, headers={"User-Agent": "o-vcscreen/1.0"})
                with urllib.request.urlopen(req, timeout=20) as r:
                    data = json.loads(r.read().decode())["data"]
        except Exception as e:
            raise RuntimeError(f"ticker拉败({url}): {e}")
        for d in data:
            out[d["instId"]] = d
    return out


def fnum(x):
    try:
        return float(x)
    except (TypeError, ValueError):
        return 0.0


def class_hint(base):
    if STABLE_HINT.match(base):
        return "stable_lst"
    return "crypto"


def screen_base(base, insts, tickers):
    """单 base 判定→(verdict, metrics)。verdict: alive|delisted|zero|
    stable|illiquid|survive。"""
    vol = 0.0
    rng = 0.0
    live = []
    for iid in insts:
        d = tickers.get(iid)
        if d is None:
            continue
        live.append(iid)
        vol += fnum(d.get("volCcy24h"))
        try:
            h, l, last = (fnum(d.get("high24h")), fnum(d.get("low24h")),
                          fnum(d.get("last")))
            if last > 0:
                rng = max(rng, (h - l) / last * 100.0)
        except Exception:
            pass
    if not live:
        return "delisted", {"vol": 0.0, "range": 0.0, "live": []}
    if vol <= 0:
        return "zero", {"vol": vol, "range": rng, "live": live}
    if rng < RANGE_PCT:
        return "stable", {"vol": vol, "range": rng, "live": live}
    if vol < LOW_USDT:
        return "illiquid", {"vol": vol, "range": rng, "live": live}
    return "survive", {"vol": vol, "range": rng, "live": live}


def survivor_line(eid, base, m):
    """机筛注行——survivor 费算草稿(机器算术,判断留研究/唤知面)。"""
    part_usd = m["vol"] * 0.01  # 1%日量参与假设——草稿参数非结论
    rt_fee = part_usd * 0.001   # ~10bps往返(fee_rt=0.001 config同量级)
    return (f"okx:{base} esc#{eid} vol24h=${m['vol']:,.0f} "
            f"range24h={m['range']:.1f}% cls={class_hint(base)} "
            f"草稿:1%日量≈${part_usd:,.0f} 往返费≈${rt_fee:,.0f}"
            f"(taker≈5bps×2+滑点估——公式件待研究席判)")


def main():
    stats = {"pending": 0, "screened": 0, "survive": 0, "reject": 0,
             "capped": 0, "backlog": 0}
    # ── 冻结闸 ──
    try:
        cfg = {}
        for ln in psql("SELECT key,value::text FROM app_config WHERE key IN "
                       "('cognition.autonomy.enabled','cognition.budget.tripped')"):
            parts = ln.split("|", 1)
            if len(parts) == 2:
                cfg[parts[0]] = parts[1].strip().strip('"')
        if cfg.get("cognition.autonomy.enabled", "true") != "true":
            log("autonomy_off——只落量表不动作")
            _gauge({"pending": 0, "screened": 0, "survive": 0,
                    "reject": 0, "capped": 0, "backlog": 0}, [])
            return
        if cfg.get("cognition.budget.tripped", "false") == "true":
            log("budget_tripped——只落量表不动作")
            _gauge({"pending": 0, "screened": 0, "survive": 0,
                    "reject": 0, "capped": 0, "backlog": 0}, [])
            return
    except Exception as e:
        log(f"warn 冻结闸读败({e})——放行")

    # ── 候选面 ──
    try:
        lines = psql("SELECT id,esc_scope,note FROM ops_esc_pending "
                     "WHERE esc_class='venue_inst_new' ORDER BY id")
    except Exception as e:
        log(f"候选面读败: {e}")
        lines = []
    stats["pending"] = len(lines)

    # ── ticker 面(fail-closed) ──
    try:
        tickers = fetch_tickers()
    except Exception as e:
        log(f"FATAL ticker面读败——本拍全让位: {e}")
        _gauge(stats, survivors=[])
        return

    survivors = []
    rejects = {}  # verdict → [esc_id,...]
    notes = {}
    for ln in lines:
        parts = ln.split("|", 2)
        if len(parts) != 3:
            continue
        eid_s, scope, note = parts
        eid = int(eid_s)
        m = re.search(r"base=(\S+)", note)
        if not m:
            continue
        base = m.group(1)
        insts_m = re.search(r"insts=(\S+)", note)
        insts = insts_m.group(1).split(",") if insts_m else [f"{base}-USDT"]
        verdict, met = screen_base(base, insts, tickers)
        stats["screened"] += 1
        if verdict == "survive":
            survivors.append((eid, base, met))
        else:
            rejects.setdefault(verdict, []).append((eid, base, met))

    # ── 处置(防洪CAP——超出顺延下拍,pending面仍在=不丢;按verdict聚批一行,
    #    升件#id逐件列——ops_esc_pending idrefs逐ref销,先例=研究席聚类处置) ──
    budget = CAP
    order = ["delisted", "zero", "stable", "illiquid"]
    for verdict in order:
        items = rejects.get(verdict, [])
        if not items:
            continue
        take = items[:budget]
        overflow = items[budget:]
        refs = " ".join(f"升件#{e}" for e, _, _ in take)
        detail = "; ".join(
            f"okx:{b} vol={m['vol']:,.0f} range={m['range']:.2f}%"
            for _, b, m in take[:12])
        note = (f"源普查: venue_inst_new机筛→拒({verdict})×{len(take)}"
                f"——{refs} 逐件={detail}{'…' if len(take) > 12 else ''} "
                f"证=OKX /market/tickers volCcy24h/range24h 实测"
                f"(机筛O-70890,判据vol≥${LOW_USDT:,.0f}∧range≥{RANGE_PCT}%)")
        if DRY:
            log(f"  [DRY] 处置×{len(take)} verdict={verdict} refs={refs[:120]}")
        else:
            ops_event_insert(DISP_SEAT, "处置", "", note)
        budget -= len(take)
        stats["reject"] += len(take)
        for eid, base, met in overflow:
            stats["capped"] += 1
            log(f"  防洪顺延 升件#{eid} okx:{base} verdict={verdict}")
    stats["survive"] = len(survivors)

    # ── 机筛注(survivor 净面+费算草稿——每拍刷新) ──
    if survivors and not DRY:
        body = "\n".join(survivor_line(e, b, m) for e, b, m in survivors)
        note = (f"venue_inst_new机筛净面 {len(survivors)}件(判据vol≥${LOW_USDT:,.0f}"
                f"∧range≥{RANGE_PCT}%∧live)——草稿费算件如下,判断归研究/唤知面:\n"
                + body)
        ops_event_insert(SEAT, "机筛注", "venue_screen", note)
    elif survivors:
        for e, b, m in survivors[:10]:
            log(f"  [DRY] survivor 升件#{e} okx:{b} {survivor_line(e,b,m)[:100]}")

    # ── 研究席投递(消化节拍——survivor批投'研究席:'desk票触发②唤研究席;
    #    在队不重复投,机算草稿随票——研究只做判断不做算术) ──
    if survivors and not DRY:
        try:
            open_t = psql("SELECT 1 FROM ops_ticket_desk WHERE closed IS NOT TRUE "
                          "AND note ~ '^研究席[:：].*venue_inst_new机筛' LIMIT 1")
        except Exception:
            open_t = ["1"]  # 读败保守不投——下拍再验
        if not open_t:
            top = sorted(survivors, key=lambda x: -x[2]["vol"])[:15]
            lines_s = "\n".join(survivor_line(e, b, m) for e, b, m in top)
            tnote = (f"研究席: venue_inst_new机筛净面{len(survivors)}件待判读立卡"
                     f"——机算草稿已在案(ops_event机筛注最新行),判据vol≥"
                     f"${LOW_USDT:,.0f}∧range≥{RANGE_PCT}%∧live;"
                     f"top15按vol降序:\n{lines_s}\n"
                     f"产出径=fin_opp_hypothesis窄门卡(收益公式闸照旧);"
                     f"机筛O-70890 provenance=机器投递非人工注")
            ops_event_insert(SEAT, "工单", "", tnote)
            log(f"  研究席投递×{len(survivors)}件(top15载票)")

    # ── 积压阈升件(在队不重复发——pending面自带去重视野) ──
    stats["backlog"] = stats["pending"]
    if stats["pending"] > BACKLOG_TH and not DRY:
        try:
            open_b = psql("SELECT 1 FROM ops_esc_pending "
                          "WHERE esc_class='vcenscreen_backlog' LIMIT 1")
        except Exception:
            open_b = []
        if not open_b:
            ops_event_insert(
                SEAT, "升件", "",
                f"vcenscreen积压闸: venue_inst_new pending={stats['pending']}>"
                f"{BACKLOG_TH}——机筛环吞吐不足或信号面暴涨,裁决面复核"
                f"(机筛O-70890)", "vcenscreen_backlog", "venue_screen")

    _gauge(stats, survivors)
    log(f"拍讫 pending={stats['pending']} screened={stats['screened']} "
        f"survive={stats['survive']} reject={stats['reject']} "
        f"capped={stats['capped']} backlog={stats['backlog']} dry={int(DRY)}")


def _gauge(stats, survivors):
    note = (f"pending={stats['pending']} screened={stats['screened']} "
            f"survive={stats['survive']} reject={stats['reject']} "
            f"capped={stats['capped']} survivors={','.join(b for _,b,_ in survivors[:30])}")
    try:
        ops_event_insert(SEAT, "量表", "venue_screen", note)
    except Exception as e:
        log(f"量表行写败: {e}")


if __name__ == "__main__":
    try:
        main()
    except Exception as e:
        log(f"FATAL {e}")
        sys.exit(1)

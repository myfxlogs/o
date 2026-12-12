#!/usr/bin/env python3
# esc_auto_file.py —— 机器升件自动立案环本体（工单O-70870，o-escfile.timer 驱）
#
# 环:ops_esc_pending 审计格式升件（「审计/<域>: <题> [Pn] 维度=X 位置=Y …」族，
# seat='审计席' esc_class='审计'）→ 质量滤网 → 总工办票。
#   P1 → 公池直立（tickets.db state=dispatched assignee空——§15谁闲谁领）
#   P2/P3 → 候审面（ops_event 立案行标记候审——COS日级批审，不直立防噪音淹队）
#   尸斑豁免：unit_state_drift/除编/尸斑类不立（随除编自然灭）
#   幂等去重：同根升件（esc_scope+首位置文件=dedup键）已有在飞/已落票
#     →不重复立，追加证据行到既有票（ops_event 立案·证据追加）
#   防洪水闸：单拍 P1 立案 ≤ESC_FILE_FLOOD_CAP（缺省3）
#   回路闭环：机立案票 deployed 后源升件仍在 ops_esc_pending 超宽限
#     →升件行打回（假竣工嫌疑——销件归处置/自我径，本环只述事实）
#
# 全部判据可调 env：ESC_FILE_DSN/ESC_FILE_TICKETS_DB/ESC_FILE_PROMPTS_DIR/
#   ESC_FILE_SEAT_TICKET/ESC_FILE_SEAT_SEND/ESC_FILE_DRY/ESC_FILE_FLOOD_CAP/
#   ESC_FILE_GRACE_H。spec SSOT=/opt/o-research/prompts/O-70870-auto-initiation.md。
import os
import re
import sqlite3
import subprocess
import sys
import time

ENVF = os.environ.get("ESC_FILE_ENVF", "/opt/o-research/env")
TICKETS_DB = os.environ.get("ESC_FILE_TICKETS_DB", "/opt/o-research/share/tickets.db")
PROMPTS_DIR = os.environ.get("ESC_FILE_PROMPTS_DIR", "/opt/o-research/prompts")
SEAT_TICKET = os.environ.get("ESC_FILE_SEAT_TICKET", "/opt/o-research/bin/seat_ticket.sh")
SEAT_SEND = os.environ.get("ESC_FILE_SEAT_SEND", "/opt/o-research/bin/seat_send.sh")
DRY = os.environ.get("ESC_FILE_DRY", "") == "1"
FLOOD_CAP = int(os.environ.get("ESC_FILE_FLOOD_CAP", "3"))
GRACE_H = float(os.environ.get("ESC_FILE_GRACE_H", "12"))
SEAT = "立案环"
TERMINAL = ("deployed", "dropped")

AUDIT_RE = re.compile(r"\[P([123])\][^\]]*维度=(\S+)\s+位置=(\S+)")
HEAD_RE = re.compile(r"审计/[^:]+:\s*(.*?)\s*\[P[123]\]")
CORPSE_RE = re.compile(r"unit_state_drift|尸斑|除编|dead[-_ ]?unit|残响", re.I)
ESCREF_RE = re.compile(r"升件#?(\d+(?:/\d+)*)")


def log(msg):
    print(f"[escfile {time.strftime('%H:%M:%S')}] {msg}", flush=True)


def dsn():
    if os.environ.get("ESC_FILE_DSN"):
        return os.environ["ESC_FILE_DSN"]
    try:
        for line in open(ENVF):
            if line.startswith("FIN_PG_DSN="):
                return line.split("=", 1)[1].strip().strip('"')
    except OSError:
        pass
    return ""


DSN = dsn()


def psql(sql, timeout=30):
    """单语句查询→原始行 list[str]（-A -t；列切分归调用方——note 含 | 不污染）。"""
    if not DSN:
        raise RuntimeError("FIN_PG_DSN 读不出——fail-closed")
    r = subprocess.run(
        ["psql", DSN, "-qAt", "-v", "ON_ERROR_STOP=1", "-c", sql],
        capture_output=True, text=True, timeout=timeout)
    if r.returncode != 0:
        raise RuntimeError(f"psql败: {r.stderr.strip()[:200]}")
    return [ln for ln in r.stdout.splitlines() if ln != ""]


def psql_exec(sql, timeout=30):
    if not DSN:
        raise RuntimeError("FIN_PG_DSN 读不出——fail-closed")
    r = subprocess.run(
        ["psql", DSN, "-qAt", "-v", "ON_ERROR_STOP=1", "-c", sql],
        capture_output=True, text=True, timeout=timeout)
    if r.returncode != 0:
        raise RuntimeError(f"psql写败: {r.stderr.strip()[:200]}")
    return r.stdout.strip()


def lit(s):
    return "'" + s.replace("'", "''") + "'"


def sq(sql, args=()):
    con = sqlite3.connect(TICKETS_DB, timeout=15)
    try:
        return con.execute(sql, args).fetchall()
    finally:
        con.close()


def sq_exec(sql, args=()):
    con = sqlite3.connect(TICKETS_DB, timeout=15)
    try:
        con.execute(sql, args)
        con.commit()
    finally:
        con.close()


def parse_loc_first(loc):
    """位置=字段首文件——去行号尾缀（:158-165+263-267）供 dedup 键。"""
    first = loc.split(";")[0].strip()
    return re.sub(r":\d.*$", "", first)


def dedup_key(scope, loc):
    return f"{scope}|{parse_loc_first(loc)}"


def parse_esc(note):
    m = AUDIT_RE.search(note)
    if not m:
        return None
    plevel, dim, loc = m.group(1), m.group(2), m.group(3)
    hm = HEAD_RE.search(note)
    headline = hm.group(1).strip() if hm else note[:60]
    headline = re.sub(r"\s+", " ", headline)
    rm = re.search(r"RED=(\S+)", note)
    bm = re.search(r"分支=(\S+)", note)
    return {"plevel": plevel, "dim": dim, "loc": loc, "headline": headline,
            "red": rm.group(1) if rm else "", "branch": bm.group(1) if bm else ""}


def alloc_ticket():
    """O-70xxx 带 +10 步进；全局占用集（tickets.db+ops_event 60d+prompts 文件名）防撞。"""
    used = set()
    for (t,) in sq("SELECT ticket FROM tickets WHERE ticket GLOB 'O-[0-9]*'"):
        mm = re.match(r"O-(\d+)$", t)
        if mm:
            used.add(int(mm.group(1)))
    try:
        for ln in psql("SELECT DISTINCT ticket FROM ops_event "
                       "WHERE ts>now()-interval '60 days' AND ticket ~ '^O-[0-9]+$'"):
            mm = re.match(r"O-(\d+)$", ln)
            if mm:
                used.add(int(mm.group(1)))
    except Exception as e:
        log(f"warn 票号占用集 ops_event 侧读败({e})——tickets.db+prompts 仍覆盖")
    try:
        for f in os.listdir(PROMPTS_DIR):
            mm = re.match(r"O-(\d+)-", f)
            if mm:
                used.add(int(mm.group(1)))
    except OSError:
        pass
    band = [n for n in used if 70000 <= n <= 70999]
    n = (max(band) if band else 70790) + 10
    while n in used:
        n += 10
    return f"O-{n}"


def spec_text(tk, esc_id, scope, p, note, key):
    """机生 spec——升件全文+关联族串+验收锚模板（从升件判读提取）。"""
    money = bool(re.search(r"internal/(risk|execution|ledger|trading)/|cmd/core",
                           p["loc"]))
    gate = ("- 钱径面触 internal/{risk,execution,ledger,trading}/cmd/core——"
            "check_all 全谱+绿戳+复审过 sha 绑定，无快道\n" if money
            else "- 工程面——check_all 绿戳+复审过 sha 绑定\n")
    refs = sorted(set(int(x) for x in re.findall(r"#(\d{4,6})", note)))
    refs_s = ",".join(f"#{r}" for r in refs[:8]) or "无"
    return f"""# {tk} {p['headline']}（机器立案·升件{esc_id}）

> provenance=机器立案(立案环 O-70870)——与人类立案可区分审计;
> 源=ops_event#{esc_id} seat=审计席 esc_scope={scope};dedup_key={key}

## 实证锚（升件全文——审计席 RED 实证在案，勿重探）
{note}

## 关联族串（从升件判读提取）
- esc_scope={scope} 维度={p['dim']} dedup_key={key}
- 位置={p['loc']}
- RED={p['red'] or '未标'}  分支={p['branch'] or '未标'}
- 升件内关联案卷引用={refs_s}

## 验收锚
- RED 测试转绿：{p['red'] or '<升件 RED= 字段所指测试路径+函数>'}（修法落地后自然 GREEN——断言正确语义非断言 bug 存在）
- 升件#{esc_id} 销：处置/恢复行引升件#{esc_id}——票竣工而升件未销=假竣工，立案环闭环核查打回
{gate}- 收口=[施工收口:{tk}] @ sha=<40位全sha> lane=direct
"""


def write_spec(tk, esc_id, scope, p, note, key):
    slug = re.sub(r"^audit_", "", scope)
    slug = re.sub(r"[^a-z0-9]+", "-", slug.lower()).strip("-")[:40] or "esc"
    fn = f"{tk}-auto-{slug}.md"
    path = os.path.join(PROMPTS_DIR, fn)
    with open(path, "w", encoding="utf-8") as f:
        f.write(spec_text(tk, esc_id, scope, p, note, key))
    return f"prompts/{fn}", path


def ops_event_insert(seat, event, ticket, note, esc_class="", esc_scope=""):
    cols = "seat,event,ticket,note"
    vals = f"{lit(seat)},{lit(event)},{lit(ticket)},{lit(note)}"
    if esc_class or esc_scope:
        cols += ",esc_class,esc_scope"
        vals += f",{lit(esc_class)},{lit(esc_scope)}"
    if DRY:
        log(f"  [DRY] ops_event {event} seat={seat} ticket={ticket} note={note[:80]}")
        return "dry"
    return psql_exec(f"INSERT INTO ops_event({cols}) VALUES({vals}) RETURNING id")


def seat_ticket_sign(ticket, note):
    if DRY:
        log(f"  [DRY] seat_ticket {ticket} dispatched {note[:60]}")
        return True
    env = dict(os.environ, SEAT_NAME=SEAT)
    r = subprocess.run(["bash", SEAT_TICKET, ticket, "dispatched", note],
                       env=env, capture_output=True, text=True, timeout=30)
    if r.returncode != 0:
        log(f"  warn seat_ticket {ticket} 败: {(r.stderr or r.stdout).strip()[:160]}")
        return False
    return True


def seat_send(seat, msg):
    if DRY:
        log(f"  [DRY] seat_send {seat}: {msg[:60]}")
        return
    subprocess.run(["bash", SEAT_SEND, seat, msg],
                   capture_output=True, text=True, timeout=20)


def esc_ids_of(note):
    ids = set()
    for m in ESCREF_RE.finditer(note or ""):
        for part in m.group(1).split("/"):
            if part.isdigit():
                ids.add(int(part))
    return ids


def my_ledger():
    """机立案台账：dedup_key → {'ticket':T|''}——立案行 note 内 dedup=<key> 解析。
    O-99960：queued 行附 age_h（候审滞留龄——量表 q_old_h 出账，滞留可视）。"""
    led = {}
    try:
        # 注：带票立案行经 ev_canonicalize 转工单——读面须含两事件
        # 列序=age_h|ticket|note——note 内 dedup 键自带 |，age_h 居首
        # 保 note 殿后不被内部 | 截断（split('|',2) 语义依赖此序）。
        lines = psql("SELECT COALESCE(EXTRACT(EPOCH FROM now()-ts)/3600,0),ticket,note "
                     "FROM ops_event WHERE event IN ('立案','工单') "
                     "AND seat='立案环' AND ts>now()-interval '90 days'")
    except Exception as e:
        log(f"warn 立案台账读败({e})——按空台账走(重立风险由票链接查兜底)")
        return led
    for ln in lines:
        parts = ln.split("|", 2)
        age_h = float(parts[0]) if parts and parts[0] else 0.0
        tk = parts[1] if len(parts) > 1 else ""
        note = parts[2] if len(parts) > 2 else ""
        m = re.search(r"dedup=(\S+)", note)
        if not m:
            continue
        key = m.group(1)
        if "候审" in note and not tk:
            ent = led.setdefault(key, {"ticket": "", "kind": "queued", "age_h": 0.0})
            ent["age_h"] = max(ent.get("age_h", 0.0), age_h)
        elif tk:
            led[key] = {"ticket": tk, "kind": "filed", "age_h": age_h}
    return led


def ticket_states():
    return {t: s for t, s in sq("SELECT ticket,state FROM tickets")}


def spec_linkage(spec, eid, scope):
    """票↔升件链接判据：spec 文件/正文含 升件#id 引用式 或 esc_scope 字面。"""
    body = ""
    if spec:
        if spec.startswith("/") and os.path.isfile(spec):
            try:
                body = open(spec, encoding="utf-8", errors="replace").read()
            except OSError:
                body = ""
        elif not spec.startswith("/"):
            body = spec
    if not body:
        return False
    if scope and scope in body:
        return True
    return eid in esc_ids_of(body)


def evt_linkage_map():
    """ops_event 票面升件引用图：ticket → {esc_ids}（60d 窗）。"""
    mp = {}
    try:
        lines = psql("SELECT ticket,note FROM ops_event WHERE ticket ~ '^O-[0-9]+$' "
                     "AND note ~ '升件#' AND ts>now()-interval '60 days'")
    except Exception:
        return mp
    for ln in lines:
        parts = ln.split("|", 1)
        tk = parts[0]
        note = parts[1] if len(parts) > 1 else ""
        mp.setdefault(tk, set()).update(esc_ids_of(note))
    return mp


def find_human_ticket(eid, scope, evt_map):
    """非机立案在飞票链接查——spec 列逐票读；返 (ticket,state)|None。"""
    for tk, st, spec in sq("SELECT ticket,state,spec FROM tickets"):
        if st == "dropped" or not tk:
            continue
        if eid in evt_map.get(tk, set()):
            return tk, st
        if spec_linkage(spec or "", eid, scope):
            return tk, st
    return None


def append_evidence(tk, st, esc_id, key):
    # 幂等：票面已有载本升件的行→不重复追加，防每拍刷屏。
    # 三形态全覆盖：立案环原签行 / 工单落地行 / 出生闸改写的自我·处置追行
    # （追行 note 内嵌「原seat=立案环 原题：…升件#<eid>…」）。
    try:
        seen = psql("SELECT 1 FROM ops_event WHERE ts>now()-interval '30 days' "
                    f"AND note ~ '升件#{esc_id}([^0-9]|$)' "
                    "AND (seat='立案环' OR note ~ '原seat=立案环') LIMIT 1")
        if seen:
            return
    except Exception:
        return  # 读败保守不追加——证据行下拍再补，宁缺勿刷
    note = (f"立案环/机器立案证据追加——升件#{esc_id}同根在案 "
            f"dedup={key} 票={tk}({st})不重复立 证=升件#{esc_id}仍在ops_esc_pending")
    ops_event_insert(SEAT, "立案", tk, note)


def intake_frozen():
    """intake_freeze 闸态单源消费（tools/opstool/intake_freeze_gate.sh）。"""
    gate = os.environ.get(
        "ESC_FILE_INTAKE_GATE",
        os.path.normpath(os.path.join(os.path.dirname(os.path.abspath(__file__)),
                                      "..", "tools", "opstool", "intake_freeze_gate.sh")))
    env = os.environ.copy()
    if DSN:
        env["O_IFG_DSN"] = DSN
    try:
        r = subprocess.run(["bash", gate], capture_output=True, text=True,
                           timeout=20, env=env)
    except Exception as e:
        log(f"  intake_freeze闸读败({e})——fail-closed停直派")
        return True
    if r.returncode == 0:
        return False
    if r.returncode == 4:
        return True
    log(f"  intake_freeze闸读败(rc={r.returncode} {r.stderr.strip()[:120]})——fail-closed停直派")
    return True


def file_ticket(tk, esc_id, scope, p, note, key):
    """返 True=立案链走完（或DRY）；False=撞号弃立；'frozen'=背压闸停直派。"""
    if intake_frozen():
        log(f"  intake_freeze背压冻结——{tk}/升件#{esc_id}直派顺延（O-68300件A闸）")
        return "frozen"
    spec_rel, spec_abs = write_spec(tk, esc_id, scope, p, note, key)
    title = p["headline"]
    if len(title) > 60:
        title = title[:57] + "…"
    title += "（机立）"
    if not DRY:
        sq_exec("INSERT INTO tickets(ticket,state,title,spec,prio,assignee) "
                "VALUES(?,?,?,?,'P1',NULL) "
                "ON CONFLICT(ticket) DO NOTHING",
                (tk, "dispatched", title, spec_abs))
        # 撞号守卫（O-99960）：alloc→insert 非原子——他席同窗取同号时
        # DO NOTHING 保其行不覆盖；验归属（spec 须=本次机生件绝对径）
        # 再签字/落台账，撞件本拍弃立下拍重 alloc（原 DO UPDATE 会把
        # 他票 title/spec/prio 覆写成机生 spec=毁他票实锤缺陷）。
        own = sq("SELECT spec FROM tickets WHERE ticket=?", (tk,))
        if not own or own[0][0] != spec_abs:
            log(f"  撞号弃立 {tk}——票号已被他件占用，本拍跳过下拍重 alloc")
            return False
    ok = seat_ticket_sign(tk, f"机器立案——升件#{esc_id} [P1] {p['headline'][:60]}[立案环]")
    if not ok:
        log(f"  warn {tk} seat_ticket 败——票行在册但签字缺，台账待补")
    fnote = (f"立案环/机器立案 P1 升件#{esc_id} dedup={key} "
             f"spec={spec_rel} 概要={p['headline'][:60]} "
             f"证=升件#{esc_id}全文+位置+RED锚在spec")
    ops_event_insert(SEAT, "立案", tk, fnote)
    log(f"  立案 {tk} ← 升件#{esc_id} [{p['plevel']}] {p['headline'][:50]}")
    return True


def queue_review(esc_id, scope, p, note, key):
    fnote = (f"立案环/机器立案候审 P{p['plevel']} 升件#{esc_id} dedup={key} "
             f"概要={p['headline'][:60]} 证=升件#{esc_id}全文在案——COS日级批审")
    ops_event_insert(SEAT, "立案", "", fnote)
    log(f"  候审 升件#{esc_id} [P{p['plevel']}] {p['headline'][:50]}")


def repair_unsigned(led, states):
    """签字缺补账（O-99960）：file_ticket 内 seat_ticket_sign 败=票行在册
    签字缺——台账 filed 行已落则主循环永不重试。补账判据三重保险：
    ①票仍 dispatched（态已推进=签字缺属历史瑕疵，重签 dispatched 会
    触发 seat_ticket 只进不退面回退票态=禁径）；②transitions 无
    立案环 dispatched 签（sqlite 直查——签字落点在 tickets.db 非
    ops_event）；③重签成功才落补签簿记行。返补签数。"""
    n = 0
    for key, ent in led.items():
        tk = ent.get("ticket") or ""
        if not tk or ent.get("kind") != "filed" or states.get(tk) != "dispatched":
            continue
        try:
            signed = sq("SELECT 1 FROM transitions WHERE ticket=? "
                        "AND state='dispatched' AND seat='立案环' LIMIT 1", (tk,))
        except Exception as e:
            log(f"  warn 补签面读败 {tk}: {e}")
            continue
        if signed:
            continue
        if seat_ticket_sign(tk, f"机器立案补签——票在册签字缺[立案环]"):
            ops_event_insert(SEAT, "立案", tk,
                             f"立案环/机器立案补签 P1 dedup={key}——"
                             "票行在册签字缺下拍补（O-99960）")
            n += 1
            log(f"  补签 {tk} dedup={key}")
    return n


def closure_check():
    """机立案票闭环核查：deployed+宽限过+源升件仍 pending → 升件打回。"""
    flags = 0
    try:
        filed = [ln.split("|", 1) for ln in psql(
            "SELECT ticket,note FROM ops_event WHERE event IN ('立案','工单') "
            "AND seat='立案环' AND ticket ~ '^O-[0-9]+$' "
            "AND note ~ '机器立案 P1' AND ts>now()-interval '90 days'")]
    except Exception as e:
        log(f"warn 闭环面读败({e})")
        return 0
    pend_ids = set()
    try:
        for ln in psql("SELECT id FROM ops_esc_pending"):
            pend_ids.add(int(ln))
    except Exception as e:
        log(f"warn pending面读败({e})")
        return 0
    states = ticket_states()
    now = time.time()
    for parts in filed:
        tk = parts[0]
        note = parts[1] if len(parts) > 1 else ""
        if states.get(tk) != "deployed":
            continue
        dep = sq("SELECT ts FROM transitions WHERE ticket=? AND state='deployed' "
                 "ORDER BY id DESC LIMIT 1", (tk,))
        if not dep:
            continue
        # transitions.ts=julianday→epoch
        dep_epoch = (float(dep[0][0]) - 2440587.5) * 86400
        if now - dep_epoch < GRACE_H * 3600:
            continue
        esc_ids = esc_ids_of(note)
        # 证据追加行的同根升件也并入核查（同票多源）
        try:
            for ln in psql("SELECT note FROM ops_event WHERE event IN ('立案','工单') "
                           f"AND seat='立案环' AND ticket={lit(tk)} "
                           "AND note ~ '证据追加' AND ts>now()-interval '90 days'"):
                esc_ids.update(esc_ids_of(ln))
        except Exception:
            pass
        still = sorted(e for e in esc_ids if e in pend_ids)
        if not still:
            continue
        flagged = psql_exec(
            "SELECT count(*) FROM ops_event WHERE event='升件' "
            f"AND esc_class='立案闭环' AND ticket={lit(tk)}")
        if flagged.strip() not in ("0", ""):
            continue
        ids_s = ",".join(f"#{e}" for e in still)
        fnote = (f"立案环闭环核查：票{tk}已deployed但源升件{ids_s}仍在"
                 "ops_esc_pending——假竣工打回裁决（销件归处置/自我径，本环只述事实）")
        ops_event_insert(SEAT, "升件", tk, fnote, "立案闭环", "auto_file_closure")
        seat_send("COS", f"[立案环闭环断]{tk}已deployed但{ids_s}未销——假竣工打回裁决")
        flags += 1
        log(f"  闭环断 {tk} 源升件{ids_s}仍pending→打回")
    return flags


def main():
    stats = {"cand": 0, "filed": 0, "queued": 0, "dedup": 0, "corpse": 0,
             "flag": 0, "resign": 0, "freeze_skip": 0, "gated": ""}
    led = {}  # 冻结闸下不赋值——量表 q_old_h 兜底面
    # ── 冻结闸：autonomy 关/budget 破 → 只落量表不动作 ──
    try:
        cfg = {}
        for ln in psql("SELECT key,value::text FROM app_config WHERE key IN "
                       "('cognition.autonomy.enabled','cognition.budget.tripped')"):
            parts = ln.split("|", 1)
            if len(parts) == 2:
                cfg[parts[0]] = parts[1].strip().strip('"')
        if cfg.get("cognition.autonomy.enabled", "true") != "true":
            stats["gated"] = "autonomy_off"
        elif cfg.get("cognition.budget.tripped", "false") == "true":
            stats["gated"] = "budget_tripped"
    except Exception as e:
        log(f"warn 冻结闸读败({e})——放行(登记册缺=不挡立案)")

    if not stats["gated"]:
        # ── 候选面：审计格式+pending+惧值序 ──
        try:
            lines = psql(
                "SELECT id,esc_scope,valence,note FROM ops_esc_pending "
                "WHERE seat='审计席' AND esc_class='审计' "
                "AND note ~ '\\[P[123]\\][^]]*维度=[^ ]+ +位置=[^ ]' "
                "ORDER BY valence DESC, id")
            cands = []
            for ln in lines:
                parts = ln.split("|", 3)
                if len(parts) == 4:
                    cands.append(parts)
        except Exception as e:
            log(f"候选面读败: {e}")
            cands = []
        stats["cand"] = len(cands)

        led = my_ledger()
        states = ticket_states()
        evt_map = evt_linkage_map()

        for parts in cands:
            eid_s, scope, _val, note = parts
            eid = int(eid_s)
            p = parse_esc(note)
            if not p:
                continue
            # 尸斑豁免
            if CORPSE_RE.search(scope) or CORPSE_RE.search(note):
                stats["corpse"] += 1
                continue
            key = dedup_key(scope, p["loc"])
            ent = led.get(key)
            if ent:
                tk0 = ent.get("ticket") or ""
                st0 = states.get(tk0, "?")
                if tk0 and st0 == "deployed":
                    stats["dedup"] += 1
                    continue  # 已落地——闭环面另管，不重复立
                if tk0 and st0 not in TERMINAL:
                    append_evidence(tk0, st0, eid, key)
                    stats["dedup"] += 1
                    continue  # 在飞——证据追加不重复立
                if not tk0:
                    stats["dedup"] += 1
                    continue  # 候审面已载
                # dropped=票废——落穿放行重立（下方人类票链接查亦跳 dropped）
            # 人类票链接查（机台账未命中才查——省 spec 读面）
            link = find_human_ticket(eid, scope, evt_map)
            if link:
                tk1, st1 = link
                if st1 != "deployed":
                    append_evidence(tk1, st1, eid, key)
                stats["dedup"] += 1
                continue
            # 放行：P1 立案（防洪闸）/ P2P3 候审
            if p["plevel"] == "1":
                if stats["filed"] >= FLOOD_CAP:
                    log(f"  防洪闸：本拍立案已{stats['filed']}件——升件#{eid}顺延下拍")
                    continue
                tk = alloc_ticket()
                filed_rc = file_ticket(tk, eid, scope, p, note, key)
                if filed_rc == "frozen":
                    stats["freeze_skip"] += 1
                elif filed_rc:
                    led[key] = {"ticket": tk, "kind": "filed", "age_h": 0.0}
                    stats["filed"] += 1
                # 撞号弃立=False/背压冻结='frozen'——不记台账不计数，下拍重 alloc
            else:
                queue_review(eid, scope, p, note, key)
                led[key] = {"ticket": "", "kind": "queued", "age_h": 0.0}
                stats["queued"] += 1

        # ── 签字缺补账：file_ticket 撞/败后票在册未签——dispatched 态
        #    且 transitions 无立案环 dispatched 签→重签（O-99960；
        #    态已推进=签字缺属历史瑕疵不回补——只进不退闸下重签
        #    dispatched 会回退票态=禁径）。
        stats["resign"] = repair_unsigned(led, states)

        # ── 回路闭环核查 ──
        stats["flag"] = closure_check()

    # ── 量表行（恒落——管线活性可见）──
    # q_old_h=候审面最老滞留龄（h，-1=无候审）——O-99960 候审滞留可视化；
    # resign=签字缺补签数。
    q_old = max((ent.get("age_h", 0.0) for ent in led.values()
                 if ent.get("kind") == "queued"), default=-1.0)
    q_old_s = f"{q_old:.1f}" if q_old >= 0 else "-1"
    note = (f"cand={stats['cand']} filed={stats['filed']} queued={stats['queued']} "
            f"dedup={stats['dedup']} corpse={stats['corpse']} flag={stats['flag']} "
            f"resign={stats['resign']} freeze_skip={stats['freeze_skip']} q_old_h={q_old_s} "
            f"gated={stats['gated'] or '-'} dry={int(DRY)}")
    try:
        ops_event_insert(SEAT, "量表", "auto_file", note)
    except Exception as e:
        log(f"量表行写败: {e}")
    log(f"拍讫 {note}")


if __name__ == "__main__":
    try:
        main()
    except Exception as e:
        log(f"FATAL {e}")
        sys.exit(1)

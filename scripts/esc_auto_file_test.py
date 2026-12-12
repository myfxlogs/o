#!/usr/bin/env python3
# esc_auto_file_test.py —— 机器立案环纯夹具桩测（零 DB，O-99960）：
# 幂等面=dedup_key/parse_loc_first/my_ledger 解析（note 内 | 不截断）；
# 超时面=closure_check GRACE_H 宽限判据；责任归属=候审票空面归COS/
# 补签三重保险；资金语义=spec_text 钱径闸词面；撞号守卫=DO NOTHING
# 归属验不毁他票。psql/sq/seat_* 全 monkeypatch——零真库零真签。
import sys, os, tempfile, shutil, time
sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import esc_auto_file as ef


def main():
    tmp = tempfile.mkdtemp(prefix="escfile-test.")
    old_prompts = ef.PROMPTS_DIR
    ef.PROMPTS_DIR = tmp
    calls = {"sign": [], "ops": [], "send": []}
    old_sign, old_ops, old_send = ef.seat_ticket_sign, ef.ops_event_insert, ef.seat_send
    ef.seat_ticket_sign = lambda tk, note: calls["sign"].append((tk, note)) or True
    ef.ops_event_insert = lambda seat, ev, tk, note, *a, **kw: calls["ops"].append(
        (seat, ev, tk, note)) or "1"
    ef.seat_send = lambda seat, msg: calls["send"].append((seat, msg))
    saved = {k: getattr(ef, k) for k in ("psql", "psql_exec", "sq", "sq_exec",
                                         "ticket_states")}
    old_intake = ef.intake_frozen
    ef.intake_frozen = lambda: False
    try:
        # ── 案1 幂等：dedup 键/位置归一 ──
        assert ef.parse_loc_first("a/b.go:158-165+263-267;c/d.go:1") == "a/b.go"
        assert ef.parse_loc_first("a/b.go") == "a/b.go"
        assert ef.dedup_key("audit_x", "a/b.go:1-2") == "audit_x|a/b.go"
        p = ef.parse_esc("审计/hunger: 题名 here [P2] 维度=B 位置=internal/x.go:1-2 RED=t")
        assert p and p["plevel"] == "2" and p["dim"] == "B" and p["loc"] == "internal/x.go:1-2"

        # ── 案2 幂等：my_ledger 解析——age_h 居首+note 内 | 不截断 ──
        ef.psql = lambda sql, timeout=30: [
            "48.2|O-70910|立案环/机器立案 P1 升件#1 dedup=k1|f.go spec=x",
            "12.0||立案环/机器立案候审 P2 升件#91462 "
            "dedup=audit_lifecycle_mint_atomic|internal/portfolio/lifecycle/fasttrack.go 概要=x",
            "99.9||立案环/量表行无 dedup 键应跳过",
        ]
        led = ef.my_ledger()
        assert led["k1|f.go"]["ticket"] == "O-70910" and led["k1|f.go"]["kind"] == "filed"
        assert abs(led["k1|f.go"]["age_h"] - 48.2) < 0.01
        qk = "audit_lifecycle_mint_atomic|internal/portfolio/lifecycle/fasttrack.go"
        assert qk in led and led[qk]["kind"] == "queued" and led[qk]["ticket"] == ""
        assert abs(led[qk]["age_h"] - 12.0) < 0.01, led[qk]

        # ── 案3 责任归属+资金语义：候审=立案行 ticket='' seat=立案环；
        #    spec 机生 provenance 在；钱径位置→check_all 全谱闸词面 ──
        calls["ops"].clear()
        ef.queue_review(91462, "audit_x", {"plevel": "2", "headline": "h"}, "n", "k")
        assert calls["ops"][-1][0] == "立案环" and calls["ops"][-1][2] == ""
        assert "候审" in calls["ops"][-1][3]
        hd = {"plevel": "1", "headline": "h", "dim": "A", "red": "", "branch": ""}
        _, s_money = ef.write_spec("O-99998", 1, "audit_x",
                                   dict(hd, loc="internal/ledger/x.go:1"), "note", "k")
        assert "provenance=机器立案" in open(s_money, encoding="utf-8").read()
        assert "check_all 全谱" in open(s_money, encoding="utf-8").read()
        _, s_ops = ef.write_spec("O-99997", 2, "audit_x",
                                 dict(hd, loc="scripts/x.sh"), "note", "k")
        assert "check_all 全谱" not in open(s_ops, encoding="utf-8").read()

        # ── 案4 撞号守卫：他票占号→False 零签字不毁他票；归属=己→True ──
        ef.sq_exec = lambda sql, args=(): None
        ef.sq = lambda sql, args=(): [["/other/ticket/spec.md"]]
        calls["sign"].clear(); calls["ops"].clear()
        hd1 = dict(hd, loc="internal/x.go")
        _, spec_abs = ef.write_spec("O-70999", 9, "audit_x", hd1, "n", "k")
        assert ef.file_ticket("O-70999", 9, "audit_x", hd1, "n", "k") is False
        assert not calls["sign"], "撞号必须弃立且零签字"
        ef.sq = lambda sql, args=(): [[spec_abs]]
        assert ef.file_ticket("O-70999", 9, "audit_x", hd1, "n", "k") is True
        assert calls["sign"] and calls["sign"][-1][0] == "O-70999"

        # ── 案4b intake_freeze：冻结=直派零写零签并返 frozen（O-68300件A闸）──
        sqexec_calls = []
        ef.sq_exec = lambda sql, args=(): sqexec_calls.append((sql, args))
        calls["sign"].clear(); calls["ops"].clear()
        ef.intake_frozen = lambda: True
        assert ef.file_ticket("O-70998", 10, "audit_x", hd1, "n", "k") == "frozen"
        assert not sqexec_calls and not calls["sign"] and not calls["ops"]
        ef.intake_frozen = lambda: False

        # ── 案5 超时面：closure_check GRACE_H——deployed+宽限过+源升件
        #    仍 pending→打回；宽限内→跳过 ──
        def closure_env(dep_epoch):
            jd = dep_epoch / 86400 + 2440587.5
            ef.sq = lambda sql, args=(): [[str(jd)]] if "transitions" in sql else []
            ef.psql = lambda sql, timeout=30: (
                ["O-70001|立案环/机器立案 P1 升件#500 dedup=k|f spec=x"]
                if "机器立案 P1" in sql else
                ["500"] if "ops_esc_pending" in sql else [])
            ef.psql_exec = lambda sql, timeout=30: (
                "0" if "count(*)" in sql else "1")
            ef.ticket_states = lambda: {"O-70001": "deployed"}
        calls["ops"].clear()
        closure_env(time.time() - 13 * 3600)  # 13h > GRACE_H(12h)
        assert ef.closure_check() == 1
        assert any(c[1] == "升件" and "O-70001" in c[2] for c in calls["ops"])
        calls["ops"].clear()
        closure_env(time.time() - 3600)  # 1h < GRACE_H → 宽限内不打回
        assert ef.closure_check() == 0

        # ── 案6 补签三重保险：dispatched+无签→补；态推进/已签→跳 ──
        calls["sign"].clear(); calls["ops"].clear()
        ef.sq = lambda sql, args=(): []  # transitions 无立案环签
        led2 = {"k": {"ticket": "O-70002", "kind": "filed", "age_h": 1.0},
                "k2": {"ticket": "O-70003", "kind": "filed", "age_h": 1.0},
                "k3": {"ticket": "O-70004", "kind": "queued", "age_h": 5.0}}
        states2 = {"O-70002": "dispatched", "O-70003": "building"}
        assert ef.repair_unsigned(led2, states2) == 1
        assert [s[0] for s in calls["sign"]] == ["O-70002"]
        assert any("补签" in c[3] for c in calls["ops"])
        # 已签→不重签
        calls["sign"].clear()
        ef.sq = lambda sql, args=(): [["1"]]
        assert ef.repair_unsigned(led2, states2) == 0 and not calls["sign"]

        print("esc_auto_file_test: PASS")
    finally:
        ef.PROMPTS_DIR = old_prompts
        ef.seat_ticket_sign, ef.ops_event_insert, ef.seat_send = old_sign, old_ops, old_send
        ef.intake_frozen = old_intake
        for k, v in saved.items():
            setattr(ef, k, v)
        shutil.rmtree(tmp, ignore_errors=True)


if __name__ == "__main__":
    main()

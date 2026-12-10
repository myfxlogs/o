package ledger

// transit_evidence_arbitrate_o100000_test.go —— O-100000 仲裁原子性+
// 超龄触发可达性验收锚：
//   ①fault-injection——仲裁事务中 owner 侧 UPDATE 强制抛错，断言
//     holder 释放/owner 收证/audit 行全批回滚零半账；
//   ②超龄 stuck+零 eligible+无新 bill 扫描窗（oldest.IsZero/
//     items==0 双早退形）仲裁仍可达——72h 界只管新凭据参赛不管
//     旧 frozen 锁证归位。

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// TestTransitArbitrateAtomicRollback O-100000 验收③①：仲裁落账单
// 事务——owner UPDATE 注入失败后 holder 证据/settled、owner 空证、
// locked_yield 审计行三面全回滚（autocommit 链式半账形态不存在）。
func TestTransitArbitrateAtomicRollback(t *testing.T) {
	ctx, r := setup(t)
	amt := 449.99999999758086

	// iC=closed 锁证持方（initiated 30h 前——bX 时点出其 24h 窗外，
	// rightful 候选只剩 iS）；持己证 bOwn+bX 误占，释 bX 后 bOwn
	// 覆盖闸仍达标可让渡。
	iC := tvIntent(t, ctx, r, 920001, "earn_deposit", amt, "okx:funding", "okx:earn",
		time.Now().Add(-30*time.Hour), "closed")
	// iS=eligible stuck 饿死方（initiated 1h 前——窗内 eligible，
	// 空证据+settled 缺口=starved）。
	iS := tvIntent(t, ctx, r, 920002, "earn_deposit", amt, "okx:funding", "okx:earn",
		time.Now().Add(-1*time.Hour), "stuck")

	bOwn := tvBill(t, ctx, r, "arb-o100000-own", time.Now().Add(-30*time.Hour+time.Minute), "75", -449.99999999)
	bX := tvBill(t, ctx, r, "arb-o100000-x", time.Now().Add(-1*time.Hour+time.Minute), "75", -449.99999999)

	tvSetEv(t, ctx, r, iC, []int64{bOwn, bX}, []int64{bOwn, bX}, 449.99999999, 449.99999999, "closed")
	tvSetEv(t, ctx, r, iS, nil, nil, 0, 0, "stuck")

	// 故障注入：owner（iS）UPDATE 强制抛错——dirty 序 iC<iS，iC 的
	// 释放写+审计行已在事务内先落，iS 写败=整批回滚判据。
	if _, err := r.pool.Exec(ctx, `CREATE OR REPLACE FUNCTION arb_atomic_fail() RETURNS trigger AS $f$
		BEGIN RAISE EXCEPTION 'arb atomic injected failure'; END; $f$ LANGUAGE plpgsql`); err != nil {
		t.Fatal("注入函数建败:", err)
	}
	if _, err := r.pool.Exec(ctx, `CREATE TRIGGER arb_atomic_fail_trg BEFORE UPDATE ON fin_transit_intent
		FOR EACH ROW WHEN (OLD.id = `+fmt.Sprintf("%d", iS)+`) EXECUTE FUNCTION arb_atomic_fail()`); err != nil {
		t.Fatal("注入触发器建败:", err)
	}
	defer func() {
		r.pool.Exec(context.Background(), `DROP TRIGGER IF EXISTS arb_atomic_fail_trg ON fin_transit_intent`)
		r.pool.Exec(context.Background(), `DROP FUNCTION IF EXISTS arb_atomic_fail()`)
	}()

	tvRun(t, ctx, r)

	// ── 全批回滚断言：iC 证据原样（bX 未释）+iS 仍空+零审计行 ──
	_, _, eC := tvEvidence(t, ctx, r, iC)
	if len(eC.Src) != 2 || len(eC.Dst) != 2 {
		t.Fatalf("回滚后 iC 证据应原样双持（bOwn+bX），得 src=%v dst=%v", eC.Src, eC.Dst)
	}
	sC, dC, _ := tvEvidence(t, ctx, r, iC)
	if sC < 449.9 || dC < 449.9 {
		t.Fatalf("回滚后 iC settled 应原样，得 src=%.4f dst=%.4f", sC, dC)
	}
	_, _, eS := tvEvidence(t, ctx, r, iS)
	if len(eS.Src)+len(eS.Dst) != 0 {
		t.Fatalf("回滚后 iS 应仍空证（owner 未收证半账不存在），得 src=%v dst=%v", eS.Src, eS.Dst)
	}
	var auditN int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE ticket='transit_reattr' AND note LIKE '%"arb":"locked_yield"%'`).Scan(&auditN); err != nil {
		t.Fatalf("审计行读败: %v", err)
	}
	if auditN != 0 {
		t.Fatalf("回滚后 locked_yield 审计行应零（有账无审计半账不存在），得 %d", auditN)
	}

	// ── 阳性对照：拆触发器重跑同夹具——仲裁必须真发生（防「注入
	// 拦了个空转」假绿：若本段归位不发生=夹具本身不触发仲裁）。 ──
	if _, err := r.pool.Exec(ctx,
		`DROP TRIGGER arb_atomic_fail_trg ON fin_transit_intent`); err != nil {
		t.Fatal("对照拆触发器败:", err)
	}
	tvRun(t, ctx, r)
	_, _, eC2 := tvEvidence(t, ctx, r, iC)
	if len(eC2.Src) != 1 || eC2.Src[0] != bOwn {
		t.Fatalf("对照拍 iC 应释 bX 归位留 bOwn，得 src=%v（仲裁未触发=夹具假绿）", eC2.Src)
	}
	_, _, eS2 := tvEvidence(t, ctx, r, iS)
	if len(eS2.Src) != 1 || eS2.Src[0] != bX || len(eS2.Dst) != 1 || eS2.Dst[0] != bX {
		t.Fatalf("对照拍 iS 应收 bX 双侧，得 src=%v dst=%v（仲裁未触发=夹具假绿）", eS2.Src, eS2.Dst)
	}
}

// TestTransitArbitrateOveragedNoEligible O-100000 验收③②：全员超龄
// stuck（>72h）→oldest.IsZero 免扫描+items==0 零 eligible——仲裁尾段
// 仍须可达：frozen 锁证按 rightful-owner 归位超龄 stuck 并结清闭环。
// 72h 界只约束新 bill 参赛，不约束旧 frozen 锁证归位。
func TestTransitArbitrateOveragedNoEligible(t *testing.T) {
	ctx, r := setup(t)
	amt := 449.99999999758086

	// iC=closed 锁证持方（initiated 80h 前）；iOld=超龄 stuck 饿死方
	// （initiated 73h 前>72h 界——openTransitIntents 集内唯一 intent，
	// eligible 集空+oldest 零值双早退形全中）。
	iC := tvIntent(t, ctx, r, 920011, "earn_deposit", amt, "okx:funding", "okx:earn",
		time.Now().Add(-80*time.Hour), "closed")
	iOld := tvIntent(t, ctx, r, 920012, "earn_deposit", amt, "okx:funding", "okx:earn",
		time.Now().Add(-73*time.Hour), "stuck")

	bOwn := tvBill(t, ctx, r, "arb-o100000-oown", time.Now().Add(-80*time.Hour+time.Minute), "75", -449.99999999)
	bX := tvBill(t, ctx, r, "arb-o100000-ox", time.Now().Add(-73*time.Hour+time.Minute), "75", -449.99999999)

	// 错配冻结态：iC 双侧持 bOwn(己)+bX(iOld rightful)；iOld 空证零结。
	tvSetEv(t, ctx, r, iC, []int64{bOwn, bX}, []int64{bOwn, bX}, 449.99999999, 449.99999999, "closed")
	tvSetEv(t, ctx, r, iOld, nil, nil, 0, 0, "stuck")

	tvRun(t, ctx, r)

	// ── 仲裁可达断言：iOld 收 bX 双侧+双侧结清；iC 释 bX 留 bOwn ──
	sOld, dOld, eOld := tvEvidence(t, ctx, r, iOld)
	if len(eOld.Src) != 1 || eOld.Src[0] != bX || len(eOld.Dst) != 1 || eOld.Dst[0] != bX {
		t.Fatalf("超龄 stuck 饿死 bill %d 应仲裁归位双侧（零 eligible+无扫描窗可达），得 src=%v dst=%v",
			bX, eOld.Src, eOld.Dst)
	}
	if sOld < 449.9 || dOld < 449.9 {
		t.Fatalf("超龄 stuck 双侧应结清 449.99，得 src=%.4f dst=%.4f", sOld, dOld)
	}
	_, _, eC := tvEvidence(t, ctx, r, iC)
	if len(eC.Src) != 1 || eC.Src[0] != bOwn || len(eC.Dst) != 1 || eC.Dst[0] != bOwn {
		t.Fatalf("iC 应释 bX 归位留己证 bOwn，得 src=%v dst=%v", eC.Src, eC.Dst)
	}
	var auditN int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE ticket='transit_reattr' AND note LIKE '%"arb":"locked_yield"%'`).Scan(&auditN); err != nil {
		t.Fatalf("审计行读败: %v", err)
	}
	if auditN < 2 {
		t.Fatalf("仲裁重写应落 ≥2 条 locked_yield 审计行（iC 释放+iOld 收证），得 %d", auditN)
	}

	// ── 端到端闭环：settled 双侧齐→closeTransitIntents 翻 closed ──
	r.closeTransitIntents(ctx, 0.01)
	var st string
	if err := r.pool.QueryRow(ctx,
		`SELECT state FROM fin_transit_intent WHERE id=$1`, iOld).Scan(&st); err != nil {
		t.Fatalf("intent#%d 态读败: %v", iOld, err)
	}
	if st != "closed" {
		t.Fatalf("超龄 stuck 仲裁归位+双侧结清后应闭环 closed，得 %s", st)
	}
}

package ledger

// transit_evidence_match_test.go —— O-71140 两阶段全局匹配验收锚：
// ①#49/#61 精确复刻——旧 stuck intent 不得抢新 intent 同额 type75
//   精确凭据（生产实证错配根修）；
// ②并发同向同 type——部分额只在无更精确候选时分配，旧 intent 阶段
//   二不得抢新 intent 阶段一精确凭据；
// ③funding 直购 same-bill 双证语义不回归；
// ④错配重归因自愈+ops_event transit_reattr 审计锚。

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// tvIntent 直插 fin_transit_intent（跳过登记径——凭据匹配面只吃
// intent 行+bills，不依赖 fin_risk_decision/fin_account）。
func tvIntent(t *testing.T, ctx context.Context, r *Runner,
	decisionID int64, op string, amt float64, src, dst string,
	initiatedAt time.Time, state string) int64 {
	t.Helper()
	var id int64
	err := r.pool.QueryRow(ctx, `INSERT INTO fin_transit_intent
		(decision_id,op,venue,ccy,amt,src_acct,dst_acct,initiated_at,deadline,state)
		VALUES($1,$2,'okx','USDT',$3,$4,$5,$6,$7,$8) RETURNING id`,
		decisionID, op, amt, src, dst, initiatedAt,
		initiatedAt.Add(15*time.Minute), state).Scan(&id)
	if err != nil {
		t.Fatalf("intent 写败: %v", err)
	}
	return id
}

// tvBill 直插 fin_venue_bill（ASSET/USDT 族——type75/76/130/131 凭据面）。
func tvBill(t *testing.T, ctx context.Context, r *Runner,
	billID string, ts time.Time, typ string, balChg float64) int64 {
	t.Helper()
	var id int64
	err := r.pool.QueryRow(ctx, `INSERT INTO fin_venue_bill
		(bill_id,ts,inst_id,inst_type,ccy,type,sub_type,bal_chg,fee,pnl,raw)
		VALUES($1,$2,'','ASSET','USDT',$3,'',$4,0,0,'{}'::jsonb) RETURNING id`,
		billID, ts, typ, balChg).Scan(&id)
	if err != nil {
		t.Fatalf("bill 写败 %s: %v", billID, err)
	}
	return id
}

// tvRun 跑一拍凭据结清（openTransitIntents 重载+tolerance 同产线 0.01）。
func tvRun(t *testing.T, ctx context.Context, r *Runner) {
	t.Helper()
	intents := r.openTransitIntents(ctx)
	r.settleTransitVenueEvidence(ctx, intents, 0.01)
}

// tvEvidence 读 intent 证据+结清额。
func tvEvidence(t *testing.T, ctx context.Context, r *Runner, id int64) (
	srcSet, dstSet float64, ev transitEvidenceSet) {
	t.Helper()
	var raw []byte
	if err := r.pool.QueryRow(ctx,
		`SELECT src_settled,dst_settled,evidence FROM fin_transit_intent WHERE id=$1`,
		id).Scan(&srcSet, &dstSet, &raw); err != nil {
		t.Fatalf("intent#%d 读败: %v", id, err)
	}
	if err := json.Unmarshal(raw, &ev); err != nil {
		t.Fatalf("intent#%d evidence 解败: %v", id, err)
	}
	return
}

// TestTransitEvidenceExactMatch49_61 O-71140 spec④-1 精确复刻：
// 生产实证 #49（stuck,amt=118.61,12-08 07:39）被 #35（更老 stuck,
// amt=449.99）FIFO 吞掉其 type75 -118.61；#49 转而吞 #61
// （12-09 07:28,amt=54.92）的 type75 -54.92；#61 dst_settled=0。
// 新径全局两阶段：各 intent 精确 bill 各归其主，旧 intent 不得抢。
func TestTransitEvidenceExactMatch49_61(t *testing.T) {
	ctx, r := setup(t)
	base := time.Now().Add(-26 * time.Hour).Truncate(time.Second)

	// #35 复刻：funding→earn same 账 amt=449.99（最老 stuck——旧径
	// FIFO 罪魁，窗内含后两 intent 全部 bill）。
	i35 := tvIntent(t, ctx, r, 900001, "earn_deposit", 449.99999999758086,
		"okx:funding", "okx:earn", base, "stuck")
	// #49 复刻：trading→earn amt=118.61（stuck）。
	i49 := tvIntent(t, ctx, r, 900002, "earn_deposit", 118.61075054297976,
		"okx:trading", "okx:earn", base.Add(20*time.Hour), "stuck")
	// #61 复刻：trading→earn amt=54.92（partial——钱已到终户 dst 未结）。
	i61 := tvIntent(t, ctx, r, 900003, "earn_deposit", 54.91871434728341,
		"okx:trading", "okx:earn", base.Add(23*time.Hour+50*time.Minute), "partial")

	// 各 intent 真实 venue 凭据对（type75 dst 负额 + type130 src 正额；
	// #35 funding→earn same=type75 一账双证）。
	b35 := tvBill(t, ctx, r, "t49-35-75", base.Add(time.Second), "75", -449.99999999)
	b49s := tvBill(t, ctx, r, "t49-49-130", base.Add(20*time.Hour+time.Second), "130", 118.61075054)
	b49d := tvBill(t, ctx, r, "t49-49-75", base.Add(20*time.Hour+time.Second), "75", -118.61075054)
	b61s := tvBill(t, ctx, r, "t49-61-130", base.Add(23*time.Hour+50*time.Minute+time.Second), "130", 54.91871434)
	b61d := tvBill(t, ctx, r, "t49-61-75", base.Add(23*time.Hour+50*time.Minute+time.Second), "75", -54.91871434)

	tvRun(t, ctx, r)

	s35, d35, e35 := tvEvidence(t, ctx, r, i35)
	if len(e35.Src) != 1 || e35.Src[0] != b35 || len(e35.Dst) != 1 || e35.Dst[0] != b35 {
		t.Fatalf("#35 same 双证应=[%d] 两侧同 bill，得 src=%v dst=%v", b35, e35.Src, e35.Dst)
	}
	if s35 < 449.9 || d35 < 449.9 {
		t.Fatalf("#35 双侧应结清 449.99，得 src=%.4f dst=%.4f", s35, d35)
	}

	s49, d49, e49 := tvEvidence(t, ctx, r, i49)
	if len(e49.Dst) != 1 || e49.Dst[0] != b49d {
		t.Fatalf("#49 dst 应归己 bill %d（type75 -118.61），得 %v——旧 intent 抢证未根修", b49d, e49.Dst)
	}
	if len(e49.Src) != 1 || e49.Src[0] != b49s {
		t.Fatalf("#49 src 应归己 bill %d（type130 +118.61），得 %v", b49s, e49.Src)
	}
	if d49 < 118.6 || s49 < 118.6 {
		t.Fatalf("#49 双侧应结清 118.61，得 src=%.4f dst=%.4f", s49, d49)
	}

	s61, d61, e61 := tvEvidence(t, ctx, r, i61)
	if len(e61.Dst) != 1 || e61.Dst[0] != b61d {
		t.Fatalf("#61 dst 应归己 bill %d（type75 -54.92）——旧 #49 不得抢新 intent 精确凭据，得 %v", b61d, e61.Dst)
	}
	if len(e61.Src) != 1 || e61.Src[0] != b61s {
		t.Fatalf("#61 src 应归己 bill %d，得 %v", b61s, e61.Src)
	}
	if d61 < 54.9 || s61 < 54.9 {
		t.Fatalf("#61 双侧应结清 54.92，得 src=%.4f dst=%.4f", s61, d61)
	}

	// 跨 intent 复用硬约束：任一 bill id 至多属一家。
	seen := map[int64]int64{}
	for _, e := range []struct {
		iid int64
		ev  transitEvidenceSet
	}{{i35, e35}, {i49, e49}, {i61, e61}} {
		for _, id := range append(append([]int64{}, e.ev.Src...), e.ev.Dst...) {
			if prev, dup := seen[id]; dup && prev != e.iid {
				t.Fatalf("bill %d 跨 intent 复用：%d 与 %d", id, prev, e.iid)
			}
			seen[id] = e.iid
		}
	}
}

// TestTransitEvidencePartialOnlyWithoutExact spec④-2：并发同向同
// type intent——C（最老）无精确 bill 走阶段二部分额；A/B 各有精确
// bill 阶段一锁定，C 阶段二不得抢（used 硬约束），也不得因 C 更老
// 让 A/B 让位。
func TestTransitEvidencePartialOnlyWithoutExact(t *testing.T) {
	ctx, r := setup(t)
	base := time.Now().Add(-3 * time.Hour).Truncate(time.Second)

	// C 最老 amt=100——无 -100 bill，只有 -55/-45 两张部分额。
	iC := tvIntent(t, ctx, r, 900011, "earn_deposit", 100,
		"okx:trading", "okx:earn", base, "open")
	// A 次老 amt=100——有精确 -100 bill。
	iA := tvIntent(t, ctx, r, 900012, "earn_deposit", 100,
		"okx:trading", "okx:earn", base.Add(30*time.Minute), "open")
	// B 最新 amt=60——有精确 -60 bill。
	iB := tvIntent(t, ctx, r, 900013, "earn_deposit", 60,
		"okx:trading", "okx:earn", base.Add(time.Hour), "open")

	// 部分额 bills（C 的真实拆分凭据——ts 在 C 窗内）。
	bC1 := tvBill(t, ctx, r, "t49-c1", base.Add(10*time.Minute), "75", -55)
	bC2 := tvBill(t, ctx, r, "t49-c2", base.Add(12*time.Minute), "75", -45)
	// A/B 精确 bills + src 侧 type130 对（dst 断言面，src 同型补全）。
	bA := tvBill(t, ctx, r, "t49-a", base.Add(31*time.Minute), "75", -100)
	bB := tvBill(t, ctx, r, "t49-b", base.Add(61*time.Minute), "75", -60)
	tvBill(t, ctx, r, "t49-as", base.Add(31*time.Minute), "130", 100)
	tvBill(t, ctx, r, "t49-bs", base.Add(61*time.Minute), "130", 60)

	tvRun(t, ctx, r)

	// C：阶段二部分额——dst 应=[bC1,bC2] 合 100；不得含 A/B 精确 bill。
	_, dC, eC := tvEvidence(t, ctx, r, iC)
	if !containsI64(eC.Dst, bC1) || !containsI64(eC.Dst, bC2) {
		t.Fatalf("C dst 应部分额归己 bills %d+%d，得 %v", bC1, bC2, eC.Dst)
	}
	if containsI64(eC.Dst, bA) || containsI64(eC.Dst, bB) {
		t.Fatalf("C 阶段二抢了更精确候选的 bill：dst=%v", eC.Dst)
	}
	if dC < 99.9 {
		t.Fatalf("C dst 应结清 100（55+45），得 %.4f", dC)
	}

	// A：阶段一精确——dst=[bA]，不被更老 C 阶段二截胡。
	_, dA, eA := tvEvidence(t, ctx, r, iA)
	if len(eA.Dst) != 1 || eA.Dst[0] != bA {
		t.Fatalf("A dst 应精确归己 bill %d（C 更老不得抢），得 %v", bA, eA.Dst)
	}
	if dA < 99.9 {
		t.Fatalf("A dst 应结清 100，得 %.4f", dA)
	}

	// B：同上精确归己。
	_, dB, eB := tvEvidence(t, ctx, r, iB)
	if len(eB.Dst) != 1 || eB.Dst[0] != bB {
		t.Fatalf("B dst 应精确归己 bill %d，得 %v", bB, eB.Dst)
	}
	if dB < 59.9 {
		t.Fatalf("B dst 应结清 60，得 %.4f", dB)
	}
}

// TestTransitEvidenceSameBillDualSide spec④-3：funding→earn 申购
// same=true——type75 一账同证 src/dst 两侧（evidence 两侧同 bill id，
// 旧语义不回归）。
func TestTransitEvidenceSameBillDualSide(t *testing.T) {
	ctx, r := setup(t)
	base := time.Now().Add(-2 * time.Hour).Truncate(time.Second)

	iF := tvIntent(t, ctx, r, 900021, "earn_deposit", 300,
		"okx:funding", "okx:earn", base, "open")
	bF := tvBill(t, ctx, r, "t49-f75", base.Add(time.Second), "75", -300)

	tvRun(t, ctx, r)

	sF, dF, eF := tvEvidence(t, ctx, r, iF)
	if len(eF.Src) != 1 || eF.Src[0] != bF {
		t.Fatalf("same intent src 应含 type75 bill %d，得 %v", bF, eF.Src)
	}
	if len(eF.Dst) != 1 || eF.Dst[0] != bF {
		t.Fatalf("same intent dst 应含同一 type75 bill %d（双证不回归），得 %v", bF, eF.Dst)
	}
	if sF < 299.9 || dF < 299.9 {
		t.Fatalf("same intent 双侧应结清 300，得 src=%.4f dst=%.4f", sF, dF)
	}
}

// TestTransitEvidenceReattrAudit spec④-4+③：错配重归因自愈——
// 预置 #49 形态错证据（dst 挂新 intent 的 bill），重跑后纠正归己
// 凭据+ops_event transit_reattr 审计行落账（old→new 全字段）。
func TestTransitEvidenceReattrAudit(t *testing.T) {
	ctx, r := setup(t)
	base := time.Now().Add(-25 * time.Hour).Truncate(time.Second)

	// 新 intent（#61 复刻）——它的 bill 先被旧 intent 错挂。
	iNew := tvIntent(t, ctx, r, 900031, "earn_deposit", 54.91871434728341,
		"okx:trading", "okx:earn", base.Add(23*time.Hour), "partial")
	// 旧 intent（#49 复刻）——dst 错证据=新 intent 的 bill id。
	iOld := tvIntent(t, ctx, r, 900032, "earn_deposit", 118.61075054297976,
		"okx:trading", "okx:earn", base, "stuck")

	bOldS := tvBill(t, ctx, r, "t49-ra-old130", base.Add(time.Second), "130", 118.61075054)
	bOldD := tvBill(t, ctx, r, "t49-ra-old75", base.Add(time.Second), "75", -118.61075054)
	bNewS := tvBill(t, ctx, r, "t49-ra-new130", base.Add(23*time.Hour+time.Second), "130", 54.91871434)
	bNewD := tvBill(t, ctx, r, "t49-ra-new75", base.Add(23*time.Hour+time.Second), "75", -54.91871434)

	// 预置错配：旧 intent dst 挂新 bill（#49 实证形——dst_settled=54.92）。
	if _, err := r.pool.Exec(ctx, `UPDATE fin_transit_intent
		SET dst_settled=54.91871434, evidence=$2::jsonb
		WHERE id=$1`, iOld,
		fmt.Sprintf(`{"src":[],"dst":[%d]}`, bNewD)); err != nil {
		t.Fatalf("错证据预置写败: %v", err)
	}

	tvRun(t, ctx, r)

	// 旧 intent：dst 归己 -118.61 bill，错挂 bill 释出。
	_, dOld, eOld := tvEvidence(t, ctx, r, iOld)
	if len(eOld.Dst) != 1 || eOld.Dst[0] != bOldD {
		t.Fatalf("旧 intent dst 应重归因归己 bill %d，得 %v", bOldD, eOld.Dst)
	}
	if dOld < 118.6 {
		t.Fatalf("旧 intent dst 应结清 118.61，得 %.4f", dOld)
	}
	// 新 intent：dst 归己 -54.92 bill。
	_, dNew, eNew := tvEvidence(t, ctx, r, iNew)
	if len(eNew.Dst) != 1 || eNew.Dst[0] != bNewD {
		t.Fatalf("新 intent dst 应归己 bill %d（被抢凭据归还），得 %v", bNewD, eNew.Dst)
	}
	if dNew < 54.9 {
		t.Fatalf("新 intent dst 应结清 54.92，得 %.4f", dNew)
	}
	_ = bOldS
	_ = bNewS

	// 审计锚：旧 intent 重归因行（dst 换手）+新 intent 首归因不审。
	var auditOld, auditNew int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE ticket='transit_reattr' AND note LIKE '%"intent":'||$1||',%'`,
		fmt.Sprint(iOld)).Scan(&auditOld); err != nil {
		t.Fatalf("审计行读败: %v", err)
	}
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE ticket='transit_reattr' AND note LIKE '%"intent":'||$1||',%'`,
		fmt.Sprint(iNew)).Scan(&auditNew); err != nil {
		t.Fatalf("审计行读败: %v", err)
	}
	if auditOld != 1 {
		t.Fatalf("旧 intent 重归因应落 1 行 transit_reattr 审计，得 %d", auditOld)
	}
	if auditNew != 0 {
		t.Fatalf("新 intent 首归因非错配不应审计，得 %d 行", auditNew)
	}
	// 审计行载 old→new 换手证据。
	var note string
	if err := r.pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE ticket='transit_reattr' AND note LIKE '%"intent":'||$1||',%' LIMIT 1`,
		fmt.Sprint(iOld)).Scan(&note); err != nil {
		t.Fatalf("审计行内容读败: %v", err)
	}
	var payload struct {
		Old struct {
			Dst []int64 `json:"dst"`
		} `json:"old"`
		New struct {
			Dst []int64 `json:"dst"`
		} `json:"new"`
	}
	if err := json.Unmarshal([]byte(note[3:]), &payload); err != nil {
		t.Fatalf("审计行 note 解败 %q: %v", note, err)
	}
	if len(payload.Old.Dst) != 1 || payload.Old.Dst[0] != bNewD {
		t.Fatalf("审计 old.dst 应载错挂 bill %d，得 %v", bNewD, payload.Old.Dst)
	}
	if len(payload.New.Dst) != 1 || payload.New.Dst[0] != bOldD {
		t.Fatalf("审计 new.dst 应载归正 bill %d，得 %v", bOldD, payload.New.Dst)
	}
}

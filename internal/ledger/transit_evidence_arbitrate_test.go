package ledger

// transit_evidence_arbitrate_test.go —— O-99997 锁证仲裁回归夹具：
// 生产实证 #31/#33/#35/#41/#46 五 intent+五 type75 同额 bill 真实
// 序列复刻——closed intent 冻结互抢致 #35/#41 evidence 空集饿死
// （bill 23348293 属 #33 被 #31 锁、23354929/23365785 属 #35/#41
// 被 #33 锁）。断言：rightful-owner 归位+#35/#41 闭环+closed 侧
// settled 不破+transit_reattr 审计行落账。

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

// tvSetEv 直置 intent 证据+结清额+态（复刻生产错配冻结态——tvIntent
// 只插骨架，错配证据需手工铺）。
func tvSetEv(t *testing.T, ctx context.Context, r *Runner, id int64,
	src, dst []int64, srcSettled, dstSettled float64, state string) {
	t.Helper()
	blob, _ := json.Marshal(transitEvidenceSet{Src: src, Dst: dst})
	if _, err := r.pool.Exec(ctx, `UPDATE fin_transit_intent
		SET evidence=$2,src_settled=$3,dst_settled=$4,state=$5 WHERE id=$1`,
		id, blob, srcSettled, dstSettled, state); err != nil {
		t.Fatalf("intent#%d 证据铺设败: %v", id, err)
	}
}

// TestTransitArbitrateLockedFrozen O-99997 真实序列回归：五笔 type75
// -449.99 bill 与五 intent 一一对应（rightful-owner=发起时序最新），
// 但 closed #31/#33 冻结证据互抢错配——仲裁让渡后各归其主。
func TestTransitArbitrateLockedFrozen(t *testing.T) {
	ctx, r := setup(t)
	base := time.Now().Add(-30 * time.Hour).Truncate(time.Second)
	amt := 449.99999999758086

	// 生产时序复刻：#31 04:31 / #33 05:14 / #35 05:30 / #41 05:57 /
	// #46 07:11（全部 funding→earn same 账 type75 双证型）。
	i31 := tvIntent(t, ctx, r, 910001, "earn_deposit", amt, "okx:funding", "okx:earn", base, "closed")
	i33 := tvIntent(t, ctx, r, 910002, "earn_deposit", amt, "okx:funding", "okx:earn", base.Add(43*time.Minute), "closed")
	i35 := tvIntent(t, ctx, r, 910003, "earn_deposit", amt, "okx:funding", "okx:earn", base.Add(59*time.Minute), "stuck")
	i41 := tvIntent(t, ctx, r, 910004, "earn_deposit", amt, "okx:funding", "okx:earn", base.Add(86*time.Minute), "stuck")
	i46 := tvIntent(t, ctx, r, 910005, "earn_deposit", amt, "okx:funding", "okx:earn", base.Add(160*time.Minute), "closed")

	// 五笔 type75 凭据（bill.ts≈intent 发起后数秒——rightful 各主）。
	b31 := tvBill(t, ctx, r, "arb-o99997-31", base.Add(2*time.Second), "75", -449.99999999)
	b33 := tvBill(t, ctx, r, "arb-o99997-33", base.Add(43*time.Minute+2*time.Second), "75", -449.99999999)
	b35 := tvBill(t, ctx, r, "arb-o99997-35", base.Add(59*time.Minute+2*time.Second), "75", -449.99999999)
	b41 := tvBill(t, ctx, r, "arb-o99997-41", base.Add(86*time.Minute+2*time.Second), "75", -449.99999999)
	b46 := tvBill(t, ctx, r, "arb-o99997-46", base.Add(160*time.Minute+2*time.Second), "75", -449.99999999)

	// 生产错配冻结态复刻：
	// #31 dst 误持 #33 bill(b33)；#33 src/dst 误持 #35(b35)+#41(b41)
	// bill 且自身 rightful b33 无证；#35/#41 空证据（#35 dst_settled
	// 残迹 449.99=conservation 侧结清、src 419.43 部分）；#46 自证正确。
	tvSetEv(t, ctx, r, i31, []int64{b31}, []int64{b33, b31}, 449.99999999, 449.99999999, "closed")
	tvSetEv(t, ctx, r, i33, []int64{b35}, []int64{b41, b35}, 449.99999999, 449.99999999, "closed")
	tvSetEv(t, ctx, r, i35, nil, nil, 419.42640532, 449.99999999, "stuck")
	tvSetEv(t, ctx, r, i41, nil, nil, 0, 0, "stuck")
	tvSetEv(t, ctx, r, i46, []int64{b46}, []int64{b46}, 449.99999999, 449.99999999, "closed")

	tvRun(t, ctx, r) // openTransitIntents 重载+settle（含仲裁尾段）

	// ── rightful-owner 归位断言 ──
	s31, d31, e31 := tvEvidence(t, ctx, r, i31)
	if len(e31.Src) != 1 || e31.Src[0] != b31 || len(e31.Dst) != 1 || e31.Dst[0] != b31 {
		t.Fatalf("#31 应只持己 bill %d 双侧（b33 让渡 #33），得 src=%v dst=%v", b31, e31.Src, e31.Dst)
	}
	if s31 < 449.9 || d31 < 449.9 {
		t.Fatalf("#31 closed 侧 settled 不破，得 src=%.4f dst=%.4f", s31, d31)
	}
	s33, d33, e33 := tvEvidence(t, ctx, r, i33)
	if len(e33.Src) != 1 || e33.Src[0] != b33 || len(e33.Dst) != 1 || e33.Dst[0] != b33 {
		t.Fatalf("#33 应归位 rightful bill %d 双侧（收 b33 释 b35/b41），得 src=%v dst=%v", b33, e33.Src, e33.Dst)
	}
	if s33 < 449.9 || d33 < 449.9 {
		t.Fatalf("#33 closed 侧 settled 不破，得 src=%.4f dst=%.4f", s33, d33)
	}
	s35, d35, e35 := tvEvidence(t, ctx, r, i35)
	if len(e35.Src) != 1 || e35.Src[0] != b35 || len(e35.Dst) != 1 || e35.Dst[0] != b35 {
		t.Fatalf("#35 饿死 bill %d 应仲裁归位双侧，得 src=%v dst=%v", b35, e35.Src, e35.Dst)
	}
	if s35 < 449.9 || d35 < 449.9 {
		t.Fatalf("#35 双侧应结清 449.99（src 419.43 残迹+venue 449.99 回冲），得 src=%.4f dst=%.4f", s35, d35)
	}
	s41, d41, e41 := tvEvidence(t, ctx, r, i41)
	if len(e41.Src) != 1 || e41.Src[0] != b41 || len(e41.Dst) != 1 || e41.Dst[0] != b41 {
		t.Fatalf("#41 饿死 bill %d 应仲裁归位双侧，得 src=%v dst=%v", b41, e41.Src, e41.Dst)
	}
	if s41 < 449.9 || d41 < 449.9 {
		t.Fatalf("#41 双侧应结清 449.99，得 src=%.4f dst=%.4f", s41, d41)
	}
	_, _, e46 := tvEvidence(t, ctx, r, i46)
	if len(e46.Src) != 1 || e46.Src[0] != b46 || len(e46.Dst) != 1 || e46.Dst[0] != b46 {
		t.Fatalf("#46 自证正确不应被仲裁改动，得 src=%v dst=%v", e46.Src, e46.Dst)
	}

	// ── 审计锚：四 intent 重写各落 transit_reattr（#46 未动不审）──
	var auditN int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE ticket='transit_reattr' AND note LIKE '%"arb":"locked_yield"%'
		AND note LIKE '%"intent":%'`).Scan(&auditN); err != nil {
		t.Fatalf("审计行读败: %v", err)
	}
	if auditN < 4 {
		t.Fatalf("仲裁重写应落 ≥4 条 locked_yield 审计行（#31/#33/#35/#41），得 %d", auditN)
	}

	// ── 闭环：closeTransitIntents 双侧齐→#35/#41 翻 closed ──
	r.closeTransitIntents(ctx, 0.01)
	for _, id := range []int64{i35, i41} {
		var st string
		if err := r.pool.QueryRow(ctx,
			`SELECT state FROM fin_transit_intent WHERE id=$1`, id).Scan(&st); err != nil {
			t.Fatalf("intent#%d 态读败: %v", id, err)
		}
		if st != "closed" {
			t.Fatalf("intent#%d 仲裁归位+双侧结清后应闭环 closed，得 %s", id, st)
		}
	}
}

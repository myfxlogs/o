package lifecycle

// audit_1209_drillfeed_test.go —— 审计RED②（2026-12-09 生命周期域）：
// drill fail 凭据=单向门——drillFeedCandidates 以「窗内任何 drill 行」
// 滤重钻,窗锚 entered_at-2d 永不滑动:fail 凭据一落=本 probe 终身不重
// 钻。drillfeed.go 注释钦定「病灶修复后凭据面自解」实现零机制——
// 唯一隐式径（probe 退役→重提案→新行重钻）被 O-39955 signalAlive
// 豁免击穿:信号存续=永不退役=永不重钻=终态黑洞。
//
// 产线实证（2026-12-08 运行中）：fin_strategy #288755 OKB-USDT-SWAP /
// #288659 SATS-USDT-SWAP 入 probe 22h+ 零凭据——death_gradient 市态
// 闸拒走 err 机械败径零凭据落账(drill.go:212 vs matrix_exec.go:122
// 同语义两治=矩阵径照落 fail 凭据日刷自愈,策略级径无限 30min 重试)，
// 每 30min 空跑一轮至今。凭据无刷新的单向门是 drill.go:212 不得不
// 选「无限重试」次劣解的结构性根因——矩阵格凭据日拍重跑恒刷新故
// 落 fail 无害,策略级凭据落 fail 即终局,两径只能靠拒绝落账规避。
//
// 正确语义：fail=时点判词非终局判词（death_gradient 等市态拒愈后
// 可翻)——probe 仅有陈旧 fail 凭据时必须重回重钻候选（自解径实体化)。
// 本锚构造无歧义陈旧 fail(2 天前,任何合理刷新界下皆陈),断言候选
// 在册。修复=单向门开口(fail 行带龄界/滑动窗/谓词收窄 pass-only
// 等任一等价机制),本测试修后自然 GREEN。

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func seedProbeWithDrill(t *testing.T, ctx context.Context, pool *pgxpool.Pool,
	inst, verdict string, drillAge string) int64 {
	t.Helper()
	var sid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,direction,venue,entered_at)
		VALUES($1,'funding-hedge','probe',50,'short_perp_long_spot','okx',now()-interval '3 days')
		RETURNING id`, inst).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_exec_drill(strategy_ref,inst_id,verdict,rules_version,detail,ts)
		VALUES($1,$2,$3,'test','审计夹具',now()-$4::interval)`, sid, inst, verdict, drillAge); err != nil {
		t.Fatal(err)
	}
	return sid
}

func drillCandHas(ctx context.Context, pool *pgxpool.Pool, ref int64) bool {
	jobs, err := drillFeedCandidates(ctx, pool)
	if err != nil {
		return false
	}
	for _, j := range jobs {
		if j.ref == ref {
			return true
		}
	}
	return false
}

func auditRedGate1209drill(t *testing.T) {
	t.Helper()
	if os.Getenv("AUDIT_RED") != "1" {
		t.Skip("audit RED 锚——修复期显跑: AUDIT_RED=1")
	}
}

func TestAuditDrillFailOneWayDoor(t *testing.T) {
	auditRedGate1209drill(t)
	ctx, pool, _ := setup(t)
	for _, q := range []string{"DELETE FROM fin_exec_drill", "DELETE FROM fin_strategy"} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	// 陈旧 fail(2 天前——矩阵日刷 cadence 对照下无歧义陈旧)=病灶愈后
	// 无重验径实证形；probe 龄 3d(entered_at 窗锚全覆盖,fail 恒在窗内)。
	stale := seedProbeWithDrill(t, ctx, pool, "ODF-USDT-SWAP", "fail", "2 days")
	if !drillCandHas(ctx, pool, stale) {
		t.Fatalf("陈旧 fail(2d)凭据的 probe 应重回重钻候选（单向门开口=凭据面自解唯一机制）——实不在册=终身黑洞（signalAlive 存续下退役径亦闭）")
	}
}

// 对照锚：pass 凭据在窗=不重钻（凭据有效语义不毁——修复不得放开成
// 凡有行皆重钻的全刷形）。
func TestAuditDrillPassNotRedrilled(t *testing.T) {
	ctx, pool, _ := setup(t)
	for _, q := range []string{"DELETE FROM fin_exec_drill", "DELETE FROM fin_strategy"} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	pass := seedProbeWithDrill(t, ctx, pool, "ODP-USDT-SWAP", "pass", "2 days")
	if drillCandHas(ctx, pool, pass) {
		t.Fatalf("pass 凭据在窗不应重钻（产能不空耗）")
	}
	// 零凭据 probe=在册候选（现行正确语义锚——修复不破基例）。
	var sid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,direction,venue,entered_at)
		VALUES('ODZ-USDT-SWAP','funding-hedge','probe',50,'short_perp_long_spot','okx',now())
		RETURNING id`).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	if !drillCandHas(ctx, pool, sid) {
		t.Fatalf("零凭据 probe 应在重钻候选（基例）")
	}
}

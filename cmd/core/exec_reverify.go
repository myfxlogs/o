package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"o/internal/portfolio/lifecycle"
)

// exec_reverify.go —— O-99830 下单前重验（执行层边界——lifecycle 判词链
// 到 venue 下单间存在窗口，dir_perp_mom FOMC 窗案实证：eval 指纹闸复用
// 行使 entryCondition 只见 proposed verdict，提案早已 fin_retired，
// 下单时点状态冒充决策时点状态）。
// 适用域=probe 策略提案活性闸（提案=开仓授权链末检）；live 策略提案
// 退役=晋升后正常生命周期不参判（收租复开径豁免——全活策略
// proposal_ref=retired 实证，误伤=破坏 funding-hedge 复开）；
// **信号年龄闸全 lifecycle 态执行**（CTO 2026-12-10 02:38 裁定①——
// 陈旧方向信号不得借 live 态豁免；fin_opp_eval 无行/无 onset 判据
// 字段自然跳过，funding-hedge 类无 onset 族零误伤）；策略行缺=
// 非 lifecycle 径（simdrill/演习）跳过；读败 fail-closed 拒开
// （钱径不猜）。

// preExecReverify hedgeOpener.Open 顶闸——任一不满足=err 上抛延评
// （lifecycle 事件续试同 open_failed 径）。
func (h hedgeOpener) preExecReverify(ctx context.Context, spec lifecycle.OpenSpec) error {
	// ⓪模板级增量开仓冻结（O-99830 追加验收——等价执行前硬闸）：
	// exec.open_freeze 名单命中 spec.Template=拒开——live/probe 全态
	// 覆盖（冻结语义=模板级增量停新开，非单策略态判据）；Open 仅 open
	// 径，平仓不受影响。**名单形=逗号分隔字符串**（CTO 2026-12-10
	// 实证：DMSet 标量闸只收数字/布尔/字符串，jsonb 数组结构性拒
	// ——ParseStringList 双形宽容读，字符串形=dmconfig 唯一可写）；
	// 名单缺/坏=不冻（fail-open——冻结是 opt-in 急闸，键缺席不得
	// 全线停摆；变更走 dmconfig app_config+ops_event 参数行=可审计面，
	// probe.fasttrack_enabled 只阻 mint 不阻已存在消费的缺口由此补）。
	if h.cfg != nil {
		for _, t := range h.cfg.GetStringList("exec.open_freeze") {
			if strings.TrimSpace(t) == spec.Template {
				return fmt.Errorf("exec_open_freeze: 模板 %s 在 exec.open_freeze 冻结名单——增量开仓硬闸拒开（不拦平仓/他模板不受影响）",
					spec.Template)
			}
		}
	}
	var state string
	var pref *int64
	if err := h.pool.QueryRow(ctx,
		`SELECT state,proposal_ref FROM fin_strategy WHERE id=$1`,
		spec.StrategyRef).Scan(&state, &pref); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // 非 lifecycle 策略行——不参判
		}
		return fmt.Errorf("exec_reverify strategy 读败 fail-closed: %w", err)
	}
	if state == "probe" {
		// ①提案活性：proposal_ref 指针提案须 proposed/armed 未退役
		// （仅 probe——live 提案退役=晋升后正常生命周期不参判）。
		if pref == nil {
			return fmt.Errorf("exec_reverify: probe 策略#%d proposal_ref NULL——无提案授权禁开仓",
				spec.StrategyRef)
		}
		var pstate, preason string
		if err := h.pool.QueryRow(ctx,
			`SELECT state,COALESCE(retire_reason,'') FROM fin_proposal WHERE id=$1`,
			*pref).Scan(&pstate, &preason); err != nil {
			return fmt.Errorf("exec_reverify proposal 读败 fail-closed: %w", err)
		}
		if pstate != "fin_proposed" && pstate != "fin_armed" {
			return fmt.Errorf("exec_reverify: probe 策略#%d 提案#%d state=%s reason=%s——退役/失效提案禁开仓（延评待新提案）",
				spec.StrategyRef, *pref, pstate, preason)
		}
	}
	// ②信号年龄：eval evidence 判据面与最新确认棒重算（onset 族
	// signal_age_bars+onset_max_age_bars；无判据字段族自然跳过）——
	// **全 lifecycle 态执行**（probe/live 同闸——陈旧方向信号不得借
	// live 态豁免；eval 行缺/onset 字段缺=族不参判自然放行）。
	return h.signalAgeReverify(ctx, spec)
}

// signalAgeReverify 信号年龄未超界重验——**棒数口径**（CTO 2026-12-10
// 口径钉死）：age_now=eval 时 signal_age_bars + last_bar_ts 后新
// **确认**棒数（confirm=false 在途棒不计——AEON 案：29.5h 壁钟龄、
// 0 新确认棒=零新信息，棒是日频动量的信息量子）；>onset_max_age_bars
// =信号超界拒开（延评——评估臂新棒重估后自解或 armed_ttl 退役，
// 双向有界）。壁钟上限不另设 eval.ts 闸——结构性承载：live armed
// 提案恒在 lifecycle.armed_ttl_h=4h 窗内（超龄即 armed_ttl_expired
// 退役=①提案活性闸拒），fin_proposed 由 proposal_stale_ttl_h=24h
// 承；eval.ts>72h 由上游 entryCondition 既有判词兜底。eval.ts 墙钟
// 闸=误伤面——指纹闸复用行下 eval.ts 可合法偏老（臂已在新棒重估、
// 信念未迁跳 INSERT），按 ts 拒=把「证据行旧」误当「信号未验」。
func (h hedgeOpener) signalAgeReverify(ctx context.Context, spec lifecycle.OpenSpec) error {
	var ageB, maxB *int
	var known *bool
	var lbs *string
	err := h.pool.QueryRow(ctx, `SELECT
		(evidence->>'signal_age_bars')::int,
		(evidence->>'onset_max_age_bars')::int,
		(evidence->>'signal_age_known')::boolean,
		evidence->>'last_bar_ts'
		FROM fin_opp_eval
		WHERE inst_id=$1 AND template=$2 AND direction=$3
		ORDER BY id DESC LIMIT 1`,
		spec.InstID, spec.Template, spec.Direction).
		Scan(&ageB, &maxB, &known, &lbs)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // 无评估行=非信号驱动族不参判
	}
	if err != nil {
		return fmt.Errorf("exec_reverify eval 读败 fail-closed: %w", err)
	}
	if known == nil || !*known || ageB == nil || maxB == nil || lbs == nil || *lbs == "" {
		return nil // 判据面缺=族不参判（onset 字段仅 dirmom 族在册）
	}
	elapsed, err := h.signalBarsElapsed(ctx, spec, *lbs)
	if err != nil {
		return err
	}
	if *ageB+elapsed > *maxB {
		return fmt.Errorf("exec_reverify: signal_age_exceeded——eval age=%d+新确认棒%d=%d > onset_max=%d（%s %s 信号超界延评）",
			*ageB, elapsed, *ageB+elapsed, *maxB, spec.Template, spec.InstID)
	}
	return nil
}

// signalBarsElapsed last_bar_ts 后新确认棒数——棒源按模板映射：
// dir_perp_mom=md_klines okx 1D confirm 精确计；mt5_dir_mom=mt5 日棒
// 不落 PG（bridge 内存面）走日界近似（now-24h 后跨越日界数=已确认
// 日棒数——last_bar_ts 为棒开时刻，棒收=下一棒开）。未载模板返 0
// 不参判。
func (h hedgeOpener) signalBarsElapsed(ctx context.Context, spec lifecycle.OpenSpec, lastBar string) (int, error) {
	switch spec.Template {
	case "dir_perp_mom":
		var n int
		err := h.pool.QueryRow(ctx, `SELECT count(*) FROM md_klines
			WHERE venue='okx' AND inst_id=$1 AND bar='1D' AND confirm
			  AND ts > $2::timestamptz`,
			spec.InstID, lastBar).Scan(&n)
		if err != nil {
			return 0, fmt.Errorf("exec_reverify klines 读败 fail-closed: %w", err)
		}
		return n, nil
	case "mt5_dir_mom":
		var n int
		err := h.pool.QueryRow(ctx, `SELECT floor(extract(epoch from
			(now() - interval '24 hours') - $1::timestamptz)/86400)::int`,
			lastBar).Scan(&n)
		if err != nil {
			return 0, fmt.Errorf("exec_reverify mt5 日界近似读败 fail-closed: %w", err)
		}
		if n < 0 {
			n = 0
		}
		return n, nil
	}
	return 0, nil
}

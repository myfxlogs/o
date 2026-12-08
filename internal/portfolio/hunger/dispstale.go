// dispstale.go —— O-70580 派发超龄验收守望（业主令 2026-12-08：
// 「超龄未领」验收义务归机器——指标不再以「显示在 pipe」为终点，
// 机械化=指标变升件、升件进 ops_esc_pending 即 cognition 工作入口；
// hungerTick 同槽探针族，dispstarve 旁位——dispstarve 看
// ops_ticket_desk 认领窗（filed_ts 龄>P2/P3 阈），本哨看
// fin_ticket_lifecycle 投影面（dispatchable=true 未领未销的全龄
// 分布，含已领后再超龄回流等 desk 视图外形态——lifecycle 是
// pipe/land_queue/cognition 共用正本面）：
//
//	判据面：fin_ticket_lifecycle_mv 快照（REFRESH CONCURRENTLY
//	周期面——快照龄界=各消费面同界，claimed/closed 读时点一致
//	非本哨独加误差）dispatchable IS TRUE ∧ claimed IS NOT TRUE
//	∧ closed IS NOT TRUE ∧ filed_epoch 非空；票龄=filed_epoch
//	（epoch 秒）对 s.now() 折小时。
//	阈=dispatch.stale_hours 热键（缺省 4h——app_config 键在案
//	可调；缺/坏/非正=回缺省不 fail-closed：本哨是验收守望非
//	钱径闸，阈键缺席不该让超龄票裸奔——与 stakecarry_paper
//	research.stake.stale_hours 同「缺省径」先例）。
//	龄段三档（阈倍数自缩放——T=4h 缺省时=4h/12h/24h）：
//	  ≥1T→dispatch_stale／≥3T→dispatch_stale_aged／
//	  ≥6T→dispatch_stale_critical——esc_scope 分档+ops_esc_valence
//	  权逐档登（fin_0365：60/80/92）=「valence 随龄爬坡」钦定面
//	  ——pending 视图 valence 只认 class/scope 权表，档=唯一
//	  机载爬坡载体；票龄过档=新档升件（异 scope 去重键不互踩），
//	  低档旧升件由唤知消费环一并处置/核销。
//	每档聚合一件 escpost.Insert 唯一径（票抑闸+窗内未销去重
//	24h droughtDedupHours 同例+经济闸降级观测）——薄壳只述事实：
//	note 载 #tn（cluster_sig 抽号面——pending 视图按 #数字
//	聚类，处置/恢复引「升件#id」或同簇 #号 销账）+龄+stage+
//	block_cause 首因，归唤知处置（领走/核销/判废三径）。
//
// 边界钉死：只报 dispatchable 未领未销——claimed/closed/susp
// 态票非派发域（lifecycle 视图语义已含 susp_active 分解，
// dispatchable=f 的死票不归本哨）；filed_epoch NULL=龄不可
// 考票跳过如实不猜；MV 快照界与全消费面同界不单独立判据。
package hunger

import (
	"context"
	"fmt"
	"strings"
	"time"

	"o/internal/platform/escpost"
)

const (
	dispStaleEscClass  = "派发超龄"
	dispStaleScopeBase = "dispatch_stale"
	dispStaleScopeAged = "dispatch_stale_aged"
	dispStaleScopeCrit = "dispatch_stale_critical"
	dispStaleDefHours  = 4.0 // dispatch.stale_hours 缺省（spec 钦定 4h）
	dispStaleBandAged  = 3.0 // ≥3×阈→aged 档
	dispStaleBandCrit  = 6.0 // ≥6×阈→critical 档
)

// ProbeDispatchStale 派发超龄一拍：阈读（缺省 4h 热键可调）→
// lifecycle dispatchable 未领集龄分档→各档超阈聚合升件。
func (s *Sensor) ProbeDispatchStale(ctx context.Context) error {
	staleH := dispStaleDefHours
	if v, err := s.cfg.GetFloat("dispatch.stale_hours"); err == nil && v > 0 {
		staleH = v
	}
	rows, err := s.pool.Query(ctx, `SELECT tn, COALESCE(stage,''), filed_epoch,
		COALESCE(left(block_cause,40),'')
		FROM fin_ticket_lifecycle
		WHERE dispatchable IS TRUE AND claimed IS NOT TRUE
		  AND closed IS NOT TRUE AND filed_epoch IS NOT NULL
		ORDER BY filed_epoch`)
	if err != nil {
		return fmt.Errorf("派发超龄面读败: %w", err)
	}
	type staleT struct {
		tn    string
		stage string
		ageH  float64
		cause string
	}
	bands := map[string][]staleT{
		dispStaleScopeBase: {},
		dispStaleScopeAged: {},
		dispStaleScopeCrit: {},
	}
	bandLabel := map[string]string{
		dispStaleScopeBase: "超龄",
		dispStaleScopeAged: "深龄",
		dispStaleScopeCrit: "告急",
	}
	for rows.Next() {
		var tn, stage, cause string
		var filed int64
		if err := rows.Scan(&tn, &stage, &filed, &cause); err != nil {
			rows.Close()
			return fmt.Errorf("派发超龄扫败: %w", err)
		}
		ageH := s.now().Sub(time.Unix(filed, 0)).Hours()
		if ageH <= staleH {
			continue
		}
		scope := dispStaleScopeBase
		if ageH >= dispStaleBandCrit*staleH {
			scope = dispStaleScopeCrit
		} else if ageH >= dispStaleBandAged*staleH {
			scope = dispStaleScopeAged
		}
		bands[scope] = append(bands[scope], staleT{tn, stage, ageH, cause})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("派发超龄迭代败: %w", err)
	}
	for _, scope := range []string{dispStaleScopeBase, dispStaleScopeAged, dispStaleScopeCrit} {
		hits := bands[scope]
		if len(hits) == 0 {
			continue
		}
		var b strings.Builder
		for i, h := range hits {
			if i > 0 {
				b.WriteString("；")
			}
			fmt.Fprintf(&b, "#%s(%s,龄%.1fh>%.0fh阈,stage=%s)", h.tn, bandLabel[scope], h.ageH, staleH, h.stage)
			if h.cause != "" {
				fmt.Fprintf(&b, "——%s", h.cause)
			}
		}
		_, err := escpost.Insert(ctx, s.pool, dispStaleEscClass, scope,
			fmt.Sprintf("派发超龄/%s: 派发道未领超龄 %d 张（%s档，阈%.0fh）——%s——归唤知处置（领走/核销/判废；验收闭环=升件非pipe显示，工单O-70580）",
				scope, len(hits), bandLabel[scope], staleH, b.String()),
			droughtDedupHours*time.Hour)
		if err != nil {
			return fmt.Errorf("派发超龄升件写败 scope=%s: %w", scope, err)
		}
	}
	return nil
}

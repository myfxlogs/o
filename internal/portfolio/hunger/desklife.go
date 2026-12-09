// desklife.go —— 票桌生命周期探针（工单O-39400——「只进不出」票桌
// 根修细胞，hungerTick 同槽 ProbeBreedStall 后）：
//
// ①delivered-sweep 交付实据全域销：未销∧未挂起∧非裁定票存在契形回执
//
//	（完工|候审|施工收口|工单完工|回执事件族 ∨ 处置行@sha——谓词与
//	land_queue.sh CLOSESET 逐字同源）→ 落地件同形销行
//	（seat=探测席 处置「工单#<id> 销——…」→ops_act_parse act='close'→
//	desk.closed 派生真）。CLOSESET 只在列车落成拍对当批票号集生效，
//	交付实据早于机制/走旁路落成的票永挂——本件=同谓词全域连续版。
//
// ②premise-death 前提死亡（O-39410 锚优先径——判据码在
// desklife_premise.go）：anchor_ref='venue:<v>' 结构化硬引用→
// candidate.state='rejected' 硬终态直销/锚指对象缺席升件；无锚票
// note 解析兜底只升件不直销；retired template_ref 命中→升件交裁。
//
// ③decay 陈腐衰减阀：deadline+dm.hunger.desk_decay_days 零活动
//
//	（last_active<deadline——死后无动作）→ desk_stale 升件一次
//	（无窗去重=单次，不刷屏）。
//
// ④mechcol 机制票三栏契机检（O-51607）：近7d未销机制票（修法/机制
//
//	词面）缺修法候选≥2/被否/取舍栏标记→mech_three_col 升件一次
//	（谓词与 asserts/mech-ticket-three-col.sh 同源）。
//
// 禁误杀硬条款：claimed/rulable/susp_until 非空票一律不碰（在办/待裁/
// 挂起面归原径）；delivered-sweep 与 CLOSESET 同闸（不查 claimed——
// 交付实据在=工作已完，claim 语义已兑现）。fail-closed：
// dm.hunger.desk_decay_days 缺/非正=报错不探（迁移 fin_0254 落键）。
package hunger

import (
	"context"
	"fmt"
	"strconv"
)

const (
	deskPremiseEscClass = "premise_dead"
	deskStaleEscClass   = "desk_stale"
)

// ProbeDeskLifecycle 票桌生命周期一拍：三面顺序扫，单面败上抛归
// hungerTick 自报位（同 ProbeBreedStall 败情隔离约定）。
func (s *Sensor) ProbeDeskLifecycle(ctx context.Context) error {
	days, err := s.cfg.GetInt("dm.hunger.desk_decay_days")
	if err != nil {
		return fmt.Errorf("票桌衰减窗键不可读: %w", err)
	}
	if days <= 0 {
		return fmt.Errorf("票桌衰减窗非正（%d——键值坏 fail-closed）", days)
	}
	if err := s.deskDeliveredSweep(ctx); err != nil {
		return err
	}
	if err := s.deskLandingSweep(ctx); err != nil {
		return err
	}
	if err := s.deskPremiseDeath(ctx); err != nil {
		return err
	}
	if err := s.deskDecay(ctx, days); err != nil {
		return err
	}
	if err := s.deskMechThreeCol(ctx); err != nil {
		return err
	}
	if err := s.deskLifespanSweep(ctx); err != nil {
		return err
	}
	if err := s.deskClaimReclaim(ctx); err != nil {
		return err
	}
	return s.deskAdjOverdue(ctx)
}

// deskDeliveredSweep ①交付实据销——谓词与 land_queue.sh CLOSESET 的
// EXISTS 支逐字同源（完工|候审|施工收口|工单完工|回执 事件族 ∨
// note 头 40 字内完工回执/完工推支候审/候审回执/施工收口 ∨
// 处置行^O-<id>…@<sha>；复审过 sha=/复审席/落地件 豁免；票号三源
// O-<id>/工单#<id>/ticket 列）。全域版=不限当批 TSET。
// O-99590 双根修：①ticket_no 臂——O 代票 desk.id≠O 号（#79307↔
// O-70440 实证 landed+deployed 仍挂开：回执只载 O-号旧谓词永不
// 命中）；ticket_no 只配 O- 前缀形（O- 命名空间无歧），工单#<no>
// 不配——工单# 词位=行 id 域，引票号入会两空间串味。②note 内票
// 号引证头锚 ^.{0,80}——回执行尾「参照 O-N 先例」式散文引证不再
// 充当交付实据（#12643/#17112/#19499 引证误销案族同源面收窄；
// ticket 列整值精确锚不动）。
func (s *Sensor) deskDeliveredSweep(ctx context.Context) error {
	rows, err := s.pool.Query(ctx, `SELECT d.id, COALESCE(d.ticket_no,'') FROM ops_ticket_desk d
		WHERE d.closed IS NOT TRUE AND d.susp_until IS NULL AND d.rulable IS NOT TRUE
		  AND EXISTS (SELECT 1 FROM ops_event r
		    WHERE ((r.event ~ '完工|候审|施工收口|工单完工|回执'
		      OR r.note ~ '^.{0,40}(完工回执|完工推支候审|候审回执|施工收口)'
		      OR (r.event='处置' AND r.note ~ '^O-[0-9]+[^@]*@[0-9a-f]{9,40}'))
		      AND r.note !~ '^复审过[[:space:]]*sha=' AND r.seat NOT IN ('复审席','落地件')
		      AND (r.note ~ ('^.{0,80}O-'||d.id||'([^0-9]|$)') OR r.note ~ ('^.{0,80}工单#'||d.id||'([^0-9]|$)')
		        OR r.ticket ~ ('^(O-|工单#)?'||d.id||'$')
		        OR (COALESCE(d.ticket_no,'') <> '' AND (
		          r.note ~ ('^.{0,80}O-'||d.ticket_no||'([^0-9]|$)')
		          OR r.ticket ~ ('^O-'||d.ticket_no||'$'))))))`)
	if err != nil {
		return fmt.Errorf("交付实据面读败: %w", err)
	}
	type cand struct {
		id       int64
		ticketNo string
	}
	var cands []cand
	for rows.Next() {
		var c cand
		if err := rows.Scan(&c.id, &c.ticketNo); err != nil {
			rows.Close()
			return fmt.Errorf("交付实据扫败: %w", err)
		}
		cands = append(cands, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("交付实据迭代败: %w", err)
	}
	var landShas map[string]bool
	for _, c := range cands {
		id, ticketNo := c.id, c.ticketNo
		// O-46996 ancestor 闸：契形回执/处置@sha 在案≠已上线——销票行只在
		// 尖为 master/部署祖先时落（desklife 06:51 连销 #46391/#46780 实证：
		// 两票尖当时均非部署 sha 祖先，未落地工作出队成孤儿）。
		// O-70090 非码支：无 sha 指纹票（调研/普查）契形回执+证据=在案
		// 直接销——ticketLanded 对非码恒 false=非码票永挂僵尸实证根修。
		// O-70300 祖先语义：簿记尖=票面sha后代即配对（rebase/merge 移位
		// 后尖≠票面sha 字面失配根修——git 面仅宿主在场，容器退字面径）。
		if landShas == nil {
			var err error
			if landShas, err = s.deskLandShas(ctx); err != nil {
				return fmt.Errorf("落地簿记面读败: %w", err)
			}
		}
		landed, sawSha, landTip := s.ticketLandState(ctx, id, ticketNo, landShas)
		if !landed {
			if sawSha || !s.ticketDeliverable(ctx, id, ticketNo) {
				continue
			}
			if _, err := s.pool.Exec(ctx,
				`INSERT INTO ops_event(seat,event,ticket,note)
				 VALUES($1,'处置','工单',$2)`,
				"落地件",
				fmt.Sprintf("工单#%d 销——非码票收口回执+交付物销（契形回执证据=在案——desklife全域版O-70090）", id)); err != nil {
				return fmt.Errorf("非码票销行写败 id=%d: %w", id, err)
			}
			continue
		}
		if _, err := s.pool.Exec(ctx,
			`INSERT INTO ops_event(seat,event,ticket,note)
			 VALUES($1,'处置','工单',$2)`,
			"落地件",
			fmt.Sprintf("工单#%d 销——交付实据销（契形回执/处置@sha 在案+尖为master/部署祖先+落地尖=%s——desklife全域版O-71000）", id, landTip)); err != nil {
			return fmt.Errorf("交付实据销行写败 id=%d: %w", id, err)
		}
	}
	return nil
}

// ticketDeliverable O-70090 非码票交付实据机检：契形回执族行在案
// 且 note 载 证据=（回执契约交付物指针——调研/普查件无 sha 指纹
// 时以此为「交付物在案」判据；缺证据= fail-closed 不销）。
// O-99590：谓词同源 deskDeliveredSweep——ticket_no 臂+引证头锚
// （两查询面逐字同源律不破）。
func (s *Sensor) ticketDeliverable(ctx context.Context, id int64, ticketNo string) bool {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM ops_event r
		WHERE ((r.event ~ '完工|候审|施工收口|工单完工|回执'
		  OR r.note ~ '^.{0,40}(完工回执|完工推支候审|候审回执|施工收口)'
		  OR (r.event='处置' AND r.note ~ '^O-[0-9]+[^@]*@[0-9a-f]{9,40}'))
		  AND r.note ~ '证据='
		  AND r.note !~ '^复审过[[:space:]]*sha=' AND r.seat NOT IN ('复审席','落地件')
		  AND (r.note ~ ('^.{0,80}O-'||$1||'([^0-9]|$)') OR r.note ~ ('^.{0,80}工单#'||$1||'([^0-9]|$)')
		    OR r.ticket ~ ('^(O-|工单#)?'||$1||'$')
		    OR ($2 <> '' AND (
		      r.note ~ ('^.{0,80}O-'||$2||'([^0-9]|$)')
		      OR r.ticket ~ ('^O-'||$2||'$'))))))`,
		strconv.FormatInt(id, 10), ticketNo).Scan(&ok)
	return err == nil && ok
}

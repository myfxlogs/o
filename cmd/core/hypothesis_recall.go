// hypothesis_recall.go —— O-54617 adopted 假想卡回访闸（E4 血缘桥消费面，
// metricBeats 慢拍挂位）：
//
//	fin_opp_hypothesis state='adopted'（SG 镜像面）逐卡判——血缘实例
//	fin_strategy.hypothesis_ref=id 消费证=「30d 内新实例∨现役∨有平仓史」
//	任一成立即跳过静默；皆不成立→降回 parked：
//	① SG 镜像即降（本地面即生效）
//	② fin_hypothesis_recall_mark 标记（projector ghost 拍消费写 md 正本——
//	   防 uHypo 全量 upsert 踩回；行留=审计痕）
//	③ 升件行载明「adopted 未消费降回」+原因机读（no_instance /
//	   all_retired_zero_close）+证据五键缺键标+血缘覆盖率。
//	恩期=research.hypothesis.recall_grace_d（dm 键缺省 7d）——卡 adopted
//	后须留消费窗，过窗无实例才判（采纳即判=新卡冤杀）。
//	禁线：只降回 parked 不删卡（否决权在人不机械）；五键缺只标不拦。
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"
)

// hypEvidenceCanon 证据五键 canonical（fin_0314 登记——缺键机读标缺不拦）。
var hypEvidenceCanon = []string{"ev_formula", "cost_formula", "data_needs", "falsify", "provenance"}

func (c coreService) hypothesisRecallBeat(ctx context.Context) {
	grace := 7.0
	if v, err := c.cfg.GetFloat("research.hypothesis.recall_grace_d"); err == nil && v >= 1 && v <= 30 {
		grace = v
	}
	rows, err := c.pool.Query(ctx, `SELECT id,ts,venue,surface,family,evidence::text
		FROM fin_opp_hypothesis WHERE state='adopted' AND ts<now()-make_interval(days=>$1)`, grace)
	if err != nil {
		log.Printf("[hyp-recall] adopted 扫读败: %v", err)
		return
	}
	type card struct {
		id               int64
		ts               time.Time
		venue, surf, fam string
		evidence         string
	}
	var cards []card
	for rows.Next() {
		var k card
		if err := rows.Scan(&k.id, &k.ts, &k.venue, &k.surf, &k.fam, &k.evidence); err != nil {
			rows.Close()
			log.Printf("[hyp-recall] 行扫败: %v", err)
			return
		}
		cards = append(cards, k)
	}
	rows.Close()
	var demoted, skipped int
	for _, k := range cards {
		if c.recallJudge(ctx, k.id, k.surf, k.fam, k.evidence) {
			demoted++
		} else {
			skipped++
		}
	}
	// 血缘覆盖率量表行（现役=非 retired——通首拍即落,日行照一行 dedup）。
	var linked, active int
	if err := c.pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE hypothesis_ref IS NOT NULL),count(*)
		FROM fin_strategy WHERE state<>'retired'`).Scan(&linked, &active); err != nil {
		log.Printf("[hyp-recall] 覆盖率读败: %v", err)
		return
	}
	if _, err := c.pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		SELECT '探测席','量表','hypothesis_recall',$1
		WHERE NOT EXISTS (SELECT 1 FROM ops_event WHERE ticket='hypothesis_recall'
			AND event='量表' AND ts::date=now()::date)`,
		fmt.Sprintf("adopted=%d 判过窗 降回=%d 静默=%d 血缘覆盖=%d/%d", len(cards), demoted, skipped, linked, active)); err != nil {
		log.Printf("[hyp-recall] 量表行写败: %v", err)
	}
}

// recallJudge 单卡判——true=降回已执行。
func (c coreService) recallJudge(ctx context.Context, id int64, surf, fam, evidence string) bool {
	var instTotal int
	if err := c.pool.QueryRow(ctx, `SELECT count(*) FROM fin_strategy WHERE hypothesis_ref=$1`, id).
		Scan(&instTotal); err != nil {
		log.Printf("[hyp-recall] card=%d 实例计数败: %v", id, err)
		return false
	}
	var consumed bool
	if err := c.pool.QueryRow(ctx, `SELECT EXISTS(
		SELECT 1 FROM fin_strategy s WHERE s.hypothesis_ref=$1 AND (
			s.entered_at>now()-interval '30 days'
			OR s.state<>'retired'
			OR EXISTS(SELECT 1 FROM fin_position p WHERE p.strategy_ref=s.id AND p.closed_at IS NOT NULL)))`,
		id).Scan(&consumed); err != nil {
		log.Printf("[hyp-recall] card=%d 消费判败: %v", id, err)
		return false
	}
	if consumed {
		return false
	}
	reason := "no_instance"
	if instTotal > 0 {
		reason = "all_retired_zero_close"
	}
	tx, err := c.pool.Begin(ctx)
	if err != nil {
		log.Printf("[hyp-recall] card=%d tx 开败: %v", id, err)
		return false
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE fin_opp_hypothesis SET state='parked'
		WHERE id=$1 AND state='adopted'`, id)
	if err != nil {
		log.Printf("[hyp-recall] card=%d 降回写败: %v", id, err)
		return false
	}
	if tag.RowsAffected() == 0 {
		return false // 拍间被人工翻位——CAS 不夺
	}
	if _, err := tx.Exec(ctx, `INSERT INTO fin_hypothesis_recall_mark(hypothesis_id,reason)
		VALUES($1,$2) ON CONFLICT (hypothesis_id) DO UPDATE
		SET recalled_at=now(),reason=EXCLUDED.reason`, id, reason); err != nil {
		log.Printf("[hyp-recall] card=%d 标记写败: %v", id, err)
		return false
	}
	var linked, active int
	_ = tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE hypothesis_ref IS NOT NULL),count(*)
		FROM fin_strategy WHERE state<>'retired'`).Scan(&linked, &active)
	if _, err := tx.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note,esc_class,esc_scope)
		SELECT '探测席','升件','hypothesis_recall',$1,'hypothesis_recall',$2
		WHERE NOT EXISTS (SELECT 1 FROM ops_event WHERE event='升件'
			AND esc_class='hypothesis_recall' AND esc_scope=$2 AND ts>now()-interval '24 hours')`,
		fmt.Sprintf("adopted 未消费降回 card=%d surface=%s family=%s reason=%s 缺键=%s 血缘覆盖=%d/%d",
			id, surf, fam, reason, missingEvidenceKeys(evidence), linked, active),
		fmt.Sprintf("card=%d", id)); err != nil {
		log.Printf("[hyp-recall] card=%d 升件写败: %v", id, err)
		return false
	}
	if err := tx.Commit(ctx); err != nil {
		log.Printf("[hyp-recall] card=%d commit 败: %v", id, err)
		return false
	}
	log.Printf("[hyp-recall] card=%d(%s/%s) 降回 parked——reason=%s", id, surf, fam, reason)
	return true
}

// missingEvidenceKeys 五键缺面机读（evidence 坏 jsonb=全缺如实；标缺不拦）。
func missingEvidenceKeys(evidence string) string {
	var ev map[string]any
	miss := hypEvidenceCanon
	if err := json.Unmarshal([]byte(evidence), &ev); err == nil && ev != nil {
		miss = nil
		for _, k := range hypEvidenceCanon {
			if _, ok := ev[k]; !ok {
				miss = append(miss, k)
			}
		}
	}
	if len(miss) == 0 {
		return "无"
	}
	return strings.Join(miss, ",")
}

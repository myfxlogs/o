// reconcile.go —— 启动/重连/活性对账自愈（T-0168 桩重点/D-0030 §四自愈条款）：
// full=true（boot）逐 id 集差补投影；false（活性兜底）max-id 窗口+10min 重刷片。
// 先修回写态再补正向投影——SG 侧在途态先行收敛，提案投影不被 SG dedupe 闸滞留。
package projector

import (
	"context"
	"fmt"
	"log"
	"time"
)

// guards boot 前置：SG 侧帧源在位（fin_0070——o-core 轮换前置）/跨库 id 键空间
// 切序前置（T-0169 setval——md 新序列撞 SG legacy id=镜像覆写 legacy 行，实害）。
func (r *Runner) guards(ctx context.Context) error {
	var n int
	err := r.sg.QueryRow(ctx, `SELECT count(*) FROM pg_trigger WHERE tgname='ev_proposal_sg_trg'
		AND tgrelid='fin_proposal'::regclass`).Scan(&n)
	if err != nil {
		return fmt.Errorf("SG 触发器探针: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("SG 侧 ev_proposal_sg_trg 缺席（fin_0070 未应用——o-core 须先轮换再起投影臂）")
	}
	// T-0195：两序列为 md 正本发号域（钦定）——撞平即死改「撞平自抬」：
	// md next≤SG max→setval(seq, sgMax+1000) 自抬+WARN 钉（镜像落后/遗产大
	// id 段追平是可达稳态，重启掷骰崩环=可用性病灶；未知序列域仍 fail-closed）。
	for _, g := range []struct{ seq, tbl string }{
		{"fin_proposal_id_seq", "fin_proposal"}, {"fin_opp_eval_id_seq", "fin_opp_eval"},
	} {
		var mdNext, sgMax int64
		if err := r.md.QueryRow(ctx, "SELECT last_value FROM "+g.seq).Scan(&mdNext); err != nil {
			return fmt.Errorf("md %s 读序: %w", g.seq, err)
		}
		if err := r.sg.QueryRow(ctx, "SELECT COALESCE(max(id),0) FROM "+g.tbl).Scan(&sgMax); err != nil {
			return fmt.Errorf("sg %s max: %w", g.tbl, err)
		}
		if mdNext <= sgMax {
			raise := sgMax + 1000 // 安全余量=遗产行回填再撞防
			if _, err := r.md.Exec(ctx, fmt.Sprintf("SELECT setval('%s', %d)", g.seq, raise)); err != nil {
				return fmt.Errorf("md %s setval 自抬: %w", g.seq, err)
			}
			log.Printf("[projector] WARN seq 自抬：md %s next=%d ≤ SG max=%d→setval %d（md 正本域撞平自抬钦定径）", g.seq, mdNext, sgMax, raise)
		}
	}
	return nil
}

// Reconcile 对账：谓词自算→回写态修复→正向缺口补投影→macro diff→ts 面重刷。
func (r *Runner) Reconcile(ctx context.Context, full bool) error {
	if err := r.refreshSets(ctx); err != nil {
		return err
	}
	if err := r.repairProposalStates(ctx); err != nil {
		return fmt.Errorf("回写态修复: %w", err)
	}
	if err := r.repairForwardGap(ctx, full); err != nil {
		return fmt.Errorf("正向缺口: %w", err)
	}
	if err := r.refreshEvalPulse(ctx); err != nil { // T-0485 脉冲期界兜底（eval 链死期无 ev_eval 帧）
		return fmt.Errorf("eval 脉冲刷新: %w", err)
	}
	if err := r.projectMacro(ctx); err != nil {
		return fmt.Errorf("macro diff: %w", err)
	}
	if err := r.projectMacroTS(ctx); err != nil {
		return fmt.Errorf("macro_ts diff: %w", err)
	}
	if err := r.syncConfig(ctx); err != nil {
		return fmt.Errorf("config 副本同步: %w", err)
	}
	if err := r.reverseStrategies(ctx); err != nil {
		return fmt.Errorf("反向桥 strategy diff: %w", err)
	}
	if err := r.reverseUntradeable(ctx); err != nil {
		return fmt.Errorf("反向桥 untradeable diff: %w", err)
	}
	if err := r.reverseEarnRate(ctx); err != nil {
		return fmt.Errorf("反向桥 earn_rate diff: %w", err)
	}
	if err := r.reverseFinMirrors(ctx); err != nil {
		return fmt.Errorf("反向桥 fin 副本群 diff: %w", err)
	}
	if err := r.reverseValuationCcy(ctx); err != nil { // O-41395 估值币集期界兜底
		return fmt.Errorf("反向桥 valuation_ccy diff: %w", err)
	}
	if err := r.reverseSubRequests(ctx); err != nil { // T-0412 user_intent 臂期界兜底
		return fmt.Errorf("反向桥 sub_request diff: %w", err)
	}
	if err := r.reverseKlines(ctx); err != nil { // 工单#13065 切片④——eval 消费径期界兜底
		return fmt.Errorf("反向桥 klines diff: %w", err)
	}
	if err := r.projectTwoTier(ctx); err != nil { // T-0401 两级采集制桥面对（活性对账顺带）
		return fmt.Errorf("两级采集制桥面对: %w", err)
	}
	if err := r.replayTsTables(ctx, full); err != nil {
		return err
	}
	return nil
}

// repairForwardGap 提案+引用 eval 缺行补投影（杀连丢投影由此收敛——验收锚
// 「杀连→全表对账→集齐」）。full=两侧全 id 集差（boot 级）；否则 sgMax 后窗口。
func (r *Runner) repairForwardGap(ctx context.Context, full bool) error {
	sgMax := func(tbl string) (int64, error) {
		var m int64
		if err := r.sg.QueryRow(ctx, "SELECT COALESCE(max(id),0) FROM "+tbl).Scan(&m); err != nil {
			return 0, err
		}
		return m, nil
	}
	pMax, err := sgMax("fin_proposal")
	if err != nil {
		return err
	}
	var ids []int64
	if full {
		// 全 id 集差：md 有而 SG 无（杀连窗内丢投影不拘 id 窗）。
		mdIDs := map[int64]bool{}
		rows, err := r.md.Query(ctx, "SELECT id FROM fin_proposal")
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			mdIDs[id] = true
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		sgIDs := map[int64]bool{}
		srows, err := r.sg.Query(ctx, "SELECT id FROM fin_proposal")
		if err != nil {
			return err
		}
		for srows.Next() {
			var id int64
			if err := srows.Scan(&id); err != nil {
				srows.Close()
				return err
			}
			sgIDs[id] = true
		}
		srows.Close()
		if err := srows.Err(); err != nil {
			return err
		}
		for id := range mdIDs {
			if !sgIDs[id] {
				ids = append(ids, id)
			}
		}
	} else {
		if ids, err = r.newProposalIDs(ctx, pMax); err != nil {
			return err
		}
	}
	if err := r.projectProposalsByID(ctx, ids); err != nil {
		return err
	}
	// 引用 eval 缺行（同径——eval 与 proposal 一起丢的杀连窗）。
	// O-52778：谓词臂与 qEvalFresh 共吃 evalFreshArms 单源（执行卡
	// A/B 两臂同覆盖——对账补漏不漏 exec_direct 卡）。
	eMax, err := sgMax("fin_opp_eval")
	if err != nil {
		return err
	}
	q := `SELECT e.id FROM fin_opp_eval e WHERE e.id>$1 AND ` + evalFreshArms
	if r.dualwrite { // 旁写泵：全量增量（引用谓词不设——SG 旧行为保真）
		q = `SELECT id FROM fin_opp_eval WHERE id>$1`
	}
	rows, err := r.md.Query(ctx, q, eMax)
	if err != nil {
		return err
	}
	var evalIDs []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		evalIDs = append(evalIDs, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(evalIDs) > 0 {
		er, err := r.md.Query(ctx, qEvalByID, evalIDs)
		if err != nil {
			return err
		}
		eb, _, err := scanEvals(er)
		if err != nil {
			return err
		}
		if err := batchExec(ctx, r.sg, uEval, eb); err != nil {
			return err
		}
	}
	return nil
}

// replayTsTables ts 桥面重刷：full=水印归零全量（boot/杀连自愈——同 ts 删行
// 只有归零重拉可见，active 集有界拉取）；否则 max(水印,now-10min) 覆断窗
// （事件失联期写的行由期界对账兜住）。
func (r *Runner) replayTsTables(ctx context.Context, full bool) error {
	since := time.Now().Add(-livenessEvery)
	if full {
		since = time.Time{}
		r.resetWm()
	}
	for _, p := range tsProjections {
		wm := r.getWm(p.wmKey)
		if wm.Before(since) {
			wm = since
		}
		rows, err := r.queryTs(ctx, p, wm)
		if err != nil {
			return fmt.Errorf("%s 重刷: %w", p.wmKey, err)
		}
		batch, max, err := p.scan(rows)
		if err != nil {
			return fmt.Errorf("%s 重刷扫描: %w", p.wmKey, err)
		}
		if err := batchExec(ctx, r.sg, p.upsert, batch); err != nil {
			return fmt.Errorf("%s 重刷投影: %w", p.wmKey, err)
		}
		r.bumpWm(p.wmKey, max)
	}
	return nil
}

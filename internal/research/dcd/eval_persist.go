// eval_persist.go —— persistEval 拆出（eval.go 棘轮 300 线——O-50205
// binance 执行件径旁路增量撑线，函数体原样迁移零语义动）。
package dcd

import (
	"context"
	"encoding/json"
	"log"

	"o/internal/platform/config"
	"o/internal/platform/execfam"
	"o/internal/research/evalgate"
)

// persistEval 评估卡落表；proposed 且无 open 同品提案→fin_proposal 行（闸后唯一提案径）。
// T-0330 前置拒：执行径未建族（dcd_put 等）proposed 翻 rejected/exec_family_
// missing 如实，不进提案队列（族码=template 列）。
// T-0353 件④业主资产域闸：锁仓币≠USDT 的 proposed 分流 fin_condition_gap
// （评估卡如实留 proposed+evidence.proposal_path 自释「proposed 而无提案」）。
func (r *Runner) persistEval(ctx context.Context, e Eval, tplOn map[string]bool) error {
	if e.Verdict == "proposed" && !execfam.Has(e.Template) {
		e.Verdict, e.Reason = "rejected", "exec_family_missing"
	}
	owner := e.Verdict == "proposed" && OwnerDomain(e)
	// O-50205：binance 面=业主令自动申购（申购=O自动完成业主不动手）——
	// 评估卡即提案载体，执行件（cmd/core binance_dci_exec）直接消费
	// fin_opp_eval proposed 行；不走 fin_proposal 队列（legset 拦
	// bnd-dci- inst 形=提案死信）不走 owner_domain condreq（业主域闸
	// 为 OKX 手动件设计，binance 执行件自带 risk 闸+avail 闸）。
	// O-52778：自动申购授权范围=业主钦定名单（owner 键
	// research.binance_dci.exec_templates——缺省 ["dcd_call"] 只裁
	// BTC-C，ops_event#51029）：名单内=exec_direct 消费径；名单外
	// binance proposed 卡照落 proposed 标 binance_exec_template_off
	// 如实自释——不起提案不起 condreq（授权范围外不消费：PUT 申购
	// 超裁范围零放行，判定函数单源=config.BinanceDCIExecTemplates）。
	binanceCard := e.Verdict == "proposed" && e.Product.Venue == "binance"
	binanceExec := binanceCard && config.BinanceDCIExecTemplateOn(
		r.cfg.BinanceDCIExecTemplates(), e.Template)
	binanceExecOff := binanceCard && !binanceExec
	// O-33377：模板态闸——目录解钳后禁用模板评估卡照落 proposed（复核拍
	// 证据面+提案前审计链），但不起 fin_proposal 行（钱径闸在模板态，
	// 名册复核翻启用才放行——与 surfaces 声明闸解耦成对称两半）。
	tmplOff := e.Verdict == "proposed" && !tplOn[e.Template]
	ev := e.Evidence()
	if binanceExec {
		ev["proposal_path"] = "binance_exec_direct"
	} else if binanceExecOff {
		ev["proposal_path"] = "binance_exec_template_off"
	} else if owner {
		ev["proposal_path"] = "condition_gap_owner_domain"
	} else if tmplOff { // O-49818：业主域分流先于模板态闸——owner 标记不被
		// template_disabled 覆盖（实际路由=condreq 非模板缺位）。
		ev["proposal_path"] = "template_disabled"
	}
	legs, _ := json.Marshal(e.Legs())
	evb, _ := json.Marshal(ev)
	// 工单#22904 指纹闸：同(inst,template,direction)最新行 verdict+net_apr
	// 未变=信念未迁→跳 INSERT 复用行 id 续提案径（判词/净额变迁仍产新版史）。
	evalID, same, err := evalgate.SameFingerprint(ctx, r.pool, e.Product.ProductID,
		e.Template, e.Template, e.Verdict, nullF(e.APR))
	if err != nil {
		return err
	}
	if !same {
		if err := r.pool.QueryRow(ctx, `INSERT INTO fin_opp_eval(inst_id,template,direction,
			gross_apr,net_apr,verdict,legs,evidence)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
			e.Product.ProductID, e.Template, e.Template, nullF(e.APR), nullF(e.APR),
			e.Verdict, legs, evb).Scan(&evalID); err != nil {
			return err
		}
	}
	if e.Verdict != "proposed" {
		if e.Reason != "" {
			log.Printf("[research/dcd] %s 闸拒 %s（%s）", e.Product.ProductID, e.Verdict, e.Reason)
		}
		return nil
	}
	if binanceExec {
		return nil // O-50205：执行件径——评估卡落账即提案载体，不起 fin_proposal
	}
	if binanceExecOff {
		return nil // O-52778：名单外模板——授权范围外不消费不起分流
	}
	if owner {
		return RequestOwnerDomain(ctx, r.fin, e, r.rej, "research/dcd")
	}
	if tmplOff {
		log.Printf("[research/dcd] %s 模板 %s 未启用——评估卡留 proposed 不起提案（名册态闸）",
			e.Product.ProductID, e.Template)
		return nil
	}
	var banned int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_venue_untradeable
		WHERE inst_id=$1`, e.Product.ProductID).Scan(&banned); err == nil && banned > 0 {
		log.Printf("[research/dcd] %s 黑名单命中（venue_untradeable）——候选不起草", e.Product.ProductID)
		return nil
	}
	var open int
	if err := r.pool.QueryRow(ctx,
		"SELECT count(*) FROM fin_proposal WHERE inst_id=$1 AND state='fin_proposed'",
		e.Product.ProductID).Scan(&open); err != nil {
		return err
	}
	if open > 0 {
		return nil // 已挂提案不重复提案
	}
	_, err = r.pool.Exec(ctx, `INSERT INTO fin_proposal(eval_id,inst_id,direction,net_apr)
		VALUES($1,$2,$3,$4)`, evalID, e.Product.ProductID, e.Template, nullF(e.APR))
	if err == nil {
		log.Printf("[research/dcd] 提案落卡 %s %s apr=%.4f（验证官闸过）",
			e.Product.ProductID, e.Template, e.APR)
	}
	return err
}

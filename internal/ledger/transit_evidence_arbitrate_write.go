package ledger

// transit_evidence_arbitrate_write.go —— O-100000：仲裁落账单事务件
// （自 transit_evidence_arbitrate.go 拆出——check-lines 300 行棘轮）。

import (
	"context"
	"encoding/json"
	"log"
	"sort"
	"time"
)

// writeTransitArbitration 仲裁落账：全部 dirty intent 的
// evidence/src_settled/dst_settled/last_evidence_at 重写+对应
// transit_reattr 审计行（arb=locked_yield）在单事务内成败——
// O-100000 验收①：禁 autocommit 链式半账（holder 已释 owner 未收/
// 有账无审计中间态结构性消除；整次仲裁原子回滚或全成，不存在
// 「部分让渡已落」中间态——让渡判定本身已是全有或全无的
// 覆盖闸，落账原子化后链式归位序只是确定性次序非正确性依赖）。
func (r *Runner) writeTransitArbitration(ctx context.Context, intents []transitIntent,
	idx map[int64]int, evOf map[int64]transitEvidenceSet,
	origEv map[int64]transitEvidenceSet, dirty map[int64]bool,
	billByID map[int64]transitEvidenceRow) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		r.rej.Inc("write_err")
		log.Printf("WARN [ledger] transit 仲裁事务开启败: %v", err)
		return
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()
	// id 升序落账——多行 UPDATE 定序防并发拍死锁+审计行次序确定。
	ids := make([]int64, 0, len(dirty))
	for iid := range dirty {
		ids = append(ids, iid)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, iid := range ids {
		it := &intents[idx[iid]]
		oldEv := origEv[iid]
		newEv := evOf[iid]
		if idSetEq(oldEv.Src, newEv.Src) && idSetEq(oldEv.Dst, newEv.Dst) {
			continue
		}
		newSrc := reconcileTransitSettled(it.srcSettled, oldEv.Src,
			sideBillSum(newEv.Src, billByID, it.amt), billByID, it.amt)
		newDst := reconcileTransitSettled(it.dstSettled, oldEv.Dst,
			sideBillSum(newEv.Dst, billByID, it.amt), billByID, it.amt)
		var last *time.Time
		for _, id := range append(append([]int64{}, newEv.Src...), newEv.Dst...) {
			if bb, ok := billByID[id]; ok && (last == nil || bb.ts.After(*last)) {
				v := bb.ts
				last = &v
			}
		}
		if last == nil {
			last = it.lastEvidenceAt
		}
		blob, _ := json.Marshal(newEv)
		if _, err := tx.Exec(ctx, `UPDATE fin_transit_intent
			SET src_settled=$2,dst_settled=$3,evidence=$4,last_evidence_at=$5,updated_at=now()
			WHERE id=$1`, it.id, newSrc, newDst, blob, last); err != nil {
			r.rej.Inc("write_err")
			log.Printf("WARN [ledger] transit 仲裁证据写败 #%d（整批回滚）: %v", it.id, err)
			return
		}
		// 审计行同事务——写败上抛整批回滚（O-100000：有账无审计
		// 中间态结构性消除，非 warn 降级）。
		if err := r.writeTransitReattr(ctx, tx, *it, oldEv, newEv.Src, newEv.Dst,
			newSrc, newDst, it.state, map[string]any{"arb": "locked_yield"}); err != nil {
			r.rej.Inc("write_err")
			log.Printf("WARN [ledger] transit 仲裁审计行写败 #%d（整批回滚）: %v", it.id, err)
			return
		}
		log.Printf("[ledger] 在途 intent #%d 锁证仲裁归位 src=%.4f dst=%.4f（%d→%d 证）",
			it.id, newSrc, newDst, len(oldEv.Src)+len(oldEv.Dst), len(newEv.Src)+len(newEv.Dst))
	}
	if err := tx.Commit(ctx); err != nil {
		r.rej.Inc("write_err")
		log.Printf("WARN [ledger] transit 仲裁事务提交败（整批回滚）: %v", err)
		return
	}
	committed = true
}

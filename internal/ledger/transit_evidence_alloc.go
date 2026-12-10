package ledger

import (
	"context"
	"encoding/json"
	"log"
	"math"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// transitSideSpec 单侧凭据判据（bill type+符号方向）。
type transitSideSpec struct {
	typ string
	pos bool
}

// transitWorkItem 可重归因 intent+两侧判据（same=一账同证两侧）。
type transitWorkItem struct {
	it   *transitIntent
	src  transitSideSpec
	dst  transitSideSpec
	same bool
}

// matchTransitExact 阶段一：精确/近精确全局匹配。
// 候选对=(intent侧,bill)：bill |bal_chg| 与 intent.amt 差 ≤tol
// （精确/近精确——真实 venue 腿与 decision 额差 ~1e-8，0.01 容差
// 内同额异事件概率≈0）；时序距离 |bill.ts−initiated_at| 升序为
// tie-break（同额并发 intent 各归其时刻最近凭据——#35/#41 双
// 449.99 实证），再 bill.id→intent.id 定序防抖。产出
// exactIDs[item下标][side]→bill id 集 + takenBill 已配 bill 集。
func matchTransitExact(items []transitWorkItem, bills []transitEvidenceRow,
	locked map[int64]bool, tol float64) (map[int]map[int][]int64, map[int64]bool) {
	type exactPair struct {
		item int // items 下标
		side int // 0=src 1=dst 2=both（same 账同证两侧）
		bill int // bills 下标
		dist time.Duration
	}
	var pairs []exactPair
	for ii := range items {
		it := items[ii].it
		try := func(side int, sp transitSideSpec) {
			for bi := range bills {
				b := &bills[bi]
				if locked[b.id] || b.typ != sp.typ {
					continue
				}
				if sp.pos && b.balChg <= 0 || !sp.pos && b.balChg >= 0 {
					continue
				}
				if b.ts.Before(it.initiatedAt.Add(-2*time.Minute)) ||
					b.ts.After(it.initiatedAt.Add(24*time.Hour)) {
					continue
				}
				if math.Abs(math.Abs(b.balChg)-it.amt) > tol {
					continue
				}
				d := b.ts.Sub(it.initiatedAt)
				if d < 0 {
					d = -d
				}
				pairs = append(pairs, exactPair{item: ii, side: side, bill: bi, dist: d})
			}
		}
		if items[ii].same {
			try(2, items[ii].src) // same 账同证源/目的两侧——一 bill 双归
		} else {
			try(0, items[ii].src)
			try(1, items[ii].dst)
		}
	}
	sort.Slice(pairs, func(x, y int) bool {
		if pairs[x].dist != pairs[y].dist {
			return pairs[x].dist < pairs[y].dist
		}
		bx, by := bills[pairs[x].bill].id, bills[pairs[y].bill].id
		if bx != by {
			return bx < by
		}
		return items[pairs[x].item].it.id < items[pairs[y].item].it.id
	})
	takenBill := map[int64]bool{}
	sideDone := map[[2]int]bool{}
	exactIDs := map[int]map[int][]int64{} // item 下标→side→bill id
	for _, p := range pairs {
		b := &bills[p.bill]
		key := [2]int{p.item, p.side}
		if takenBill[b.id] || sideDone[key] {
			continue
		}
		takenBill[b.id] = true
		sideDone[key] = true
		m := exactIDs[p.item]
		if m == nil {
			m = map[int][]int64{}
			exactIDs[p.item] = m
		}
		if p.side == 2 {
			m[0] = append(m[0], b.id)
			m[1] = append(m[1], b.id)
		} else {
			m[p.side] = append(m[p.side], b.id)
		}
	}
	return exactIDs, takenBill
}

// auditTransitReattr 凭据重归因审计行（ops_event 量表面——seat/event
// 对与 fee_dust 量表同制；只在 id 集真实变化时落，一次错配一次行）。
// 主分配径维持 autocommit+warn 降级（凭据归因主写成败不依赖审计行）。
func (r *Runner) auditTransitReattr(ctx context.Context, it transitIntent,
	old transitEvidenceSet, srcIDs, dstIDs []int64, newSrc, newDst float64, state string,
	extra map[string]any) {
	if err := r.writeTransitReattr(ctx, r.pool, it, old, srcIDs, dstIDs,
		newSrc, newDst, state, extra); err != nil {
		log.Printf("WARN [ledger] transit 重归因审计行写败 #%d: %v", it.id, err)
	}
}

// transitWriteExecer 审计行写径抽象——*pgxpool.Pool（autocommit）与
// pgx.Tx（同事务）同形 Exec（O-100000 仲裁原子性：intent 重写与
// transit_reattr 审计行同事务成败，写败上抛回滚不留半账）。
type transitWriteExecer interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

// writeTransitReattr 审计行写件——败上抛不吞：tx 径由调用方整批
// 回滚（有账无审计中间态结构性消除）；pool 径由 auditTransitReattr
// 壳降级 warn 保持既有 fire-and-forget 语义。
func (r *Runner) writeTransitReattr(ctx context.Context, q transitWriteExecer,
	it transitIntent, old transitEvidenceSet, srcIDs, dstIDs []int64,
	newSrc, newDst float64, state string, extra map[string]any) error {
	noteMap := map[string]any{
		"intent": it.id, "decision": it.decisionID, "op": it.op,
		"venue": it.venue, "ccy": it.ccy, "amt": it.amt,
		"src_acct": it.srcAcct, "dst_acct": it.dstAcct, "state": state,
		"old": map[string]any{"src": old.Src, "dst": old.Dst,
			"src_settled": it.srcSettled, "dst_settled": it.dstSettled},
		"new": map[string]any{"src": srcIDs, "dst": dstIDs,
			"src_settled": newSrc, "dst_settled": newDst},
	}
	for k, v := range extra {
		noteMap[k] = v
	}
	note, _ := json.Marshal(noteMap)
	_, err := q.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('探测席','量表','transit_reattr',$1)`,
		"tr|"+string(note))
	return err
}

// idsReleased old 集有任一 id 落出 new 集=凭据被释/换手（重归因
// 判据——纯增量补证 old⊆new 不算错配）。
func idsReleased(old, new []int64) bool {
	have := map[int64]bool{}
	for _, id := range new {
		have[id] = true
	}
	for _, id := range old {
		if !have[id] {
			return true
		}
	}
	return false
}

// idSetEq bill id 集合等值判（序不敏感——分配产出定序但比对按集）。
func idSetEq(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	sa := append([]int64{}, a...)
	sb := append([]int64{}, b...)
	sort.Slice(sa, func(x, y int) bool { return sa[x] < sa[y] })
	sort.Slice(sb, func(x, y int) bool { return sb[x] < sb[y] })
	for i := range sa {
		if sa[i] != sb[i] {
			return false
		}
	}
	return true
}

// transitEvidenceTypes op→源/目的侧 venue bill type+符号判据。OKX
// funding 账单 bal_chg 恒为 funding 户视角：76=Simple Earn redemption
// 正额（earn→funding）；131=Transferred to trading 负额（funding→
// trading）；130=Received from trading 正额；75=Simple Earn
// subscription 负额（funding→earn）。src 侧凭据=证明源户付出的那笔
// bill——常规径源付出在 funding 视角呈正额（对家到账），唯 funding
// 直购 earn 时源= funding 自身付出=75 负额，srcPos 须随 same 翻负；
// same=funding 直购时 75 一账同证源/目的两侧（dst 侧同 bill 镜像）。
func transitEvidenceTypes(it transitIntent) (srcType string, srcPos bool, dstType string, dstPos bool, same bool) {
	if it.op == "earn_redeem" {
		return "76", true, "131", false, false
	}
	if it.op != "earn_deposit" {
		return "", false, "", false, false
	}
	if it.srcAcct == "okx:funding" {
		return "75", false, "75", false, true
	}
	return "130", true, "75", false, false
}

// allocateTransitEvidence 从未消费 bill 中按时序认领一侧凭据。金额不得
// 明显超余量（利息/尘埃容差 0.5 内允许，超额行宁缺毋滥防噪声吞并）。
// 凭据时窗双界：下界=发起前 2min（登记滞后容差），上界=发起+24h——
// earn 赎回/划转异步到账以小时计，24h 外的同型 bill 属新一轮事件；
// 无上界时最老 intent 会向未来越界抢新 intent 的 bill 顶名闭环
// （stuck 复活径与在途 intent 的错配防线）。
func allocateTransitEvidence(it transitIntent, bills []transitEvidenceRow, used map[int64]bool,
	prior []int64, typ string, positive bool, amt, tol float64) (float64, []int64, *time.Time) {
	ids := append([]int64{}, prior...)
	seen := map[int64]bool{}
	var sum float64
	for _, id := range prior {
		seen[id] = true
		for _, b := range bills {
			if b.id == id {
				sum += math.Abs(b.balChg)
			}
		}
	}
	if sum > amt {
		sum = amt
	}
	var last *time.Time
	for _, b := range bills {
		if b.typ != typ || seen[b.id] || used[b.id] ||
			b.ts.Before(it.initiatedAt.Add(-2*time.Minute)) ||
			b.ts.After(it.initiatedAt.Add(24*time.Hour)) {
			continue
		}
		if positive && b.balChg <= 0 || !positive && b.balChg >= 0 {
			continue
		}
		need := amt - sum
		if need <= tol {
			break
		}
		abs := math.Abs(b.balChg)
		if abs > need+0.5 {
			continue
		}
		use := math.Min(abs, need)
		sum += use
		ids = append(ids, b.id)
		seen[b.id] = true
		used[b.id] = true
		v := b.ts
		if last == nil || v.After(*last) {
			last = &v
		}
	}
	return math.Min(sum, amt), ids, last
}

func containsI64(xs []int64, x int64) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// withoutI64 集合差（保序——O-99997 仲裁让渡移除单 bill 用）。
func withoutI64(xs []int64, x int64) []int64 {
	out := make([]int64, 0, len(xs))
	for _, v := range xs {
		if v != x {
			out = append(out, v)
		}
	}
	return out
}

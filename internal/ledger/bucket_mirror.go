// bucket_mirror.go —— O-49025 搬移腿发起时簿记（业主簿记正确律
// 2026-11-29：venue 可见的钱动→账本当拍记；venue 可见的差→禁挂豁免/
// 残差/在飞任何名；豁免唯一活口=venue 不可见残差）。
//
// 病灶：OKX USDT earn→funding→trading 阶梯赎回链 venue 即时桶显
// （savings amt/资金户 bal/交易户 eq 当拍动）而账本腿滞后拍落——
// 三桶对拍差以 ~$50 台阶长，fin_known_residual in-flight 族逐段
// 挂名豁免（#66-#72 在案）=业主律所禁。
//
// 修法=桶镜像：reconRows 同源对拍行集上，okx 三子户（earn/funding/
// trading）×USDT 凡 |eq−net|>tol 即当拍落 acct_transfer 腿
// （amount=eq−net 有符号——venue 实读镜像非方向推断；class=transfer
// counted 入账户粒度对拍、realizedKinds 外不碰损益口径；earn_in/out
// net 排除面不可用——T-0060 单边停写史在案——统一 acct_transfer）。
// 搬移腿纯桶间账：单腿落户内净额对齐 venue 实读，对家桶差由其自身
// 镜像腿同拍补——venue 三桶合计=venue 总真值，NAV 损益口径零触。
//
// 幂等=收敛式：腿落后本拍 rs.net 回写 eq，次拍 reconRows 重算
// net=eq→delta≈0 自然零重复（spec「幂等键=venue+ccy+读值快照·同读
// 重拍零重复」——md_account_events 'bucket_mirror' 帧行 upsert=该户
// 末次镜像读值快照锚兼 cashflow source_ref 真源，同 postInterest
// earn_interest 帧先例）。
//
// 让位面：与 reconcile 同闸（inflight 30s 窗/venue 读败上抛走不到此）；
// 单户写败=计数+WARN+该行 net 不回写——告警径照旧见差（fail-visible
// 非静默吞）；腿落=fin_cashflow INSERT→ev_cashflow→下拍 scan
// delta≈0 自止不活环。
package ledger

import (
	"context"
	"encoding/json"
	"log"
	"math"
	"time"
)

// bucketMirrorChannel md_account_events 镜像帧 channel——读值快照锚
// +cashflow source_ref 真源（inst_id=account_id upsert 末帧制）。
const bucketMirrorChannel = "bucket_mirror"

// mirrorBucketTransfers 三桶搬移腿当拍簿记（reconAccounts 对拍行集
// 装配后、告警判据循环前调用——rs[i].net 原地回写使告警见镜像后净额）。
// 范围钉死 spec 边界：venue=okx ∧ ccy=USDT ∧ sub_type∈{earn,funding,
// trading}——dcd/legacy/main 与非 USDT 币量面照旧走豁免/告警旧径。
func (r *Runner) mirrorBucketTransfers(ctx context.Context, rs []reconRow,
	accts []AccountRow, tol float64) {
	// O-53707 R4：在途逐笔 intent 登记+开账载入先行（滞留升件判在
	// 腿写/结清收口后——当拍完成腿先于到期判不误升）。
	open := r.transitIntentBeat(ctx, accts)
	mirror := map[string]bool{}
	for _, a := range accts {
		if a.Venue == "okx" &&
			(a.SubType == "earn" || a.SubType == "funding" || a.SubType == "trading") {
			mirror[a.ID] = true
		}
	}
	if len(mirror) == 0 {
		r.transitStuckCheck(ctx, open, tol)
		return
	}
	// O-53018 守恒分解闸（spec「镜像个案限搬移形差」钦定面）：搬移形=
	// 同 venue+ccy 跨桶有向差守恒（Σdelta≈0——钱在三桶间移位零和外）；
	// 孤差（无对家抵销）=未释真钱差形（费/盗失/口径外损/真在飞段），
	// 禁镜像吸收——留 net≠eq 原差走 ledger_diff 告警显形（闸前无差别
	// 吸收=哨兵结构死+acct_transfer 语义蚀+噪声幻腿风暴三尸病灶）。
	// 跨拍收敛径：在飞段首拍孤差让位→对家桶读到位拍守恒成组→双腿同拍
	// 落（venue 真搬移终态必守恒；哨兵 debounce 窗吸收瞬态在飞不报）。
	type cand struct {
		idx   int
		delta float64
	}
	groups := map[string][]cand{}
	for i := range rs {
		x := &rs[i]
		if x.ccy != "USDT" || !mirror[x.acct] {
			continue
		}
		if delta := x.eq - x.net; math.Abs(delta) > tol {
			groups[x.venue+"/"+x.ccy] = append(groups[x.venue+"/"+x.ccy], cand{i, delta})
		}
	}
	conserved := map[int]float64{}
	compLegs := map[int]int64{} // rs idx→定点结清 intent id（完成腿专用）
	// 日志节流面（spec⑤）：守恒闸拒/抑制按 key+符号+金额带状态变更制
	// ——同形态静默，变更/新现/消解各落一行；seen 清扫防 map 膨胀。
	seen := map[string]bool{}
	rejLog := func(kind, gkey, acct string, delta float64, msgf string, args ...any) {
		mkey := kind + "|" + gkey + "|" + acct
		seen[mkey] = true
		sig := mirrorSigKey(kind, gkey, acct, delta, tol)
		if r.mirrorSig == nil {
			r.mirrorSig = map[string]string{}
		}
		if r.mirrorSig[mkey] == sig {
			return
		}
		r.mirrorSig[mkey] = sig
		log.Printf(msgf+"（节流键 %s 状态变更落行）", append(args, mkey)...)
	}
	for gkey, mem := range groups {
		var sum float64
		for _, c := range mem {
			sum += c.delta
		}
		// 组和容差按成员数放（逐腿读面舍入累积——3 桶上界 3·tol）。
		if math.Abs(sum) <= tol*float64(len(mem)) {
			for _, c := range mem {
				conserved[c.idx] = c.delta
			}
			continue
		}
		// O-53707 R4 非守恒组逐笔 intent 判（正侧预算覆盖已删——验收
		// 打回实证 bounded corruption：trading 噪声 +3 被 earn 负侧
		// 消耗开预算误盖成账）。三分支互斥：
		// ①负差=源侧临时抑制——open intent 源户全额可解释→rs.suppressed
		//   不写腿不告警（差留账上待目的侧到位守恒配对；到期未结清
		//   intent stuck 升件兜底）；
		// ②正差=目的侧完成证据腿——open intent 目的户+源腿已在账+
		//   额精确配对→写真完成腿（transit=false）dst_settled 归因；
		// ③余者=守恒闸拒——留差走 ledger_diff 告警显形。
		// 禁净额互抵/禁跨 intent 互借/缺 src/dst 字段 intent 零登记。
		now := time.Now()
		for _, c := range mem {
			x := &rs[c.idx]
			sup, comp := transitCover(open, x.acct, x.venue, x.ccy, c.delta, tol, now)
			if sup {
				x.suppressed = true
				r.rej.Inc("transit_suppressed")
				rejLog("sup", gkey, x.acct, c.delta,
					"[ledger] 在途抑制 %s %s delta=%.4f——open intent 源侧覆盖（不写腿不告警，待目的侧守恒配对）",
					gkey, x.acct, c.delta)
				continue
			}
			if comp != nil {
				conserved[c.idx] = c.delta
				compLegs[c.idx] = comp.id
				rejLog("cpl", gkey, x.acct, c.delta,
					"[ledger] 在途完成腿 %s %s delta=%.4f——intent#%d 目的侧到位（src已结清 %.4f/%.4f）",
					gkey, x.acct, c.delta, comp.id, comp.srcSettled, comp.amt)
				continue
			}
			r.rej.Inc("transit_uncovered")
			rejLog("rej", gkey, x.acct, c.delta,
				"[ledger] 桶镜像守恒闸拒 %s——%s delta=%.4f 无守恒对家/无在途intent覆盖=真钱差嫌疑留差走 ledger_diff",
				gkey, x.acct, c.delta)
		}
	}
	for k := range r.mirrorSig {
		if !seen[k] {
			delete(r.mirrorSig, k) // 状态消解——键清出，下次同形态重现=新事件再落行
		}
	}
	// 腿落账收集——intent 结清归因两相位（负腿先行：dst 链序约束须见
	// 同拍 src 负腿已结，防 rs 序 dst 先到误判链未走完）。
	type wleg struct {
		acct   string
		amount float64
		ref    int64
		compID int64 // >0=完成腿定点结清 intent id
	}
	var wlegs []wleg
	for i := range rs {
		x := &rs[i]
		delta, ok := conserved[i]
		if !ok {
			continue
		}
		oldNet := x.net
		// 镜像帧行——读值快照锚（upsert 末帧=该户最新镜像读；data 载
		// eq/net/delta 全量供对拍复核与审计回放）。
		data, _ := json.Marshal(map[string]any{
			"acct": x.acct, "eq": x.eq, "net": oldNet, "delta": delta})
		var evID int64
		if err := r.pool.QueryRow(ctx, `INSERT INTO md_account_events(ts,venue,channel,ccy,inst_id,data)
			VALUES(now(),'okx',$1,'USDT',$2,$3)
			ON CONFLICT (venue,channel,ccy,inst_id) DO UPDATE SET ts=EXCLUDED.ts,
			data=EXCLUDED.data,recv_ts=now()
			RETURNING (extract(epoch from ts)*1000)::bigint`,
			bucketMirrorChannel, x.acct, data).Scan(&evID); err != nil {
			r.rej.Inc("write_err")
			log.Printf("WARN [ledger] 搬移镜像帧写败 %s——本键让位下拍重试: %v", x.acct, err)
			continue
		}
		if _, err := Post(ctx, r.pool, Entry{Kind: "acct_transfer", Venue: x.venue,
			Ccy: x.ccy, Amount: delta, AccountID: x.acct,
			SourceRef: evID, SourceTable: "md_account_events"}); err != nil {
			r.rej.Inc("write_err")
			log.Printf("WARN [ledger] 搬移腿写败 %s delta=%.4f——本键让位下拍重试: %v", x.acct, delta, err)
			continue
		}
		x.net = x.eq // 镜像后净额=实读——告警判据同拍见齐
		wlegs = append(wlegs, wleg{x.acct, delta, evID, compLegs[i]})
		log.Printf("[ledger] 搬移腿 %s USDT delta=%.4f（venue读 %.4f−账净 %.4f→%.4f）",
			x.acct, delta, x.eq, oldNet, x.net)
	}
	// R4：腿落账即 intent 结清证据——负腿（src 侧）先核销，正腿
	// （dst 侧/完成腿）后核销见已更新 srcSettled；完成腿定点核销
	// 指定 intent（transitCover 已验链序+额配对，不走分配序防并发
	// 同向互借）。
	for _, pass := range []int{0, 1} {
		for _, w := range wlegs {
			if (w.amount < 0) != (pass == 0) {
				continue
			}
			if w.compID > 0 {
				for i := range open {
					if open[i].id == w.compID {
						r.settleTransitLegID(ctx, &open[i], w.amount, w.ref, tol)
						break
					}
				}
				continue
			}
			r.settleTransitLeg(ctx, open, w.acct, w.amount, w.ref, tol)
		}
	}
	// R4 闭环收口：双侧结清 intent 翻 closed（stuck 已升件者补闭不
	// 重报——迟到证据如实销账）。
	r.closeTransitIntents(ctx, tol)
	// R4 滞留升件判=腿写/结清后重载 open 集——当拍结清者不误升，
	// 真滞留（含 stuck 补闭后仍欠侧者）逐笔升件。
	r.transitStuckCheck(ctx, r.openTransitIntents(ctx), tol)
}

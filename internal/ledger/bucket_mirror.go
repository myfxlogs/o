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
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"o/internal/platform/escpost"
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
	mirror := map[string]bool{}
	for _, a := range accts {
		if a.Venue == "okx" &&
			(a.SubType == "earn" || a.SubType == "funding" || a.SubType == "trading") {
			mirror[a.ID] = true
		}
	}
	if len(mirror) == 0 {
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
	transit := map[int]bool{}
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
		// O-53707 在途覆盖重修（O-53334 设计缺陷生产事故后——88 伪腿
		// gross$104 16分钟实证）：三钉同做——
		// ①预算核销化：额度=窗内 transfer 留痕 Σamt − 已记在途镜腿
		//   Σ|amount|（fin_cashflow transit=true 同侧同窗——腿即核销
		//   凭据 append-only，每拍不重载；覆盖一次即耗绝，exactly-once）；
		// ②方向与账户匹配：op 方向表钦定源户负差/目的户正差才可盖——
		//   earn_redeem=earn 负+funding 正、earn_deposit=funding 负+
		//   earn 正；trading 无任何 op 角色=MTM 噪声结构性不入（噪声
		//   振荡正负交替方向不配+无预算双保险）；未知 op=零覆盖
		//   fail-closed；
		// 无盖/超额孤差仍走 ledger_diff 告警径（真钱差形不被在途名吞）。
		budget := r.transitSideBudget(ctx, gkey)
		for _, c := range mem {
			x := &rs[c.idx]
			sign := 1.0
			if c.delta < 0 {
				sign = -1.0
			}
			avail := budget[sideKey{x.acct, sign}]
			if avail > 0 && math.Abs(c.delta) <= avail+tol {
				conserved[c.idx] = c.delta
				transit[c.idx] = true
				budget[sideKey{x.acct, sign}] = avail - math.Abs(c.delta)
				log.Printf("[ledger] 在途覆盖 %s delta=%.4f（%s侧预算 %.4f→%.4f 核销）",
					x.acct, c.delta, map[float64]string{1: "正", -1: "负"}[sign], avail, budget[sideKey{x.acct, sign}])
			} else {
				log.Printf("[ledger] 桶镜像守恒闸拒 %s——%s delta=%.4f 方向不配/预算竭（avail=%.4f）=真钱差嫌疑留差走 ledger_diff",
					gkey, x.acct, c.delta, avail)
			}
		}
	}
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
			"acct": x.acct, "eq": x.eq, "net": oldNet, "delta": delta,
			"transit": transit[i]})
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
			Ccy: x.ccy, Amount: delta, AccountID: x.acct, Transit: transit[i],
			SourceRef: evID, SourceTable: "md_account_events"}); err != nil {
			r.rej.Inc("write_err")
			log.Printf("WARN [ledger] 搬移腿写败 %s delta=%.4f——本键让位下拍重试: %v", x.acct, delta, err)
			continue
		}
		x.net = x.eq // 镜像后净额=实读——告警判据同拍见齐
		log.Printf("[ledger] 搬移腿 %s USDT delta=%.4f（venue读 %.4f−账净 %.4f→%.4f）",
			x.acct, delta, x.eq, oldNet, x.net)
	}
	r.transitStuckCheck(ctx, tol)
}

// sideKey 在途预算侧键（账户+方向——source 户负差/dest 户正差角色位）。
type sideKey struct {
	acct string
	sign float64
}

// transitOpDir 在途证据 op 方向表（O-53707②返修——生产 35796 链实证：
// earn_redeem=RedeemToTrading 开仓/网格赎回链（mover.go——赎回穿 funding
// 摆渡→trading 终户，funding 穿行段 venue 账单腿自抵如#11648/#11649
// 同刻±2.06）；earn_deposit=depositIdle 闲扫回存链反向 trading→earn。
// 表外 op（dcd_settle=binance 域/dcd_baseline/residual 族=非划转语义）
// 零覆盖 fail-closed）。
var transitOpDir = map[string][2]string{
	"earn_redeem":  {"earn", "trading"},
	"earn_deposit": {"trading", "earn"},
}

// transitSideBudget 在途侧预算（O-53707③返修——exactly-once 闭合+
// 链序约束）。三维构成：
//
//	负侧（源户）预算=Σ证据amt（该户任源角 op）−Σ负向完成腿——证据核销制：
//	  盖一次耗一绝，每拍不重载；
//	正侧（目的户）预算=上游源户负向累计消耗−本户正向累计消耗——**链序约束**：
//	  钱须先离源户（负侧消耗在账）才可言到目的户；trading MTM 噪声无上游
//	  消耗=零预算结构性不盖（噪声正反交替纵有证据在案亦不入——O-53334
//	  88腿事故形数学死亡）；
//	消耗=侧户**全** acct_transfer 腿按符号分档累计（transit 镜腿+守恒配对
//	  非transit镜腿+fin_venue_bill 账单腿同算——完成路径不问谁写，O-53707
//	  打回③「非transit镜腿/正常入账腿不扣」残盖洞闭）；T-0060 后停泊链
//	  无正常入账腿（earn_in/earn_out 停写在案），完成腿族=镜腿+账单腿。
//
// 严格加性不净值（反向腿不复原预算——自我纠正 reversal 腿计入对侧消耗，
// 有界漏损方向=欠盖告警非过盖吸噪，fail-safe 向）。读败=空图 fail-closed。
func (r *Runner) transitSideBudget(ctx context.Context, gkey string) map[sideKey]float64 {
	out := map[sideKey]float64{}
	venue, ccy, _ := strings.Cut(gkey, "/")
	evRows, err := r.pool.Query(ctx, `SELECT intent->>'op',
		COALESCE(sum((intent->>'amt')::float8),0)
		FROM fin_risk_decision WHERE reason='transfer' AND decision='allow'
		AND intent->>'venue'=$1 AND intent->>'ccy'=$2
		AND ts>now()-interval '24 hours' GROUP BY 1`, venue, ccy)
	if err != nil {
		log.Printf("WARN [ledger] 在途证据读败 %s——本组按无盖处理: %v", gkey, err)
		return out
	}
	defer evRows.Close()
	srcEv := map[string]float64{} // 源户证据累计（负侧预算底料）
	dstOf := map[string]string{}  // 源户→目的户链联（正侧上游查径）
	for evRows.Next() {
		var op string
		var amt float64
		if err := evRows.Scan(&op, &amt); err != nil || amt <= 0 {
			continue
		}
		dir, ok := transitOpDir[op]
		if !ok {
			continue // 未知 op 零覆盖 fail-closed
		}
		srcAcct := venue + ":" + dir[0]
		srcEv[srcAcct] += amt
		dstOf[srcAcct] = venue + ":" + dir[1]
	}
	// 消耗累计：同窗同 venue+ccy 全 acct_transfer 腿按户+符号分档
	//（transit 与否/何源概不区——完成路径中性）。
	negUse := map[string]float64{} // 户负向累计消耗
	posUse := map[string]float64{} // 户正向累计消耗
	coRows, err := r.pool.Query(ctx, `SELECT account_id, sign(amount),
		COALESCE(sum(abs(amount)),0) FROM fin_cashflow
		WHERE kind='acct_transfer'
		AND venue=$1 AND ccy=$2 AND ts>now()-interval '24 hours'
		GROUP BY 1,2`, venue, ccy)
	if err != nil {
		log.Printf("WARN [ledger] 在途核销读败 %s——保守按零预算处理: %v", gkey, err)
		return map[sideKey]float64{}
	}
	defer coRows.Close()
	for coRows.Next() {
		var acct string
		var sgn, used float64
		if err := coRows.Scan(&acct, &sgn, &used); err != nil {
			continue
		}
		if sgn < 0 {
			negUse[acct] += used
		} else {
			posUse[acct] += used
		}
	}
	// 负侧预算=证据−负向消耗；正侧预算=上游负向消耗−正向消耗（链序）。
	for srcAcct, ev := range srcEv {
		if b := ev - negUse[srcAcct]; b > 0 {
			out[sideKey{srcAcct, -1}] = b
		}
		dst := dstOf[srcAcct]
		if b := negUse[srcAcct] - posUse[dst]; b > 0 {
			out[sideKey{dst, 1}] = b
		}
	}
	return out
}

// transitStuckCheck 在途滞留升件（O-53707③钉：只算 source_table=
// 'md_account_events' AND transit=true 在途镜腿——守恒配对腿/fin_venue_bill
// 单边账/他源 acct_transfer 概不入集）。同 venue+ccy 净额=在途段挂账
// 未完（配对自抵零），最老腿过 24h 结算截止且净额超容差=滞留实锤升件
// （dedup 24h 同 scope；销案后续漂=新事证重升）。
func (r *Runner) transitStuckCheck(ctx context.Context, tol float64) {
	rows, err := r.pool.Query(ctx, `SELECT venue,ccy,sum(amount),min(ts)
		FROM fin_cashflow WHERE kind='acct_transfer'
		AND source_table='md_account_events' AND transit
		GROUP BY venue,ccy`)
	if err != nil {
		r.rej.Inc("recon_probe_failed")
		log.Printf("WARN [ledger] 在途滞留探测读败: %v", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var venue, ccy string
		var sum float64
		var oldest time.Time
		if err := rows.Scan(&venue, &ccy, &sum, &oldest); err != nil {
			continue
		}
		if math.Abs(sum) <= tol || time.Since(oldest) <= 24*time.Hour {
			continue
		}
		scope := fmt.Sprintf("transit_stuck_%s_%s", venue, ccy)
		note := fmt.Sprintf("在途结算滞留升件 %s/%s: 在途镜腿净额 %.4f 超容差 %.2f 且最老腿 %s 过 24h 结算截止窗——Earn 在途段挂账未完，定性归唤知会话",
			venue, ccy, sum, tol, oldest.Format("01-02 15:04"))
		if _, err := escpost.Insert(ctx, r.pool, "对账", scope, note, 24*time.Hour); err != nil {
			r.rej.Inc("write_err")
			log.Printf("WARN [ledger] transit_stuck 升件写败 %s: %v", scope, err)
		}
	}
}

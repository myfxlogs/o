package main

// hedge.go —— O-41030 BTC 挖矿对冲覆盖件（hedge overlay——非策略：
// 业主已挖出未卖出 BTC 库存中性化=OKX BTC-USDT-SWAP 永续空腿常驻
// 覆盖；不走 eval→paper→probe 生命周期无信号无 edge 宣称）。
// 钉死（spec 禁线机械化）：只对库存（目标=库存×hedge.ratio∈(0,1]
// 钦定缺省1.0，>1方向放大禁线fail-closed；超库存=投机空头永禁另设
// 防御闸复核）；常开覆盖（拆装只读库存账不读行情）；无库存不开仓
// （缺席/陈旧 fail-closed 跳拍）；歧态势律（传输败→ResolveOrderDetail
// 同 clOrdId 三分支定真态禁盲重试——目标驱动下拍自愈=天然幂等）。
// 库存账=ops_event 量表 ticket='mined_inventory' 手工报账行（spec①a
// 最简径；sem->>'btc_qty' 主读、note 'btc=<f>' 兜底；陈旧>inv_stale_h
// 跳拍）。仓簿记=venue_pos_beat 60s fin_venue_position 快照面现成在册
// 不重复；本件落 exec/gap/cost 三类量表行。资金费/手续费=fin_venue_
// bill→fin_cashflow bills 管道全量守恒既有（本件日摊行=inst 域 24h
// 聚合显式口径——O 同 inst 混入已在 note 标注非仓级归因）。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/trading/okxexec"
)

// hedgeVenue 再平衡执行窄缝（桩测注伪缝——生产=*okxexec.Client）。
// InstrumentMeta 不入缝（匿名 struct 无法签名化）——hedgeBeat 具象层
// 取 meta 传 hedgeOnce（一次拍一取，公开只读面零轮询病灶）。
type hedgeVenue interface {
	Positions(context.Context) ([]okxexec.Position, error)
	PlaceOrder(context.Context, okxexec.OrderParams) (json.RawMessage, error)
	ResolveOrderDetail(context.Context, string, string) (okxexec.OrderState, float64, float64, float64, string, error)
	AccountConfig(context.Context) (posMode, acctLv string, err error)
}

// hedgeMeta 乐器面（InstrumentMeta 拆字段——ctVal=1张base币量）。
type hedgeMeta struct{ ctVal, lotSz, minSz float64 }

var hedgeBTCRe = regexp.MustCompile(`btc=([0-9]+(?:\.[0-9]+)?)`)

// hedgeInventory 库存账最新行：qty(≥0)/报账时刻/是否在案。
// sem->>'btc_qty' 主读（机器可读钦定形）；note 'btc=<f>' 兜底（人工
// 手贴形）。行缺席=found=false；解析败/读败=err 上抛 fail-closed
// （读败≠无账——连接断不许被吞成「无库存」静默停对冲）。
func hedgeInventory(ctx context.Context, pool *pgxpool.Pool) (qty float64, ts time.Time, found bool, err error) {
	var sem, note *string
	if err = pool.QueryRow(ctx, `SELECT sem::text, note, ts FROM ops_event
		WHERE event='量表' AND ticket='mined_inventory' ORDER BY id DESC LIMIT 1`).
		Scan(&sem, &note, &ts); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, time.Time{}, false, nil
		}
		return 0, time.Time{}, false, fmt.Errorf("库存账读败: %w", err)
	}
	if sem != nil {
		var m map[string]any
		if jerr := json.Unmarshal([]byte(*sem), &m); jerr == nil {
			if v, ok := m["btc_qty"].(float64); ok {
				return v, ts, true, nil
			}
		}
	}
	if note != nil {
		if mm := hedgeBTCRe.FindStringSubmatch(*note); mm != nil {
			if v, perr := strconv.ParseFloat(mm[1], 64); perr == nil {
				return v, ts, true, nil
			}
		}
	}
	return 0, ts, true, fmt.Errorf("mined_inventory 行在案但 qty 不可解析（sem/note 双形皆败）")
}

// hedgeShortBTC 在持永续空仓折 BTC（pos<0=net 空；张数×ctVal）。
func hedgeShortBTC(pos okxexec.Position, ctVal float64) float64 {
	p, _ := strconv.ParseFloat(pos.Pos, 64)
	if p >= 0 {
		return 0
	}
	return -p * ctVal
}

// hedgeOnce 单拍：库存→目标→现仓差→阈内免动/阈外调仓→缺口告警+
// 日摊成本行。venue 读败=err 上抛归 beat 自报位；业务拒因=log+nil
// （下拍按最新真值重判——目标驱动幂等）。
func hedgeOnce(ctx context.Context, pool *pgxpool.Pool, cfg *config.Client,
	venue hedgeVenue, instID string, meta hedgeMeta) error {
	inv, invTs, found, err := hedgeInventory(ctx, pool)
	if err != nil {
		return err
	}
	if !found {
		log.Printf("[hedge] 库存账缺席——跳拍不动仓（spec 无库存不开仓）")
		return nil
	}
	staleH, err := cfg.GetFloat("hedge.inv_stale_h")
	if err != nil {
		return fmt.Errorf("hedge.inv_stale_h 键不可读: %w", err)
	}
	if time.Since(invTs).Hours() > staleH {
		log.Printf("[hedge] 库存账陈旧 %.1fh>%gh——跳拍不动仓", time.Since(invTs).Hours(), staleH)
		return nil
	}
	if inv < 0 {
		log.Printf("[hedge] 库存账负值 %.6f——非法跳拍", inv)
		return nil
	}
	ratio, err := cfg.GetFloat("hedge.ratio")
	if err != nil {
		return fmt.Errorf("hedge.ratio 键不可读: %w", err)
	}
	if ratio <= 0 || ratio > 1 {
		// spec 禁线「禁比例超100%方向放大」——ratio>1=反向投机配置错，
		// fail-closed 跳拍不动仓（热改键自愈，不告警不静默成交）。
		log.Printf("[hedge] ratio=%.3f 越界(0,1]——方向放大禁线，跳拍不动仓", ratio)
		return nil
	}
	target := inv * ratio
	poss, err := venue.Positions(ctx)
	if err != nil {
		return fmt.Errorf("positions 读败: %w", err)
	}
	posMode, _, err := venue.AccountConfig(ctx)
	if err != nil {
		return fmt.Errorf("account config 读败: %w", err)
	}
	dual := posMode == "long_short_mode"
	var curPos *okxexec.Position
	for i := range poss {
		if poss[i].InstID == instID && poss[i].InstType == "SWAP" {
			// 双向户：posSide=short 行才是对冲腿（pos 恒正非负号，long 行
			// 独立腿不阻对冲不共享——卖空腿不动多头）;
			// net 户：pos<0=净空仓（pos>0=共享多头腿跳拍不碰）。
			if poss[i].PosSide == "long" {
				continue
			}
			curPos = &poss[i]
		}
	}
	shortBTC := 0.0
	if curPos != nil {
		p, _ := strconv.ParseFloat(curPos.Pos, 64)
		if !dual && p > 0 {
			// net 模式共享腿：净多仓在持=O/手动多头占用同 inst——卖单
			// 会先吃多头再开空=动别人仓，跳拍不碰（多头消失自愈）。
			log.Printf("[hedge] %s 净多仓在持 pos=%.4f——共享腿不碰多头跳拍", instID, p)
			return nil
		}
		if dual {
			shortBTC = p * meta.ctVal
		} else {
			shortBTC = hedgeShortBTC(*curPos, meta.ctVal)
		}
	}
	minDiff, err := cfg.GetFloat("hedge.min_diff_btc")
	if err != nil {
		return fmt.Errorf("hedge.min_diff_btc 键不可读: %w", err)
	}
	if v := meta.minSz * meta.ctVal; v > minDiff {
		minDiff = v // venue 最小可交易量下限并入阈（防 sub-minSz 抖动单）
	}
	diff := target - shortBTC
	adjusted := false
	if diff > minDiff || diff < -minDiff {
		adjusted = hedgeAdjust(ctx, pool, venue, instID, meta, diff, inv, ratio, shortBTC, dual)
	}
	return hedgeBeatTail(ctx, pool, cfg, instID, inv, ratio, shortBTC, adjusted)
}

// hedgeAdjust 调一腿：diff>0=加空卖/diff<0=减空买回 ReduceOnly 必置
// （防反向新开）。防御闸=卖侧 cur+本单≤inv×ratio+ε 复核（目标导出已
// 保证，闸防未来改动穿透）。clOrdId=hdge-<ns> 每次尝试唯一；传输败→
// ResolveOrderDetail 同 clOrdId 三分支，live/part=下拍按目标差自愈
// 不补单。返回=true=本拍已有调仓腿在途/已成（缺口告警让位一拍）。
func hedgeAdjust(ctx context.Context, pool *pgxpool.Pool, venue hedgeVenue,
	instID string, meta hedgeMeta, diff, inv, ratio, shortBTC float64, dual bool) bool {
	side := "sell"
	qtyBTC := diff
	ro := false
	posSide := ""
	if diff < 0 {
		side, qtyBTC, ro = "buy", -diff, true
	}
	if dual {
		posSide = "short" // 坑处置:双向户开仓腿 posSide 必带——空省=51000
		// posSide error（生产实勘;net 户 omitempty 空省——T-0040 钉死表）
	}
	contracts := float64(int64(qtyBTC/meta.ctVal/meta.lotSz)) * meta.lotSz
	if contracts < meta.minSz {
		log.Printf("[hedge] 调仓量 %.6fBTC→%.4f张<minSz %.4f——跳腿（阈内抖守）", qtyBTC, contracts, meta.minSz)
		return false
	}
	if side == "sell" && shortBTC+contracts*meta.ctVal > inv*ratio+1e-9 {
		_, _ = pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
			VALUES('探测席','量表','hedge_gate',$1)`,
			fmt.Sprintf("hedge 防御闸拒动：cur %.6f+本单 %.6f > 库存 %.6f×ratio %.3f=%.6f——投机空头永禁", shortBTC, contracts*meta.ctVal, inv, ratio, inv*ratio))
		return false
	}
	clOrdID := fmt.Sprintf("hdge%d", time.Now().UnixNano()) // 坑处置:OKX clOrdId 只收英数≤32——连字符=51000(KB okx-clordid-charset-alnum-only 在册再造,hdge<ns> 对 mgo/mgc 族形)
	if _, err := venue.PlaceOrder(ctx, okxexec.OrderParams{
		InstID: instID, TdMode: "cross", Side: side, OrdType: "market",
		Sz: strconv.FormatFloat(contracts, 'f', -1, 64), ClOrdID: clOrdID,
		PosSide: posSide, ReduceOnly: ro}); err != nil {
		st, _, _, _, _, rerr := venue.ResolveOrderDetail(ctx, instID, clOrdID)
		if rerr == nil && (st == okxexec.StateFilled || st == okxexec.StateLive) {
			hedgeExecRow(ctx, pool, instID, side, contracts*meta.ctVal, clOrdID, fmt.Sprintf("transport_err_but_%s", st))
			return true
		}
		log.Printf("[hedge] %s 下单败 clOrdId=%s err=%v 定态=%v/%v——下拍按目标差自愈", side, clOrdID, err, st, rerr)
		hedgeExecRow(ctx, pool, instID, side, contracts*meta.ctVal, clOrdID, fmt.Sprintf("order_rej err=%v state=%s", err, st))
		return false
	}
	st, avgPx, fillSz, fee, feeCcy, rerr := venue.ResolveOrderDetail(ctx, instID, clOrdID)
	state := string(st)
	if rerr != nil {
		state = "resolve_err"
	} else if st == okxexec.StateFilled {
		state = fmt.Sprintf("filled_avg%.2f_fill%.4f", avgPx, fillSz)
	}
	hedgeExecRow(ctx, pool, instID, side, fillSz*meta.ctVal, clOrdID,
		fmt.Sprintf("%s fee=%.4f%s", state, fee, feeCcy))
	return st != okxexec.StateAbsent
}

// hedgeBeat 环主件（marginBeat 同款——okcli=nil 凭据缺席整环让位；
// 首拍即跑此后 cfg 拍距）。instID/拍距/阈全走 app_config 热启。
func hedgeBeat(ctx context.Context, pool *pgxpool.Pool, cfg *config.Client, okcli *okxexec.Client) {
	if okcli == nil {
		return
	}
	ivl, err := cfg.GetFloat("hedge.beat_ivl_s")
	if err != nil || ivl <= 0 {
		log.Printf("[hedge] beat_ivl_s 键缺/非正——环让位: %v", err)
		return
	}
	instID, err := cfg.GetString("hedge.inst_id")
	if err != nil || instID == "" {
		log.Printf("[hedge] inst_id 键缺——环让位: %v", err)
		return
	}
	tk := time.NewTicker(time.Duration(ivl) * time.Second) // sched-exempt-ok：再平衡=目标差驱动的仓位维护拍（marginBeat 同例会话内拍；对冲腿无推送事件可订——目标态在 ops_event 库存账+venue Positions 快照，两源皆轮询读面）
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
		}
		// O-50409 库存自动推导拍前段：venue 实读写 mined_inventory 行
		// 再走 hedgeOnce 读行（消费契约零改）——凭据缺席/读败=不写行
		// 下拍重试，存量行陈旧自然让 hedge 停手 fail-closed。
		bcli, berr := binanceClientFor(ctx, pool)
		switch {
		case errors.Is(berr, errBinanceNoVenue):
			// venue 未接入=推导面不启零行让位（同 hedge 库存缺席语义）
		case berr != nil:
			log.Printf("[hedge] 库存推导凭据解算败（下拍重试）: %v", berr)
		default:
			if derr := deriveInventory(ctx, pool, bcli); derr != nil {
				log.Printf("[hedge] 库存推导败（下拍重试）: %v", derr)
			}
		}
		metaRaw, merr := okcli.InstrumentMeta(ctx, "SWAP", instID)
		if merr != nil {
			log.Printf("[hedge] instruments 读败本拍让位: %v", merr)
			continue
		}
		meta := hedgeMeta{ctVal: metaRaw.CtVal, lotSz: metaRaw.LotSz, minSz: metaRaw.MinSz}
		if meta.ctVal <= 0 || meta.lotSz <= 0 || meta.minSz <= 0 {
			log.Printf("[hedge] instruments 面值非法 ctVal=%v lotSz=%v minSz=%v——本拍让位", meta.ctVal, meta.lotSz, meta.minSz)
			continue
		}
		if err := hedgeOnce(ctx, pool, cfg, okcli, instID, meta); err != nil {
			log.Printf("[hedge] 拍败（下拍重试）: %v", err)
		}
	}
}

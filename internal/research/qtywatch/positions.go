package qtywatch

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"o/internal/platform/escpost"
)

// positions.go —— O-100010④ SWAP 持仓面对账臂：币量向量（venue.go
// 五分量）结构性不含衍生品敞口——对冲组现货腿入量、SWAP 腿不产生
// 基币现金流，两侧同基=对敲净额天然成立但**裸仓/错配仓结构性隐身**。
// 本臂补持仓面：venue /account/positions 实读 signed 合约量 vs
// 账本在持声明合约量，逐 instId 对拍，差超阈升件。
//
// 账本侧三源（同一 venue 实读的不同登记面——防双计边界钉死）：
//   ① O 在持：state='open' 执行的 filled '-SWAP' 腿净 signed sz
//     （买正卖负=合约敞口；平仓 exec 闭后不入——敞口已了；
//     unattributed/残腿 exec 如 CRML#1360 型=open 态照计=账本真
//     声明，venue 无对应仓=真分歧由本臂照报不替账本销账）；
//   ② 册外仓 fin_external_position state='open'——venue 实仓而
//     fin_position 无记录者（O-69300 册——dir 归一 signed）；
//   ③ fin_venue_position **不并入**——与②同拍同集同源镜像
//     （venuePosOnce 单拍双写，O-33207/O-69300 双册），两表同
//     取=双计假差，取②单源（schema 更全带 dedup/state 机）。
//
// 单位面：venue pos=合约（张）与腿 sz=合约同基——不换算 ctVal
// （同 instId 两侧同合约定义，ctVal 漂移不伤对拍）；leg sz_unit
// 全谱='contract' 实证在案，异量纲腿若现身=差值自显形。

// posEPS 持仓合约量零阈——合约可为小数（5.98 实证），最小手数
// ≥0.01，1e-6 阈下任何真实持仓差必超。
const posEPS = 1e-6

// posMeta 持仓元数据（instType/notionalUsd——升件 note 机读段）。
type posMeta struct {
	instType string
	notional string
}

// venuePosQty venue 持仓面 {instId: signed 合约量}+元数据——
// posSide 归一镜像 extDir 判据（long/short 直取取绝对值、net/空
// 按 pos 符号直给）；同 instId 多行（hedge 模式双侧/多仓）合并
// 净额=净敞口口径。零仓行跳（venue 全枚举含平仓残行同
// venue_pos_beat 判例）。读败=err 上抛——部分枚举=假差成批
// fail-closed 同 venueQty 判例。
func (r *Runner) venuePosQty(ctx context.Context) (map[string]float64,
	map[string]posMeta, error) {

	out := map[string]float64{}
	meta := map[string]posMeta{}
	raw, err := r.get.Get(ctx, "/api/v5/account/positions")
	if err != nil {
		return nil, nil, fmt.Errorf("account/positions: %w", err)
	}
	var rows []struct {
		InstID      string `json:"instId"`
		InstType    string `json:"instType"`
		Pos         string `json:"pos"`
		PosSide     string `json:"posSide"`
		NotionalUsd string `json:"notionalUsd"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, nil, fmt.Errorf("account/positions parse: %w", err)
	}
	for _, p := range rows {
		inst := strings.ToUpper(strings.TrimSpace(p.InstID))
		if inst == "" {
			continue
		}
		v, perr := strconv.ParseFloat(strings.TrimSpace(p.Pos), 64)
		if perr != nil || v == 0 {
			continue
		}
		var sq float64
		switch strings.ToLower(strings.TrimSpace(p.PosSide)) {
		case "long":
			sq = math.Abs(v)
		case "short":
			sq = -math.Abs(v)
		default:
			sq = v // net/空=venue 符号直给（net pos 负=空）
		}
		out[inst] += sq
		if _, ok := meta[inst]; !ok {
			meta[inst] = posMeta{instType: p.InstType, notional: p.NotionalUsd}
		}
	}
	return out, meta, nil
}

// ledgerPosQty 账本持仓面 {instId: signed 合约量}——O 在持 exec 腿
// 净额+册外仓册净额合计（fin_venue_position 同集镜像不取——见
// 件头③防双计边界）。读败任一源=整读败上抛（部分向量=假差成批
// fail-closed 同 venueQty/ledgerQty 判例）。
func (r *Runner) ledgerPosQty(ctx context.Context) (map[string]float64, error) {
	out := map[string]float64{}

	// 源① O 在持 exec 腿：state='open'/'legged' 执行的 filled
	// '-SWAP' 腿——买正卖负合计=未平合约敞口。'closed' exec 敞口
	// 已了不入；'failed'/'rolled_back' 终态不入；'ambiguous' 歧态
	// 走本席位既有裁决径不入本臂（避免与歧态裁决双通道抢报——
	// 其 venue 真值分歧由歧态件处置）。
	// simdrill 演习腿 venue 列记目标场标签（'okx'）但实结算簿=
	// 'sim'（clOrdID 'ph' 前缀+fin_cashflow venue='sim' 实证）——
	// 不剔=幻影敞口假差（exec#1881 型）；剔法同 venueFlatOrphans
	// 判例=fin_strategy.template_ref NOT LIKE 'simdrill%'。
	rows, err := r.fin.Query(ctx, `SELECT l.inst_id,
		COALESCE(SUM(CASE WHEN upper(l.side) IN ('BUY','LONG')
			THEN l.sz ELSE -l.sz END),0)
		FROM fin_order_leg l
		JOIN fin_execution e ON e.id=l.execution_id
		JOIN fin_strategy s ON s.id=e.strategy_ref
		WHERE l.venue='okx' AND e.state IN ('open','legged')
		  AND l.state='filled' AND l.inst_id LIKE '%-SWAP'
		  AND s.template_ref NOT LIKE 'simdrill%'
		GROUP BY l.inst_id`)
	if err != nil {
		return nil, fmt.Errorf("open exec 腿聚合: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var inst string
		var q float64
		if err := rows.Scan(&inst, &q); err != nil {
			return nil, fmt.Errorf("open exec 腿扫败: %w", err)
		}
		out[strings.ToUpper(inst)] += q
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("open exec 腿行读败: %w", err)
	}
	rows.Close()

	// 源② 册外仓 fin_external_position state='open'——dir='short'
	// 取负（pos 原值 venue 符号不可尽信——dir 为 extDir 归一权威，
	// ABS 归一防 net 模式负值双负）。fin_venue_position 同集镜像
	// 不取（件头③）。
	erows, err := r.fin.Query(ctx, `SELECT inst_id,
		COALESCE(SUM(CASE WHEN dir='short' THEN -ABS(pos) ELSE ABS(pos) END),0)
		FROM fin_external_position
		WHERE venue='okx' AND state='open' GROUP BY inst_id`)
	if err != nil {
		return nil, fmt.Errorf("册外仓聚合: %w", err)
	}
	defer erows.Close()
	for erows.Next() {
		var inst string
		var q float64
		if err := erows.Scan(&inst, &q); err != nil {
			return nil, fmt.Errorf("册外仓扫败: %w", err)
		}
		out[strings.ToUpper(inst)] += q
	}
	if err := erows.Err(); err != nil {
		return nil, fmt.Errorf("册外仓行读败: %w", err)
	}
	return out, nil
}

// posEsc 判据③：持仓面 venue↔ledger 合约量差——|Δ|>posEPS 升件
// （escpost 对账域唯一写径同 diffEsc 判例；note 载 venue/ledger
// signed 量+instType/notional 机读段——合约量同基直比不估价）。
func (r *Runner) posEsc(ctx context.Context, vpos map[string]float64,
	meta map[string]posMeta, lpos map[string]float64) {

	set := map[string]bool{}
	for k := range vpos {
		set[k] = true
	}
	for k := range lpos {
		set[k] = true
	}
	var keys []string
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, inst := range keys {
		v, l := vpos[inst], lpos[inst]
		diff := v - l // venue−ledger（正=venue 有仓账本无声明=册外/漏记嫌疑；负=账本有声明 venue 无=残腿/未平嫌疑）
		if math.Abs(diff) <= posEPS {
			continue
		}
		sgn := "+"
		if diff < 0 {
			sgn = "-"
		}
		note := fmt.Sprintf("持仓差 venue=%s ledger=%s diff=%s%s 合约(张) instType=%s notionalUsd=%s——衍生品敞口 venue↔ledger 对拍：币量向量不含 SWAP 腿本臂补盲",
			qtyFmt(v), qtyFmt(l), sgn, qtyFmt(math.Abs(diff)),
			meta[inst].instType, meta[inst].notional)
		scope := fmt.Sprintf("qtywatch_pos_%s", inst)
		if _, err := escpost.Insert(ctx, r.fin, "对账", scope, note, 24*time.Hour); err != nil {
			// 升件写败=观测面降级——log 续拍不炸（diffEsc 同判例
			// 但本臂经 rejects 计数面——写败不静默）。
			r.rej.Inc("esc_write")
		}
	}
}

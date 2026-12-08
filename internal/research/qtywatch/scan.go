package qtywatch

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"o/internal/platform/escpost"
)

// stableCcy 稳定币集（qty≈USD 本位——venue_qty.go stableCcyNAV 同集
// 语义镜像；isBaseCCY 只认 USDT/USD 两键，本臂对照面取三键全归
// 本位判差直给容差）。
var stableCcy = map[string]bool{"USDT": true, "USDC": true, "USD": true}

// diffEsc 判据①：venue↔ledger 币量差超阈升件（对账域 escpost
// 唯一写径——只述事实不闸不修）。判据序镜像 recon_acct.go:178-199：
// qty 豁免先扣币量空间→残量 rq≈0 跳→priced 折价对 USD 阈+静态
// 豁免→无价 fail-closed 照报（无价≠静默同判例）。本臂阈值=
// research.qtywatch.diff_usd（缺省 $2）——recon tol 是对账本体
// 判据，本臂观测面独立阈值防双闸抢报。
func (r *Runner) diffEsc(ctx context.Context, vqty, lqty, qex, uex,
	px map[string]float64, p params) {

	ccys := map[string]bool{}
	for c := range vqty {
		ccys[c] = true
	}
	for c := range lqty {
		ccys[c] = true
	}
	var keys []string
	for c := range ccys {
		if math.Abs(vqty[c]-lqty[c]) > p.qtyEPS || math.Abs(vqty[c]) > p.qtyEPS ||
			math.Abs(lqty[c]) > p.qtyEPS {
			keys = append(keys, c)
		}
	}
	sort.Strings(keys)
	for _, ccy := range keys {
		v, l := vqty[ccy], lqty[ccy]
		diff := v - l // venue−ledger（正=venue 多持=账外来源嫌疑；负=账面有量 venue 无=丢币嫌疑）
		rq := math.Abs(diff) - qex[ccy]
		if rq <= p.qtyEPS*math.Max(math.Abs(v), math.Abs(l)) {
			continue // 币量豁免后残量≈0
		}
		sign := "+"
		if diff < 0 {
			sign = "-"
		}
		var usd float64
		var priced bool
		if stableCcy[ccy] {
			usd, priced = rq, true // 稳定币量≈USD 本位直给
		} else if pxv, ok := px[ccy]; ok && pxv > 0 {
			usd, priced = rq*pxv, true
		}
		over := false
		if priced {
			over = usd > p.diffUSD+uex[ccy]
		} else {
			over = true // 无鲜价 fail-closed 照报（无价≠静默——观测面
			// 报币量不估美元，同 diffOut 纪律）
		}
		if !over {
			continue
		}
		note := fmt.Sprintf("币量差 venue=%s ledger=%s diff=%s%s qty_exempt=%.8g usd_exempt=%.4g",
			qtyFmt(v), qtyFmt(l), sign, qtyFmt(rq), qex[ccy], uex[ccy])
		if priced {
			note += fmt.Sprintf(" ≈$%.2f(阈 $%.2f)", usd, p.diffUSD)
		} else {
			note += " 无鲜价(照报不估)"
		}
		note += "——venue→ledger 反向枚举盲面件：账本零足迹币/册外来源/挂账缺口显形；对账本体 recon 白名单外面"
		scope := fmt.Sprintf("qtywatch_diff_%s_%s", "okx", ccy)
		if _, err := escpost.Insert(ctx, r.fin, "对账", scope, note, 24*time.Hour); err != nil {
			log.Printf("WARN [qtywatch] 升件写败 %s: %v", scope, err)
		}
	}
}

// costMissSet 成本缺失币集：venue 持量>eps 且腿账 covered 不足——
// zeroCostQty=venueQty−covered（腿账外数量=零成本来源，业主裁 Q3
// 贡献 0 同语义；成本缺席币 covered=0=全量零成本）。返回
// map[ccy]zeroCostQty。
func costMissSet(vqty map[string]float64, cost map[string]spotCost,
	p params) map[string]float64 {
	out := map[string]float64{}
	for ccy, v := range vqty {
		if stableCcy[ccy] || math.Abs(v) <= p.qtyEPS {
			continue // 稳定币=报价单位非「零成本币」语义件——USDT 正常
			// 进出永远 zc=全量会把保证金波动全报成异动=噪声源结构性排除
		}
		var covered float64
		if c, ok := cost[ccy]; ok {
			covered = c.covered
		}
		zc := math.Abs(v) - covered
		if zc > p.qtyEPS {
			out[ccy] = zc
		}
	}
	return out
}

// moveEsc 判据②：成本缺失币数量异动告警——售出/增持被静默时显形。
// 基线=本臂上拍量表快照 venue 向量；阈=priced 折 USD>move_usd 或
// 无价相对>move_rel（零成本币正常波动不误报——阈值证同 spec 验收
// ③）；首拍无基线=只建快照不告警（基线建立拍不报）。
func (r *Runner) moveEsc(ctx context.Context, vqty map[string]float64,
	cost map[string]spotCost, px map[string]float64, p params,
	prev map[string]float64) {

	cm := costMissSet(vqty, cost, p)
	if len(cm) == 0 {
		return
	}
	var keys []string
	for ccy := range cm {
		keys = append(keys, ccy)
	}
	sort.Strings(keys)
	for _, ccy := range keys {
		cur := vqty[ccy]
		old, hasPrev := prev[ccy]
		if !hasPrev {
			continue // 基线缺席=首拍/新币——不告警（快照照写）
		}
		d := cur - old
		if math.Abs(d) <= p.qtyEPS {
			continue
		}
		over := false
		var usd float64
		var priced bool
		if pxv, ok := px[ccy]; ok && pxv > 0 && !stableCcy[ccy] {
			usd, priced = math.Abs(d)*pxv, true
			over = usd > p.moveUSD
		} else {
			den := math.Max(math.Abs(old), math.Abs(cur))
			if den <= p.qtyEPS {
				den = 1 // 双侧近零→任意异动=相对无穷大→照报
			}
			over = math.Abs(d)/den > p.moveRel
		}
		if !over {
			continue
		}
		sgn := "-"
		if d > 0 {
			sgn = "+"
		}
		note := fmt.Sprintf("零成本币异动 ccy=%s prev=%s cur=%s Δ=%s%s zero_cost≈%s",
			ccy, qtyFmt(old), qtyFmt(cur), sgn, qtyFmt(math.Abs(d)), qtyFmt(cm[ccy]))
		if priced {
			note += fmt.Sprintf(" ≈$%.2f(阈 $%.2f)", usd, p.moveUSD)
		} else {
			note += fmt.Sprintf(" 相对阈 %.0f%%", p.moveRel*100)
		}
		note += "——成本缺失币（腿账 covered 不足=空投/未入账来源）数量异动：售出/增持静默面显形"
		scope := fmt.Sprintf("qtywatch_costmiss_%s_%s", "okx", ccy)
		if _, err := escpost.Insert(ctx, r.fin, "对账", scope, note, 24*time.Hour); err != nil {
			log.Printf("WARN [qtywatch] 成本缺失升件写败 %s: %v", scope, err)
		}
	}
}

// prevSnapshot 上拍量表快照 venue 向量（ops_event 量表行 JSON——
// self_state/dcd_live 指纹同例零新表；读败=空基线不炸拍）。
func (r *Runner) prevSnapshot(ctx context.Context) map[string]float64 {
	out := map[string]float64{}
	var note string
	err := r.fin.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE seat='research/qtywatch' AND event='量表' AND ticket='qtywatch_okx'
		ORDER BY id DESC LIMIT 1`).Scan(&note)
	if err != nil {
		return out // 首拍/读败=空基线（moveEsc hasPrev 判据兜底）
	}
	var snap struct {
		VQ map[string]float64 `json:"vqty"`
	}
	if json.Unmarshal([]byte(note), &snap) != nil {
		return out
	}
	return snap.VQ
}

// snapshot 本拍量表落账（{ccy:qty} venue 向量全量+拍元数据——
// moveEsc 下拍基线源；只述事实零处置语义同 opp_surface 判例）。
func (r *Runner) snapshot(ctx context.Context, vqty map[string]float64) error {
	body := map[string]any{
		"v":    "1",
		"ts":   time.Now().UTC().Format(time.RFC3339),
		"vqty": vqty,
		"note": "qtywatch_okx venue全币种快照——下拍成本缺失币异动基线+对账面留痕",
	}
	// vqty JSON 键序不定无碍（map 序列化自排序）——量小直写。
	note, err := json.Marshal(body)
	if err != nil {
		return err
	}
	_, err = r.fin.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('research/qtywatch','量表','qtywatch_okx',$1)`, string(note))
	if err != nil {
		r.rej.Inc("snapshot_write")
	}
	return err
}

// qtyFmt 币量格式（diff_px.go qtyFmt 同规——≤8 位小数去尾零；
// 币量永不冠 $；符号保留——prev/cur 显负值如实）。
func qtyFmt(v float64) string {
	s := strconv.FormatFloat(v, 'f', 8, 64)
	s = strings.TrimRight(s, "0")
	s = strings.TrimSuffix(s, ".")
	if s == "" || s == "-0" {
		return "0"
	}
	return s
}

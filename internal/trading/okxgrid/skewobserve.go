// skewobserve.go —— 网格库存 skew 代理 observe 影子档（工单O-54607；
// 链 O-54604 机制实证#55259→O-54605 反事实判词档③→本票落地第一棒）。
//
// venue 原生 bot 挂单量不可触——skew 落点=判决环决策层非挂单层；本票唯一
// 行为=度量+假想动作记账（observe 档），tighten/flatten 两档只注册键
// 不实现——假想动作只记不执。EV=保险形非 alpha（54605 判词边界锚）。
package okxgrid

import (
	"context"
	"fmt"
	"log"
	"strings"
)

// skewTier 偏离档位（蓝本 §3.1 分级语义——非 HB 连续 skew 的离散化）。
type skewTier int

const (
	tierIn      skewTier = iota // 带内——现状判据不动
	tierOver                    // dev>band——若 tighten：禁加仓方向+收割阈下调
	tierExtreme                 // dev>2×band——若 flatten：提前平判候选
	tierUnder                   // dev<−band——轻配对侧（对称记录，假想同 tighten 对侧）
)

// skewDev 库存偏离度：I=cb×px（基币库存市值），T=invest×target，dev=(I−T)/T。
// 任一入参缺/非正=fail-closed 不可判（短窗 bot/缺快照不度量不虚构）。
func skewDev(invest, target, cb, px float64) (dev float64, ok bool) {
	t := invest * target
	if invest <= 0 || target <= 0 || cb <= 0 || px <= 0 || t <= 0 {
		return 0, false
	}
	return (cb*px - t) / t, true
}

func skewTierOf(dev, band float64) skewTier {
	switch {
	case dev > 2*band:
		return tierExtreme
	case dev > band:
		return tierOver
	case dev < -band:
		return tierUnder
	default:
		return tierIn
	}
}

// hypo 假想动作文案——只记不执（档位语义对拍蓝本 §3.1 三级）。
func (t skewTier) hypo() string {
	switch t {
	case tierOver:
		return "假想:禁加仓方向(禁scale判)+收割阈下调——若action=tighten·observe只记不执"
	case tierExtreme:
		return "假想:提前平判候选(库存浮亏实现闸)——若action=flatten·observe只记不执"
	case tierUnder:
		return "假想:轻配对侧对称收紧——若action=tighten·observe只记不执"
	default:
		return "假想:无动作(带内)"
	}
}

// skewObserve 每拍每 bot——dev 越带翻转/档位变才落行（节流：同态不重刷）。
// 读败/写败记日志不阻判决主径（旁路语义：观察失明≠钱径故障）。
func (r *Runner) skewObserve(ctx context.Context, botID int64, algoID, inst string, s snapRow) {
	target, _ := r.cfg.GetFloat("grid.inventory.target_base_pct")
	band, _ := r.cfg.GetFloat("grid.inventory.band_pct")
	action, _ := r.cfg.GetString("grid.inventory.action")
	if target <= 0 || band <= 0 {
		return // 键缺=档未种——fail-closed 不度量（非故障不告警）
	}
	if action == "" {
		action = "observe"
	}
	dev, ok := skewDev(s.invest, target, s.baseSz, s.runPx)
	if !ok {
		return // 缺快照/零库存——不虚构度量
	}
	tier := skewTierOf(dev, band)
	// 节流：同 bot 上一量表行同档不重落（重启后读账续判非内存态——幂等跨进程）。
	var last string
	if err := r.pool.QueryRow(ctx,
		`SELECT note FROM ops_event WHERE ticket='grid_skew_observe'
		   AND note LIKE $1 ORDER BY id DESC LIMIT 1`,
		fmt.Sprintf("bot#%d %%", botID)).Scan(&last); err == nil {
		if strings.Contains(last, fmt.Sprintf("tier=%s", tierKey(tier))) {
			return // 同态——不重复落行
		}
	}
	ref := ""
	if tier == tierOver || tier == tierExtreme {
		ref = " ref=54605(cf收敛锚:0.9d内|dev|<0.05)"
	}
	note := fmt.Sprintf("bot#%d algo=%s inst=%s dev=%+.3f tier=%s action=%s 库=%.2f T=%.2f %s%s",
		botID, algoID, inst, dev, tierKey(tier), action, s.baseSz*s.runPx, s.invest*target, tier.hypo(), ref)
	if _, err := r.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES('okxgrid','量表','grid_skew_observe',$1)`, note); err != nil {
		log.Printf("[okxgrid] skew observe 量表写败: %v", err)
		return
	}
	log.Printf("[okxgrid] bot#%d skew observe: dev=%+.3f tier=%s", botID, dev, tierKey(tier))
}

func tierKey(t skewTier) string {
	switch t {
	case tierOver:
		return "over"
	case tierExtreme:
		return "extreme"
	case tierUnder:
		return "under"
	default:
		return "in"
	}
}

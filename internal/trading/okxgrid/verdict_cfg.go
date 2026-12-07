// verdict_cfg.go —— 判决环判据集装载（verdict.go 拆出——check-lines
// 棘轮：verdict.go 判词+判官+拍体主体留本件，cfg 装载面独立）。
package okxgrid

import (
	"context"

	"o/internal/portfolio/evladder"
)

// verdictCfg 判据集（dm 键机器自调——业主令「判据 O 自行判断」钦定域）。
type verdictCfg struct {
	stopFrac      float64 // total_pnl ≤ -stopFrac×investment = 亏穿线
	stopPatienceH float64 // 亏穿持续窗（快照全穿才算）
	stopWarmupH   float64 // 判官热身——新单不判死
	scaleMinAgeH  float64
	scaleAprMin   float64 // 网格 APR 判据（grid_profit/invest/龄×365d）
	scaleFloatMax float64 // 浮亏界（float ≥ -frac×investment）
	scaleSize     float64
	aggCap        float64 // 聚合投入帽（机器线内护栏）
	maxParallel   int
	harvestMin    float64
	harvestCoolS  float64
	enabled       bool
	bandEnabled   bool    // 破带判官独立开关（缺省 false——启用即对在飞 bot 生效，启用前须与最新持仓处置裁定对账）
	bandDepth     float64 // 界外深度阈（相对界价行进幅，缺省0.01=1%）
	bandConfirms  int     // 持续确认=近 N 根已确认 1D 收盘全在界外（缺省2）
	bandBaseFrac  float64 // 存货阈=基币市值/(基币+计价币)占估值下限（缺省0.3）
	scaleMinTier  int     // O-70510：判加阶梯档下限（okxgrid.scale_min_tier 档名→序数，缺省 live_small）
}

func (r *Runner) verdictCfg(ctx context.Context) verdictCfg {
	f := func(k string, d float64) float64 {
		if v, err := r.cfg.GetFloat(k); err == nil && v > 0 {
			return v
		}
		return d
	}
	en := true
	if v, err := r.cfg.GetBool("okxgrid.verdict_enabled"); err == nil && !v {
		en = false
	}
	// 破带判官独立闸（工单O-62131）：缺省 false——机制先落、启用=dm
	// 显式放行。在飞 bot 一旦启用即按判据评估（深度+持续+存货三全
	// 满足→回收形停），启用前须与最新仓位处置裁定对账。
	bandEn := false
	if v, err := r.cfg.GetBool("okxgrid.band_blown_enabled"); err == nil && v {
		bandEn = true
	}
	bandN := 2
	if v, err := r.cfg.GetFloat("okxgrid.band_blown_d1_confirms"); err == nil && v >= 1 {
		bandN = int(v)
	}
	return verdictCfg{
		stopFrac: f("okxgrid.stop_loss_frac", 0.15), stopPatienceH: f("okxgrid.stop_patience_h", 72),
		stopWarmupH: f("okxgrid.stop_warmup_h", 24), scaleMinAgeH: f("okxgrid.scale_min_age_h", 168),
		scaleAprMin: f("okxgrid.scale_apr_min", 0.20), scaleFloatMax: f("okxgrid.scale_float_max_frac", 0.05),
		scaleSize: f("okxgrid.scale_size_usd", 100), aggCap: f("okxgrid.agg_invest_max_usd", 500),
		maxParallel: 3, harvestMin: f("okxgrid.harvest_min_usd", 5),
		harvestCoolS: f("okxgrid.harvest_cooldown_s", 86400), enabled: en,
		bandEnabled: bandEn, bandDepth: f("okxgrid.band_blown_depth", 0.01),
		bandConfirms: bandN, bandBaseFrac: f("okxgrid.band_blown_base_frac", 0.3),
		scaleMinTier: func() int {
			name, err := r.cfg.GetString("okxgrid.scale_min_tier")
			if err == nil {
				if rank := evladder.TierRank(name); rank >= 0 {
					return rank
				}
			}
			return evladder.TierLiveSmall
		}(),
	}
}

package okxgrid

import "testing"

func vc() verdictCfg {
	return verdictCfg{
		stopFrac: 0.15, stopPatienceH: 72, stopWarmupH: 24,
		scaleMinAgeH: 168, scaleAprMin: 0.20, scaleFloatMax: 0.05,
		scaleSize: 100, aggCap: 500, maxParallel: 3, harvestMin: 5, enabled: true,
		bandEnabled: true, bandDepth: 0.01, bandConfirms: 2, bandBaseFrac: 0.3,
	}
}

// 判官纯判定面——先红桩纪律：判平须热身+窗内快照全穿;判加须龄+APR+浮界三全。
func TestJudgeStop(t *testing.T) {
	c := vc()
	// 热身内不判（新单浮亏天然）
	if k, _ := c.judge(10, snapRow{invest: 100, totalP: -20}, 5, 5); k != vHold {
		t.Fatalf("热身内误判平: %v", k)
	}
	// 窗内非全穿不判（波动误杀防）
	if k, _ := c.judge(30, snapRow{invest: 100, totalP: -20}, 4, 5); k != vHold {
		t.Fatalf("非全穿误判平: %v", k)
	}
	// 样本不足不判
	if k, _ := c.judge(30, snapRow{invest: 100, totalP: -20}, 2, 2); k != vHold {
		t.Fatalf("样本不足误判平: %v", k)
	}
	// 龄足+全穿+亏穿线=判平
	if k, why := c.judge(30, snapRow{invest: 100, totalP: -16}, 6, 6); k != vStop {
		t.Fatalf("应判平: %v %s", k, why)
	}
	// 亏不穿线不判（-14% < -15%线）
	if k, _ := c.judge(30, snapRow{invest: 100, totalP: -14}, 6, 6); k != vHold {
		t.Fatalf("未穿线误判平: %v", k)
	}
}

func TestJudgeScale(t *testing.T) {
	c := vc()
	// 龄不足不判加
	if k, _ := c.judge(100, snapRow{invest: 100, gridP: 10, floatP: 0}, 0, 0); k != vHold {
		t.Fatalf("龄不足误判加: %v", k)
	}
	// APR 不达不判加:0.4/100/200h*24*365=17.5%<20%
	if k, _ := c.judge(200, snapRow{invest: 100, gridP: 0.4, floatP: 0}, 0, 0); k != vHold {
		t.Fatalf("APR 不达误判加: %v", k)
	}
	// 全过判加:gridP=2/100/(200h→0.0228y)=87.7%≥20%,float=0≥-5
	if k, why := c.judge(200, snapRow{invest: 100, gridP: 2, floatP: 0}, 0, 0); k != vScale {
		t.Fatalf("应判加: %v %s", k, why)
	}
	// 浮亏穿界不判加
	if k, _ := c.judge(200, snapRow{invest: 100, gridP: 2, floatP: -6}, 0, 0); k != vHold {
		t.Fatalf("浮亏穿界误判加: %v", k)
	}
}

// 破带判官纯判定面（工单O-62131 验收五条）：确认窗未满不stop/三要件
// 齐stop恰一次(幂等=state迁移)/上界对称/无存货零动作/未确认bar不误停。
func TestJudgeBand(t *testing.T) {
	c := vc()
	// 带 100~200，depth1% → 下界深度界=99 上界=202；存货 frac=0.01×90/(0.9+0.5)=0.64≥0.3
	inv := snapRow{baseSz: 0.01, quoteSz: 0.5}
	// 验收①价低于minPx且确认窗未满不stop：streak=1<2
	if k, _ := c.judgeBand(30, 90, 100, 200, 1, inv); k != vHold {
		t.Fatalf("确认窗未满误判破带: %v", k)
	}
	// 验收②三要件齐→vBandStop：现价90<99∧streak=2∧frac=0.75
	if k, why := c.judgeBand(30, 90, 100, 200, 2, inv); k != vBandStop {
		t.Fatalf("三要件齐应判破带: %v %s", k, why)
	}
	// 上界对称：现价210>202∧streak=2→vBandStop
	if k, _ := c.judgeBand(30, 210, 100, 200, 2, inv); k != vBandStop {
		t.Fatalf("上界破带未对称判: %v", k)
	}
	// 验收④现货无存货零动作：baseSz=0→frac=0<0.3→hold
	if k, _ := c.judgeBand(30, 90, 100, 200, 2, snapRow{quoteSz: 100}); k != vHold {
		t.Fatalf("无存货误判破带: %v", k)
	}
	// 深度未达不判：现价99.5>99（界外0.5%<1%深度阈）→hold
	if k, _ := c.judgeBand(30, 99.5, 100, 200, 2, inv); k != vHold {
		t.Fatalf("深度未达误判破带: %v", k)
	}
	// 热身内不判
	if k, _ := c.judgeBand(10, 90, 100, 200, 2, inv); k != vHold {
		t.Fatalf("热身内误判破带: %v", k)
	}
	// 判据缺 fail-closed：带非法/现价0
	if k, _ := c.judgeBand(30, 90, 0, 200, 2, inv); k != vHold {
		t.Fatalf("带缺误判破带: %v", k)
	}
	if k, _ := c.judgeBand(30, 0, 100, 200, 2, inv); k != vHold {
		t.Fatalf("现价缺误判破带: %v", k)
	}
	// 闸关不判
	off := c
	off.bandEnabled = false
	if k, _ := off.judgeBand(30, 90, 100, 200, 2, inv); k != vHold {
		t.Fatalf("band_enabled=false 仍判破带: %v", k)
	}
	// 存货阈下：frac=0.9/(0.9+3)=0.23<0.3→hold（阈上案见验收②frac=0.64）
	if k, _ := c.judgeBand(30, 90, 100, 200, 2, snapRow{baseSz: 0.01, quoteSz: 3}); k != vHold {
		t.Fatalf("存货阈下误判破带: %v", k)
	}
}

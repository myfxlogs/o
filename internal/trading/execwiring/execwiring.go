// Package execwiring —— 仓巡×执事×okx 装配缝（T-0426 自 cmd/core/close.go 拆立
// 单源：执行径演习（simdrill）须跑与产线同一装配径——装配缝复制=影子缝漂移源，
// 缝上的语义位（Close=true 必置、Notional 半额口径）错一环演习即失真）。
// guard 不 import execution、execution 不 import guard（方向闸零边）——组合根
// 边集归本包：cmd/core 与 simdrill 同槽消费。
package execwiring

import (
	"context"
	"math"
	"strconv"
	"strings"

	"o/internal/guard"
	"o/internal/platform/legset"
	"o/internal/trading/execution"
	"o/internal/trading/okxexec"
)

// CloseExec 仓巡×执事装配缝（guard.Executor 实现）。
type CloseExec struct{ R *execution.Runner }

func (c CloseExec) ExecuteClose(ctx context.Context, spec guard.CloseSpec) (int64, error) {
	if spec.Legs[1].InstID == "" { // 单腿仓（方向族契约——棒5c）走 ExecuteDir
		return c.R.ExecuteDir(ctx, CloseDirIntent(spec))
	}
	return c.R.Execute(ctx, CloseIntent(spec))
}

// CloseDirIntent 单腿平仓 Intent（方向族契约——Legs[1] 空槽不消费）。
func CloseDirIntent(spec guard.CloseSpec) execution.Intent {
	return execution.Intent{Kind: "close", DecisionID: spec.DecisionID,
		StrategyRef: spec.StrategyRef, InstID: spec.InstID, NotionalUSD: spec.NotionalUSD,
		Reason: spec.TriggerKind,
		Legs:   [2]execution.Leg{CloseLegOf(spec, spec.Legs[0]), {}}}
}

// CloseIntent 平仓 Intent 装配——Kind="close" 免闸免赎语义位+双腿 Close=true 必置。
func CloseIntent(spec guard.CloseSpec) execution.Intent {
	return execution.Intent{
		Kind:       "close", // T-0043：live_switch 翻 false 时平仓被拦=安全律反向
		DecisionID: spec.DecisionID, StrategyRef: spec.StrategyRef, InstID: spec.InstID,
		NotionalUSD: spec.NotionalUSD, Reason: spec.TriggerKind,
		Legs: [2]execution.Leg{CloseLegOf(spec, spec.Legs[0]), CloseLegOf(spec, spec.Legs[1])},
	}
}

// CloseLegOf 平仓腿装配——Close=true 必置（T-0043 根修）；Ticket 透传 venue
// 仓凭据（T-0145——mt5 腿 OrderClose 必携 ticket，无票=执行面 fail-closed
// 禁反向单）。
func CloseLegOf(spec guard.CloseSpec, l guard.CloseLeg) execution.Leg {
	return execution.Leg{Venue: l.Venue, InstID: l.InstID, Side: l.Side, Close: true,
		Sz: szClean(l.Sz), Notional: spec.NotionalUSD / 2, Ticket: l.Ticket}
}

// EmergencyExec 末路只减仓装配缝（工单#22247——guard.EmergencyExecutor
// 实现；不共用 plan(闸/令牌)与 sizer：腿量已由 guard 侧 venue 实读定好，
// 腿 Close=true 语义位在 execution 侧兜底必置）。
type EmergencyExec struct{ R *execution.Runner }

func (e EmergencyExec) ExecuteEmergency(ctx context.Context, spec guard.EmergencySpec) (int64, error) {
	in := execution.EmergencyIntent{
		PositionID: spec.PositionID, StrategyRef: spec.StrategyRef, InstID: spec.InstID,
		NotionalUSD: spec.NotionalUSD, Trigger: spec.Trigger,
		Legs: make([]execution.Leg, 0, len(spec.Legs))}
	for _, l := range spec.Legs {
		in.Legs = append(in.Legs, execution.Leg{Venue: l.Venue, InstID: l.InstID,
			Side: l.Side, Sz: szClean(l.Sz),
			Notional: spec.NotionalUSD, Close: true, Ticket: l.Ticket})
	}
	return e.R.ExecuteEmergency(ctx, in)
}

// OkxSizer guard.VenueSizer okx 适配（T-0046 ②——平仓量决策时点 venue 现读：
// 现货=availBal、合约=positions 张数、lotSz=instruments；读败=fail-closed 拒平）。
type OkxSizer struct{ C *okxexec.Client }

func (s OkxSizer) SpotAvailBal(ctx context.Context, instID string) (float64, error) {
	return s.C.AvailBal(ctx, strings.SplitN(instID, "-", 2)[0])
}

func (s OkxSizer) ContractPos(ctx context.Context, instID string) (float64, error) {
	return s.C.ContractPosSz(ctx, instID)
}

func (s OkxSizer) LotSz(ctx context.Context, instID string) (float64, error) {
	it := "SPOT"
	if legset.IsSwapInst(instID) {
		it = "SWAP"
	} else if legset.DatedFutRe.MatchString(instID) {
		it = "FUTURES" // 升件#52170：datedFUT 乐器 SPOT 查=instruments 空读败整单锁死,季度远期 instType=FUTURES
	}
	m, err := s.C.InstrumentMeta(ctx, it, instID)
	if err != nil {
		return 0, err
	}
	return m.LotSz, nil
}

// ContractPosDir 合约腿符号位现读（工单#22247 末路出口——Positions 全
// 枚举行按 posSide/net 定号求和；无行=0）。signedPosSizer 可选面实现。
func (s OkxSizer) ContractPosDir(ctx context.Context, instID string) (float64, error) {
	rows, err := s.C.Positions(ctx)
	if err != nil {
		return 0, err
	}
	sum := 0.0
	for _, p := range rows {
		if p.InstID != instID {
			continue
		}
		v := okxexec.ParseF(p.Pos)
		switch p.PosSide {
		case "short":
			sum -= math.Abs(v)
		case "long":
			sum += math.Abs(v)
		default: // net 模式 pos 自带符号
			sum += v
		}
	}
	return sum, nil
}

// szClean 平腿量序列化——guard 侧 floor(sz/lot)*lot 浮尘同 51121 类实案：
// 直序化吐 12.300000000000001=venue 拒（平腿拒=最劣拒点）。平量本就网格
// 值，1e-8 快照归真不误伤（venue 腿量粒度域≥1e-8；>1e6 大额保原样防精度
// 反超）。开仓径另有 szOnGrid（execution——携 grid 精确位）。
func szClean(v float64) string {
	if math.Abs(v) < 1e6 {
		v = math.Round(v*1e8) / 1e8
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// riskaudit_face.go —— 仓位风险审计读面（工单O-54618 B4 B6）：
// raBuild=装配单源（face/量表帧同消费）;GetRiskAudit=请求时现算
// （gRPC 调用即刷新不预拍）;测连前端零计算——判态/质量标全
// riskaudit 纯函数层单源。纯读零写零闸。
package main

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"math"
	"strings"
	"time"

	"o/internal/gen/dashboardv1"
	"o/internal/portfolio/portcap"
	"o/internal/portfolio/riskaudit"
)

// raReport 装配产物——face/beat 单源共享（分数/幂等指纹原料同源）。
type raReport struct {
	asof                time.Time
	nav                 float64
	navOK               bool
	warns               []string // nav_warnings（缺口/口径警告=机读串）
	atoms               []riskaudit.Atom
	fams                []riskaudit.Family
	marginU             float64 // NaN=无有效账户
	over, near, missing int
	mining              *dashboardv1.MiningExposure // O-69300 矿存敞口区（nil=未登记语境缺席）
}

// raBuild 现算装配——单源读败→局部让位（warns 记名），NAV 败=navOK
// false（质量标落原子级不拦帧）。
func (c coreService) raBuild(ctx context.Context) *raReport {
	cfg := c.rcpCfgLoad()
	r := &raReport{asof: time.Now().UTC(), marginU: math.NaN()}
	nav, navOK, err := c.rcpNAV(ctx)
	r.nav, r.navOK = nav, navOK && err == nil
	if !r.navOK {
		r.warns = append(r.warns, "nav_missing_or_stale")
	}
	raws, gaps := c.raAtoms(ctx, cfg)
	for _, g := range gaps {
		r.warns = append(r.warns, "insufficient:"+g)
	}
	trxSeen := false
	for _, a := range raws {
		fa := riskaudit.Finalize(a, r.nav, r.navOK, c.ainGetF)
		r.atoms = append(r.atoms, fa)
		if a.Kind == "trx_liquid" || a.Kind == "trx_stake" {
			trxSeen = true // NAV 分母口径=SG 内账——链上本金在原子在场时必警
		}
		if fa.Missing() {
			r.missing++
		}
	}
	if trxSeen {
		r.warns = append(r.warns, "nav_scope:tron_offchain")
	}
	nearCap := 0.8
	if c.cfg != nil {
		if v, err := c.cfg.GetFloat("riskaudit.near_cap_util"); err == nil && v > 0 && v < 1 {
			nearCap = v
		}
	}
	stop, fric := c.raDirIn()
	r.fams = riskaudit.Families(r.atoms, r.nav, r.navOK, c.ainGetF, nearCap, stop, fric)
	for _, f := range r.fams {
		switch f.CapState {
		case riskaudit.CapOver:
			r.over++
		case riskaudit.CapNear:
			r.near++
		}
	}
	if margins, err := c.rcpMargins(ctx, cfg); err == nil {
		r.marginU = portcap.MarginU(margins) // portcap 单源——审计零平行口径
	}
	r.mining = c.raMiningExposure(ctx, r.atoms) // O-69300 件③——外生输入区（atoms 定稿后合成）
	return r
}

// raOpt 不可测=optional 缺席（NaN→nil，禁 0 冒充——canonical §五）。
func raOpt(v float64) *float64 {
	if math.IsNaN(v) {
		return nil
	}
	return &v
}

// GetRiskAudit 仓位风险审计读面 RPC——请求时现算（零预拍零写径）。
func (c coreService) GetRiskAudit(ctx context.Context,
	req *dashboardv1.GetRiskAuditRequest) (*dashboardv1.GetRiskAuditResponse, error) {
	r := c.raBuild(ctx)
	resp := &dashboardv1.GetRiskAuditResponse{
		MiningExposure: r.mining,
		Summary: &dashboardv1.RiskAuditSummary{
			AsOf:          tsProto(r.asof),
			NavUsd:        raOpt(r.nav),
			NavOk:         r.navOK,
			NavWarnings:   r.warns,
			Atoms:         int64(len(r.atoms)),
			MissingInputs: int64(r.missing),
			MarginU:       raOpt(r.marginU),
			OverCap:       int64(r.over),
			NearCap:       int64(r.near),
		},
	}
	for _, a := range r.atoms {
		resp.Rows = append(resp.Rows, &dashboardv1.RiskAuditAtom{
			AtomKey:         a.Key,
			Kind:            a.Kind,
			RefId:           a.RefID,
			Fam:             a.Fam,
			Venue:           a.Venue,
			Inst:            a.Inst,
			Coin:            a.Coin,
			Direction:       a.Dir,
			State:           a.State,
			GrossUsd:        raOpt(a.Gross),
			NetUsd:          raOpt(a.Net),
			LockedUsd:       raOpt(a.Locked),
			Cluster:         a.Cluster,
			Stale:           a.Stale,
			Asof:            tsProto(a.Asof),
			MarginUsd:       raOpt(a.Margin),
			MarginQuality:   a.MarginQ,
			UnitNotionalUsd: raOpt(a.UNot),
			UnitN:           raOpt(a.UnitN),
			RUnitUsd:        raOpt(a.RUnit),
			MaxLossUsd:      raOpt(a.MaxLoss),
			ImpliedF:        raOpt(a.ImpliedF),
			FActive:         raOpt(a.FActive),
			NCap:            raOpt(a.NCap),
			CapState:        a.CapState,
			CapUtilization:  raOpt(a.CapUtil),
			QualityFlags:    a.Quality,
		})
	}
	for _, f := range r.fams {
		resp.Families = append(resp.Families, &dashboardv1.RiskAuditFamily{
			Fam:            f.Fam,
			Atoms:          int64(f.Atoms),
			UnitNTotal:     raOpt(f.UnitN),
			MaxLossTotal:   raOpt(f.MaxLoss),
			ImpliedFTotal:  raOpt(f.ImpliedF),
			FActive:        raOpt(f.FActive),
			NCap:           raOpt(f.NCap),
			CapUtilization: raOpt(f.CapUtil),
			CapState:       f.CapState,
			MissingCount:   int64(f.Missing),
		})
	}
	return resp, nil
}

// fp 量表帧幂等指纹——结构+质量+量化结果（md5）。量化=排价噪位：
// USD 取整、比率千分位——价格微动不翻指纹，风险真实变化（原子
// 增减/单位数/帽态/质量标）必翻（gaugeDue 同纹抑制原料）。
func (r *raReport) fp() string {
	var b strings.Builder
	b.WriteString(strings.Join(r.warns, "|"))
	for _, a := range r.atoms {
		fmt.Fprintf(&b, "|A%s:%s:%.0f:%.3f:%.0f:%s:%s", a.Key, a.Fam,
			raQZ(a.Gross), raQZ(a.UnitN*1000)/1000, raQZ(a.RUnit),
			a.CapState, strings.Join(a.Quality, "+"))
	}
	for _, f := range r.fams {
		fmt.Fprintf(&b, "|F%s:%.3f:%.0f:%.3f:%s", f.Fam,
			raQZ(f.UnitN*1000)/1000, raQZ(f.NCap), raQZ(f.CapUtil*1000)/1000,
			f.CapState)
	}
	if r.mining != nil { // 矿存敞口区入指纹——估计/对拍/净敞口真变必翻帧
		fmt.Fprintf(&b, "|M%s:%s:%s:%s", raMiningFp(r.mining.InventoryUsd),
			raMiningFp(r.mining.HedgeShortUsd), raMiningFp(r.mining.SystemNetUsd),
			raMiningFp(r.mining.NetExposureUsd))
	}
	sum := md5.Sum([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// raQZ 量化——NaN→哨兵（可测∨不可测是结构位必入指纹，禁当 0）。
func raQZ(v float64) float64 {
	if math.IsNaN(v) {
		return -1e30
	}
	return math.Round(v)
}

// riskcap —— 组合级风险帽纯函数包（工单O-54610 波次二 B3 canonical
// 执行面）。四维度集中度度量：venue/币种/保证金/相关性集群。
//
// 硬边界（spec 禁线）：
//   - 本包只产「读数+帽值对照」——超帽=Report.Over 记账位，零动作
//     零告警外触发（shadow 期；告警面=ops_event 量表行层级）。
//   - 不动既有敞口上限（risk.max_venue_pct=0.35 CEX 单笔帽 /
//     CFD≥25% 权益线——canonical 文档注明位置，本包不消费不改值）。
//   - 相关性输入=日权益变动 HPR 序列（skill 硬纪律——禁价格口径）；
//     样本不足标 Insufficient 禁编造系数；拿不准往高调。
//   - 全阈值/名单走 Caps+Taxonomy 注入——包内零判据字面量零名单
//     字面量（禁硬编码 venue/币种枚举，业主令）。
//   - 数据缺口 fail-closed：NAV 缺席→全维 Insufficient；单元
//     Stale/NaN→剔除出帽对照并计入 Insufficient 如实报。
package portcap

import "math"

// Cell 单敞口单元——venue×币种×来源聚合前的原子读数。
// USD=毛名义（venue 失效情景口径=该 venue 全部占用资本）；
// NetUSD=带符号净方向敞口（+多/−空，NaN=方向不可测如实缺）；
// LockedUSD=净敞口中流动性锁定部分（质押 unfreeze/受限仓），
// LockDays=解锁天数（流动性折扣原料——敞口不可减期间按溢价计）。
type Cell struct {
	Venue     string
	Coin      string
	Kind      string // position/bot/holding/cmc_pos/trx_stake/…（机读来源标签）
	USD       float64
	NetUSD    float64
	LockedUSD float64
	LockDays  int
	Stale     bool
}

// MarginAcct 单账户保证金读数（组合 U=Σused/Σequity 的原子）。
type MarginAcct struct {
	Venue     string
	ID        string
	EquityUSD float64
	UsedUSD   float64
	Stale     bool
}

// Caps 全部帽值/阈值——config 键注入，包内零字面量。
type Caps struct {
	VenueMaxPct float64 // 单 venue 毛敞口/NAV 上限（venue 失效=损失上限口径）
	CoinMaxPct  float64 // 单币种有效敞口/NAV 上限
	LockPremium float64 // 锁仓部分风险权重溢价（locked×(1+premium) 计入有效敞口——不可减仓期保守向）
	MarginMaxU  float64 // 组合保证金占用率上限 U=Σused/Σequity
	MinCorrObs  int     // 相关性最小重叠日数（不足=insufficient 禁编造）
}

// Taxonomy 簇分类输入——名单全注入（config 键），包内零字面量。
// Cluster 规则：venue∈CFDVenues→tradfi_cfd；coin∈BTC→btc；
// coin∈Stable→stable；余→coin_<COIN>（各 alt 独立簇——禁假聚合）。
type Taxonomy struct {
	Stable    map[string]bool
	BTC       map[string]bool
	CFDVenues map[string]bool
}

// VenueCluster venue→簇名（账户级组件无单一币种时用——CFD
// venue→tradfi_cfd；非 CFD venue→venue 自身名如实分簇）。
func (t Taxonomy) VenueCluster(venue string) string {
	if t.CFDVenues[venue] {
		return "tradfi_cfd"
	}
	return "venue_" + venue
}

// Cluster 币种+venue→相关性簇名（机读稳定词）。
func (t Taxonomy) Cluster(coin, venue string) string {
	if t.CFDVenues[venue] {
		return "tradfi_cfd"
	}
	if t.BTC[coin] {
		return "btc"
	}
	if t.Stable[coin] {
		return "stable"
	}
	return "coin_" + coin
}

// CoinEff 币种有效敞口——|net| + locked×premium（锁仓部分不可减仓
// 期间按更高权重计=保守向；premium=0 时退化为 |net| 口径）。
func CoinEff(netUSD, lockedUSD, premium float64) float64 {
	return math.Abs(netUSD) + lockedUSD*premium
}

// VenueRow venue 维读数（GrossUSD=该 venue 全部占用=失效情景损失上限）。
type VenueRow struct {
	Venue    string
	GrossUSD float64
	Pct      float64
	Over     bool
	StaleN   int
}

// CoinRow 币种维读数（NetUSD 跨 venue 合并净方向；UnmeasUSD=方向
// 不可测部分如实单列不入 net——网格库存偏置未测不虚构方向）。
type CoinRow struct {
	Coin       string
	Cluster    string
	NetUSD     float64
	LockedUSD  float64
	UnmeasUSD  float64
	EffUSD     float64
	Pct        float64
	Over       bool
	StableCoin bool // 稳定币=计价本位——出帽对照仍如实列出
}

// MarginRow 保证金维读数（U=Σused/Σequity 组合占用率，Vince 8.08
// 思想组合层应用——不触发初始追加保证金的上限占用口径）。
type MarginRow struct {
	EquityUSD float64
	UsedUSD   float64
	U         float64 // NaN=无有效账户
	NAcct     int
	StaleN    int
	Over      bool
}

// CorrRow 相关性对读数——Rho=日权益变动 HPR Pearson；N=重叠日数；
// Enough=false 时 Rho=NaN 不编造系数（spec：数据不足标 insufficient）。
type CorrRow struct {
	A, B     string
	ClusterA string
	ClusterB string
	Rho      float64
	N        int
	Enough   bool
}

// Report 四维度全量产出。
type Report struct {
	NAVUSD       float64
	NAVOK        bool
	Venue        []VenueRow
	Coin         []CoinRow
	Margin       MarginRow
	Corr         []CorrRow
	Insufficient []string
	OverN        int
}

// Assess 四维度判定主入口——cells=敞口原子、margins=保证金账户、
// series=组件日权益 HPR（key→date→hpr，book 层对齐后喂入）、
// compCluster=组件→簇映射。全阈值 caps 注入。
func Assess(cells []Cell, navUSD float64, navOK bool,
	margins []MarginAcct, series map[string]map[string]float64,
	compCluster map[string]string, tax Taxonomy, caps Caps) Report {
	r := Report{NAVUSD: navUSD, NAVOK: navOK}
	if !navOK || navUSD <= 0 || math.IsNaN(navUSD) {
		r.Insufficient = append(r.Insufficient, "nav")
		return r
	}
	r.Venue = venueRows(cells, navUSD, caps)
	r.Coin = coinRows(cells, navUSD, tax, caps)
	r.Margin = marginRow(margins, caps)
	r.Corr = corrRows(series, compCluster, caps)
	fresh := 0
	for _, cl := range cells {
		if !cl.Stale {
			fresh++
		}
	}
	if fresh == 0 {
		r.Insufficient = append(r.Insufficient, "exposure")
	}
	if r.Margin.NAcct == 0 {
		r.Insufficient = append(r.Insufficient, "margin")
	}
	corrOK := 0
	for _, p := range r.Corr {
		if p.Enough {
			corrOK++
		}
	}
	if corrOK == 0 {
		r.Insufficient = append(r.Insufficient, "corr")
	}
	for _, v := range r.Venue {
		if v.Over {
			r.OverN++
		}
	}
	for _, cn := range r.Coin {
		if cn.Over && !cn.StableCoin {
			r.OverN++
		}
	}
	if r.Margin.Over {
		r.OverN++
	}
	return r
}

// MarginU 组合保证金占用率 Σused/Σequity 读数——风险审计面
// （O-54618）消费 marginRow 单源；Over 位不适用（审计无帽阈值）。
func MarginU(accts []MarginAcct) float64 { return marginRow(accts, Caps{}).U }

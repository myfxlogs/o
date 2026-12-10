package execfam

// evidenceclass.go —— O-70590 证据分轨族属判据唯一真源：策略族分
// 「收租族」（收益外在可观测——资金费率/基差收敛/权利金 APR/停泊利率
// 均为发布数据非预测命题）与「方向族」（alpha=预测命题，须方向准确
// 性证据）。判词消费面=graduation 证据轨选择（lifecycle.promote）——
// 收租轨=执行成本实证（结算样本数/净捕获稳定性/费率界），方向轨=
// 墙钟+置信下界原样不动。禁线：分轨只改考核面不改钱径闸——live_switch/
// 演习凭据/形态闸/执行侧开仓闸全继承原样。
//
// 册域=execfam.set 全量 mintable 模板（admitProposals 门闸同册——族属
// 判据与执行径在册同源，禁第二份平行清单漂移）。未列模板=""=未定轨
// ——沿用现行判据面（等价方向轨语义，fail-safe 不放宽）。

// EvidenceClass 族属判词："carry"=收租族 / "predictive"=方向族 /
// ""=未定轨（grid_spot 自有撮合证据面、骨架族未达执行域——不归轨）。
func EvidenceClass(template string) string { return evidenceClass[template] }

var evidenceClass = map[string]string{
	// 收租族——收益=外在发布数据×数量，非方向预测：
	"funding-hedge":           "carry", // perp 空+现货多收资金费（rate 发布数据）
	"xvenue-carry":            "carry", // 跨所 funding+swap 双收租
	"quarter_basis_long":      "carry", // 季度基差收敛（价差=发布盘口可算）
	"perp_quarter_spread":     "carry", // perp×季腿价差收敛
	"quarter-calendar-spread": "carry", // 日历价差收敛
	"sprd-atomic-basis":       "carry", // 原子价差组合收敛
	"dcd_call":                "carry", // 期权卖方收权利金（申报价 APR 发布数据）
	"dcd_put":                 "carry",
	"vol_sell_strangle":       "carry",
	"vol_sell_single_call":    "carry",
	"stake-carry":             "carry", // 质押+空单 swap 收租双头
	"stable-park-usdg":        "carry", // earn 停泊收发布 APR
	"staking-defi-parking":    "carry", // 同上

	// 方向族——alpha=预测命题，证据轨不动（48h 墙钟+置信下界原样）：
	"dir_perp_mom":          "predictive",
	"perp-trend-daily":      "predictive",
	"mt5_dir_mom":           "predictive",
	"gold_donchian":         "predictive",
	"xsec-perp-mom-basket":  "predictive",
	"funding-extreme-fade":  "predictive",
	"mark-last-disloc-fade": "predictive",
	"signal-bot-relay":      "predictive", // 信号载体=外部预测源转发

	// grid_spot 留 ""——网格族自有撮合证据面（grid_paper_evidence 判据族），
	// 非纯收租非纯方向，归轨与否归其专属判据件裁定。
}

// ── O-99730 收租族实收分量册（carryLiveGate 族感知扩轨）：template→
// fin_cashflow 收租实收口径——该族租金的真实落账形（写者实证锚，
// 禁第二份平行清单漂移——族属判据同文件同源）。
//
//	口径锚（kind 写者全谱核证）：
//	funding_settle=OKX bills subType173/174 资金费实收（perp 腿族——
//	  funding-hedge 主租；腿级计数持仓中也产样本）；
//	interest=DCD 结算息腿（dcdlegs dcdSettleWrite yieldSz 拆分腿——
//	  本金腿 dcd_in/dcd_out=transfer 非租金不入册；earn 停泊息同
//	  kind 但 position_ref=NULL 归仓链天然排除）；
//	trade_pnl=bill Pnl 衍生品实现盈亏（SWAP/FUTURES/OPTION 型）；
//	spot_buy/spot_sell=现货腿本金现金流（legCash USDT 毛额——
//	  买负卖正，仓级对敲后净额=现货侧实现盈亏=收敛租金成分，
//	  逐腿计数会把本金负额当独立负样本污染→归 Pos 仓级净额径）。
//
// 币种口径：实收腿 ccy 可为原生币（DCD settleCcy=标的本位 BTC/ETH
// 实证在案）——消费面按 md_ticks <ccy>-USDT 现价折 USD（carrytrack
// 折算径），本册只管 kind 分量不管币种。
type CarryIncomeSpec struct {
	Legs []string // 逐腿实收样本 kind 集——周期流/结算息（funding_settle/
	// interest）：腿级计数，持仓中也产样本（资金费按结算周期落账）。
	Pos []string // 平仓仓净额 kind 集——收敛终值族（spot_buy/sell 对敲
	// 本金+trade_pnl 衍生品实现盈亏）：仓级 Σ=收敛租金全谱，
	// 仅 state='closed' 仓产样本（持仓中本金未对敲=未实现不冒充实收）。
}

var carryIncome = map[string]CarryIncomeSpec{
	"funding-hedge":           {Legs: []string{"funding_settle"}}, // perp funding bills 实收（#288755 live 实证径）
	"xvenue-carry":            {Legs: []string{"funding_settle"}}, // okx perp 腿 funding 实收；mt5 CFD swap 端无 fin_cashflow 径=语义登记非全量（非 Drillable 不入闸面）
	"stake-carry":             {Legs: []string{"funding_settle"}}, // 质押腿收益未入 cashflow 域（paper=参考簿记）——perp 空腿 funding 为唯一实收分量；非 Drillable 不入闸面
	"stable-park-usdg":        {Legs: []string{"interest"}},       // earn 停泊息语义登记（account 级 position_ref=NULL——仓归因链天然不收；非 Drillable 不入闸面）
	"staking-defi-parking":    {Legs: []string{"interest"}},       // 同上
	"dcd_call":                {Legs: []string{"interest"}},       // DCD 结算息腿（yieldSz 拆分——本金腿 dcd_in 不入；不可拆分时息混 dcd_in=口径欠账如实注）
	"dcd_put":                 {Legs: []string{"interest"}},
	"vol_sell_strangle":       {Legs: []string{"interest"}}, // vol_sell=DCD 产品径同 settle 机械（ShapeDCD）
	"vol_sell_single_call":    {Legs: []string{"interest"}},
	"quarter_basis_long":      {Pos: []string{"spot_buy", "spot_sell", "trade_pnl"}},          // 现货多+期货空：仓级净额=现货对敲盈亏+期货实现盈亏=基差收敛全谱（逐腿计=本金污染）
	"perp_quarter_spread":     {Legs: []string{"funding_settle"}, Pos: []string{"trade_pnl"}}, // perp 腿 funding 周期流+双腿收敛终值；perp 腿 bill 归仓缺口（inst 键≠仓键）=证据欠账 fail-closed 如实注
	"quarter-calendar-spread": {Pos: []string{"trade_pnl"}},                                   // 双 FUTURES 腿收敛终值（无资金费——dated 合约不付 funding；副腿归仓缺口同上如实注）
	"sprd-atomic-basis":       {Pos: []string{"trade_pnl"}},                                   // 原子价差收敛终值语义登记（骨架族非 Drillable 不入闸面）
}

// CarryIncomeSpec 收租族实收口径（ok=false=册缺——消费面 fail-closed
// 视「实收口径未登记」拦，不虚构覆盖同 EvidenceClass 未定轨语义）。
func CarryIncomeSpecOf(template string) (CarryIncomeSpec, bool) {
	s, ok := carryIncome[template]
	return s, ok
}

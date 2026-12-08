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

// depenum_mining.go —— depConfigReaders mining 域补册（工单O-69300）：
// depenum_riskunit 同形——init 并入同包 map。
package hunger

func init() {
	// mining.* 键域（fin_0332 种——est_btc/owner_share/daily_yield_btc
	// 矿存外生输入三键，owner 写域裁定面维护）
	// 读者=cmd/core/riskaudit_ext.go raMiningExposure 矿存敞口合成面
	// （GetRiskAudit mining_exposure 区+量表 mining 帧同读）；
	// 册外登记防 config:mining→∅ orphan 误报。
	depConfigReaders["mining"] = "矿存敞口合成面（cmd/core/riskaudit_ext.go raMiningExposure——est_btc/owner_share/daily_yield_btc）"
}

// depenum_grid.go —— depConfigReaders grid 域补册（工单O-54607）：
// depenum_margin/depenum_okxgrid 同形——init 并入同包 map。
package hunger

func init() {
	// grid.inventory.* 三键（fin_0309 种——target_base_pct/band_pct/action）
	// 读者=internal/trading/okxgrid/skewobserve.go cfg.GetFloat/GetString 实读
	// 同域（判决环 observe 影子档消费面）；册外登记防 config:grid→∅ orphan 误报。
	depConfigReaders["grid"] = "网格库存 skew observe 消费面（okxgrid/skewobserve.go）"
}

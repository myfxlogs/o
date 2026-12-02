// depenum_riskunit.go —— depConfigReaders riskunit 域补册（工单O-54602）：
// depenum_margin/depenum_okxgrid 同形——init 并入同包 map。
package hunger

func init() {
	// riskunit.* 键域（fin_0308 种——shadow 拍参/ref_f 网格/fam-inst R_unit 种子）
	// 读者=internal/portfolio/lifecycle/riskunit_shadow.go cfg.GetFloat/GetBool/Get
	// 实读同域（riskunitShadowLoop 慢拍旁路消费面）；册外登记防 config:riskunit→∅ orphan 误报。
	depConfigReaders["riskunit"] = "riskunit shadow 旁路消费面（lifecycle/riskunit_shadow.go）"
}

// depenum_directive.go —— depConfigReaders directive 域补册（工单O-70310）：
// depenum_esc 同形——init 并入同包 map。
package hunger

func init() {
	// directive.gate.* 键域（fin_0351 种——beat_ivl_s/boot_lookback_h/
	// verify_lookback_h 机嫁面参数+scan_id 游标）读者=cmd/core
	// directiveGateBeat/directiveProbe（指令→闸机嫁+对拍探）；
	// 册外登记防 config:directive→∅ orphan 误报。
	depConfigReaders["directive"] = "业主指令机嫁面消费面（cmd/core directive_gate.go+directive_probe.go）"
}

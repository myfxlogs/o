// depenum_esc.go —— depConfigReaders esc 域补册（工单O-69200）：
// depenum_grid 同形——init 并入同包 map。
package hunger

func init() {
	// esc.budget.<class>/esc.cooldown_seconds.<class>（fin_0331 种——升件经济闸
	// 日配额+复火冷却）读者=internal/platform/escpost EscGate（Go 统一径）
	// + migrations fin_0332 ops_esc() 函件（.sh 统一径同语义镜像）；
	// 册外登记防 config:esc→∅ orphan 误报。
	depConfigReaders["esc"] = "升件经济闸消费面（escpost.EscGate + ops_esc() fin_0332）"
}

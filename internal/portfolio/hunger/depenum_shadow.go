// depenum_shadow.go —— depConfigReaders shadow 族五域补册（工单O-99620
// 审计RED①——depenum-config-reader-register-or-orphan 同坑第三发）：
// 五域在写域册（config-write-domain.tsv dm 类）+beat 码面实读而读面册
// 缺席→depblind 假孤儿对 config:<dom>→∅ 升件 #81269/#98028 在烧。
// depenum_riskaudit 同形——init 并入同包 map。
package hunger

func init() {
	// evidence.ladder.* 读者=cmd/core/evladder_beat.go（O-54608 C1 证据→
	// 规模阶梯 shadow 判据键域）。
	depConfigReaders["evidence"] = "证据→规模阶梯 shadow 判据读者（evladder_beat evidence.ladder.*）"
	// riskcap.* 读者=cmd/core/riskcap_beat.go 动态前缀读+riskaudit_book2.go
	// riskcap.tax.stable 实读（O-54610 B3 组合风险帽 shadow 度量键域）。
	depConfigReaders["riskcap"] = "组合风险帽 shadow 读者（riskcap_beat+riskcap.tax.stable←riskaudit_book2）"
	// c2.* 读者=cmd/core/ladderexec_book.go c2.active（O-70510 C2 激活闸）。
	depConfigReaders["c2"] = "规模阶梯执行读面（ladderexec_book c2.active）"
	// allocin.* 读者=cmd/core/allocin_beat.go 动态前缀读（O-54616 D1 引擎
	// 输入卡 shadow 度量键域）。
	depConfigReaders["allocin"] = "引擎输入卡 shadow 读者（allocin_beat allocin.*）"
	// allocator.* 读者=cmd/core/allocshadow_beat.go 动态前缀读（O-60750 D2
	// shadow 组合分配器键域）。
	depConfigReaders["allocator"] = "shadow 组合分配器读者（allocshadow_beat allocator.*）"
}

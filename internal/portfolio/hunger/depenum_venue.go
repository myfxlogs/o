// depenum_venue.go —— depConfigReaders venue 域补册（工单O-70070）：
// depenum_mining 同形——init 并入同包 map。
package hunger

func init() {
	// venue.expansion.paused（fin_0342 种——扩面红线暂停闸）读者=
	// internal/platform/condreq ExpansionPaused/ExpansionCredentialSuppressed
	// 裸 SQL 热读；消费面=hunger venue候选推进+onboard stalltriage 双发点。
	// 册外登记防 config:venue→∅ orphan 误报（config-key-helper-escapes-domain-scan 案同型）。
	depConfigReaders["venue"] = "venue扩面红线抑制消费面（condreq.ExpansionPaused——hunger+stalltriage双发点）"
}

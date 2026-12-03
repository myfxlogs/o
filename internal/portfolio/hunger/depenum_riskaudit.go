// depenum_riskaudit.go —— depConfigReaders riskaudit 域补册（工单O-54618）：
// depenum_riskunit 同形——init 并入同包 map。
package hunger

func init() {
	// riskaudit.* 键域（fin_0321 种——beat_minutes 量表帧拍距+near_cap_util
	// 近帽阈）读者=cmd/core/riskaudit_beat.go riskAuditBeat+riskaudit_face.go
	// raBuild 实读同域；册外登记防 config:riskaudit→∅ orphan 误报。
	depConfigReaders["riskaudit"] = "仓位风险审计读面消费面（cmd/core/riskaudit_beat.go+riskaudit_face.go）"
}

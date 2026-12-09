// depblind_exemptpremise.go —— 豁免理由键动态前提判定件（工单O-99620
// 审计RED③——depblind.go 行数棘轮拆分随迁）：静态册条编码动态前提
// 零时效根修——理由键钦定的前提灭失=豁免失效，失明照报。
package hunger

// depExemptPremiseDead 豁免理由键→动态前提判定：理由键绑定的前提
// （闸态/开关/在役状态——会随时间翻转的事实）逐拍实判非注册时快照。
// 「xvenue_open_gate」前提=exec.xvenue_open 闸关（零产预期态）——闸开
// =前提灭失。读败按 exec 面同式 fail-closed 处理（cmd/core/xvenue.go
// GetBool 败=未开拒行）——读不出=闸关前提仍立，豁免维持；前提可再关
// 故删条不取——前提活值锚非静态事实。
func (s *Sensor) depExemptPremiseDead(reason string) bool {
	switch reason {
	case "xvenue_open_gate":
		on, err := s.cfg.GetBool("exec.xvenue_open")
		return err == nil && on
	}
	return false
}

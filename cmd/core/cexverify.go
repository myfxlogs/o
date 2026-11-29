// cexverify.go —— CEX CexVenue verify 注册缝（O-37450 okx 首档+
// O-47514 binance 第二档——main.go 行数棘轮拆件：注册表装配单点
// 收编，桩测走 cexBalance seam 不触本注册）。
package main

import "o/internal/data/okxpriv"

// cexVerifyWire CexVenue verify 注入（SubmitBrokerCred verify-then-write
// 同源消费——册内 venue fail-closed 不猜端点；binance=两件凭据族）。
func cexVerifyWire() {
	okxpriv.RegisterCexVerify("okx", okxVerifyNote)         // O-37450（桩测走 cexBalance seam）
	okxpriv.RegisterCexVerify("binance", binanceVerifyNote) // O-47514
}

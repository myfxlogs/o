// binance_dci.go —— 币安 DCI 自动申购授权名单读面（O-52778）：真钱自动
// 申购模板范围=业主钦定裁（ops_event#51029 只裁 BTC-C=dcd_call——PUT
// 用币安 USDT 申购超裁范围，名单外零消费）。键=research.binance_dci.
// exec_templates（JSON 字符串数组，owner 写域——DM 写径物理不可达：
// 它决定机器可自动花哪类钱，非「如何去赚」参数）。键缺/读败/空数组/
// 非数组形=fail-closed 回落 ["dcd_call"]——禁放宽含 dcd_put。
// 两消费面同吃本判定单源：research/dcd persistEval 路由标记
// （名单内=binance_exec_direct/外=binance_exec_template_off）+
// cmd/core binance_dci_exec 取卡 SQL/单卡执行前双验（名单外零 venue
// 调用）——两处各写一份=名单漂移双判据病灶，禁抄第二份。
package config

// BinanceDCIExecTemplatesKey 授权名单键（owner 域——分册 owner 行+
// ownerKeyGlobs 在册；消费宇宙棘轮经本常量名命中登记断言）。
const BinanceDCIExecTemplatesKey = "research.binance_dci.exec_templates"

// binanceDCIExecTemplatesDef 授权名单缺省=业主钦定 BTC-C 单模板
// （#51029——CALL-only 不放宽钉死）。
var binanceDCIExecTemplatesDef = []string{"dcd_call"}

// BinanceDCIExecTemplates 授权名单读面（GetStringList 宽容读器——键缺/
// 读败/空数组/非标量形一律回落缺省；返回底拷贝防调用方改共享串）。
func (c *Client) BinanceDCIExecTemplates() []string {
	if c != nil {
		if list := c.GetStringList(BinanceDCIExecTemplatesKey); len(list) > 0 {
			return list
		}
	}
	return append([]string(nil), binanceDCIExecTemplatesDef...)
}

// BinanceDCIExecTemplateOn 名单判定（精确匹配——模板名枚举域无模糊）。
func BinanceDCIExecTemplateOn(list []string, template string) bool {
	for _, t := range list {
		if t == template {
			return true
		}
	}
	return false
}

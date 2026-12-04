// instcensus_esc.go —— venue 新品普查探针 escLoop 挂点（O-60810——venue
// 可交易 instrument 集×名册/registry 对拍→新品升件；canonical=
// docs/designs/venue-inst-census.md）。检测/资产类判别/fp 幂等全在
// internal/research/instcensus；探胞=纯感知件，读败=fail-closed 本拍
// 零事件让位不拖主拍。
package main

import (
	"context"
	"log"

	"o/internal/research/instcensus"
)

// vcDet 包级单例探胞（O-60810——Detector 携 lastAt 节流/fired 内存册,
// 逐拍重建=节流失效全频拉目录不可行;escLoop 单实例单写者语义同
// selfesc_meter 先例,懒初始化于首拍,coreUni 缺席=整环让位不硬造
// 第二套目录件）。
var vcDet *instcensus.Detector

// instcensusEscCheck venue 新品普查拍胞（escLoop 60s 同槽自节流 15min
// ——SWAP∪SPOT live USDT 基币集×fin_strategy/持仓/网格名册对拍→不在册
// 升件 venue_inst_new{,class}；feed_esc 棘轮线满挂点迁 metricBeats 群,
// 同拍同序语义不变；目录供给缺席=整环让位）。
func (c coreService) instcensusEscCheck(ctx context.Context) {
	if vcDet == nil {
		if coreUni == nil {
			return
		}
		vcDet = instcensus.New(c.pool, coreUni.FamSet("SWAP"), coreUni.FamSet("SPOT"), coreUni.Category)
	}
	if err := vcDet.Check(ctx); err != nil {
		log.Printf("[esc] instcensus 拍让位: %v", err)
	}
}

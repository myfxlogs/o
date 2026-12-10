package main

// nav_gate.go —— 工单#24802 NAV 完备性闸（行棘轮拆件——service.go 超
// 300 基线禁增量）。缺腿闸单函数收编，nav() 闭包闸点一行接件。

import (
	"fmt"
	"strings"

	"o/internal/gen/dashboardv1"
)

// MoneyRow.note_kind 机读注记类词表（O-100001——typed 判据替代字符串
// 前缀：note 只作展示，navBy 缺腿语义走本字段）。
const (
	// moneyNoteExcludedScope scope 裁定信息行（excluded/retired 腿显式
	// 列示不计 NAV）——不阻断缺腿闸、不进按币数量向量。
	moneyNoteExcludedScope = "excluded_scope"
	// moneyNoteDeadVenue 结构死 venue 信息行（ErrVenueDead 死腿剔除
	// 照写 NAV）——同信息行语义。
	moneyNoteDeadVenue = "dead_venue"
)

// markExcludedLeg scope 裁定信息行打标（O-100001——note=展示串与
// note_kind=机读类双写单源；navBy 缺腿判据只认 typed kind 不靠
// note 前缀——展示文案可自由演进不伤闸语义）。
func markExcludedLeg(r *dashboardv1.MoneyRow, lifecycle string) {
	r.Note = "excluded·" + lifecycle + " scope裁定不计NAV"
	r.NoteKind = moneyNoteExcludedScope
}

// navBy 完备性闸+按币聚合一体件：o.Money note 行在=腿读败缺腿（部署窗
// funding REST 挂→USDT=1014 坏帧落 md_equity_curve→NAV 假崩实证）——
// 缺腿→返 err 走 report navSnapshot 现成读败让位径本拍零写，err 载缺
// 腿区名可溯；全腿齐→按币聚合账+NAV 读面行。
// O-100001：excluded_scope/dead_venue 信息行（typed note_kind）不计
// 缺腿——显式列示腿不得照挡 authoritative NAV 写径；venueDeadMark
// 子串留旧形兼容（未迁 kind 的死腿行仍剔除）。excluded-only=零可计
// 腿→空 map 照出（navSnapshot 零行写=诚实缺席，非假零 NAV 行）。
func navBy(o *dashboardv1.OverviewResponse) (map[string]float64, error) {
	var miss []string
	for _, m := range o.Money {
		if m.GetNote() == "" {
			continue
		}
		switch m.GetNoteKind() {
		case moneyNoteExcludedScope, moneyNoteDeadVenue:
			continue
		}
		// 工单#26999：结构死 venue 腿（note 载 venueDeadMark）不计 miss——
		// 死腿剔除照写 NAV（缺腿语义由显形行承载）；暂态读败照 miss 照挡。
		if strings.Contains(m.GetNote(), venueDeadMark) {
			continue
		}
		miss = append(miss, m.GetSection()+"/"+m.GetLabel())
	}
	if len(miss) > 0 {
		return nil, fmt.Errorf("nav 缺腿（%s）——本拍让位不写", strings.Join(miss, ","))
	}
	by := map[string]float64{}
	for _, m := range o.Money {
		if m.GetCcy() != "" && m.GetNote() == "" {
			by[m.GetCcy()] += m.GetAmount()
		}
	}
	if o.NavTotal > 0 {
		by["NAV"] = o.NavTotal // USD 聚合读面续供——按币簿记行另载（升件#10438）
	}
	return by, nil
}

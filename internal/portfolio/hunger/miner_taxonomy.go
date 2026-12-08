// miner_taxonomy.go —— 教训矿工输入分类面（O-79060）：业务感知/卫生/动机
// 信号是行动输入不是工程病灶，默认不进 fin_eng_lesson；同 scope 伴随
// 处置败/闸坏证据时豁免——那时命题已从业务事实转为机制失效。
package hunger

import (
	"context"
	"regexp"
	"strings"
)

// minerNoiseClasses 业务/卫生/动机信号类黑名单。默认放行其余类：
// 断流/对账/部署/审计等工程病灶面不因分类面上线而被误灭（最小根修
// 候选①——白黑名单中的黑名册先行，长期显式契约归后续②）。
var minerNoiseClasses = map[string]bool{
	"market_structure":     true, // 非持仓市场事实帧——交易感知输入
	"market_structure_pos": true, // 持仓面市场风险感知——消费径=唤知/风控
	"desk_lifespan":        true, // 票桌生命周期卫生终局
	"动机":                   true, // hunger_gap 等目标发起输入
	"finding":              true, // 研究发现/交付——策略进水口业务信号
}

// minerFailureEvidencePattern 同 scope 机制失效证据词。只钦定票面两类及
// 「处置失败」自然变体——不把普通失败叙事泛化成豁免口；Go/SQL 同源防漂移。
const minerFailureEvidencePattern = `处置败|处置失败|闸坏`

var minerFailureEvidenceRe = regexp.MustCompile(minerFailureEvidencePattern)

func minerScopeKey(cls, scope string) string { return cls + "\x00" + scope }

// minerFailureEvidenceRow 行可否充任机制失效豁免证据（复审#80767根修——
// 黑名册业务升件=候选永非证据：候选自身 note 命中「闸坏」只是自叙事，
// sibling 同族行互证同样不构成独立伴随证据；证据=处置/判词/工程类
// 升件等候选外行。escClass 空=键域外行不入证）。loop/SQL 两径同函同判。
func minerFailureEvidenceRow(event, escClass, note string) bool {
	if escClass == "" || !minerFailureEvidenceRe.MatchString(note) {
		return false
	}
	return !(event == "升件" && minerNoiseClasses[escClass])
}

// minerFailureScopes 扫窗内带机制失效证据的 esc 键集。黑名册行只在
// 同 scope 已有处置败/闸坏证据时保留——否则业务事实簇永不上教训矿。
// 证据面不局限矿工签名集：处置/判词等事实行只作豁免证据，不自身成簇。
func (s *Sensor) minerFailureScopes(ctx context.Context, rows []minerRow) (map[string]bool, error) {
	out := map[string]bool{}
	for _, r := range rows {
		if minerFailureEvidenceRow(r.event, r.escClass, r.note) {
			out[minerScopeKey(r.escClass, r.escScope)] = true
		}
	}
	evrows, err := s.pool.Query(ctx, `SELECT event,esc_class,esc_scope,note FROM ops_event
		WHERE ts>now()-make_interval(hours=>$1)
		  AND esc_class IS NOT NULL AND esc_scope IS NOT NULL
		  AND note ~ $2`, minerWindowHours, minerFailureEvidencePattern)
	if err != nil {
		return nil, err
	}
	defer evrows.Close()
	for evrows.Next() {
		var ev, cls, scope, note string
		if err := evrows.Scan(&ev, &cls, &scope, &note); err != nil {
			return nil, err
		}
		if minerFailureEvidenceRow(ev, cls, note) {
			out[minerScopeKey(cls, scope)] = true
		}
	}
	return out, evrows.Err()
}

// minerResearchDelivery 研究交付升件=业务产出宣告非工程病灶。判形按
// 2026-12-07 #162 实产：seat=研究员/event=升件/无 esc_class/note 载交付。
func minerResearchDelivery(r minerRow) bool {
	return r.event == "升件" && r.seat == "研究员" && r.escClass == "" &&
		strings.Contains(r.note, "交付")
}

// minerNoise 行是否应从矿工输入面剔除。非升件签名类（驳回/异常/返修/
// 收口偏离/手感）本身已是工程过程信号，不吃业务升件黑名单。
func (r minerRow) minerNoise(failureScopes map[string]bool) bool {
	if r.lessonClass() != "升件" {
		return false
	}
	if minerResearchDelivery(r) {
		return true // 研究交付=业务产出宣告恒非工程病灶——机制失效自有工程类升件成簇，不借交付行自叙事豁免
	}
	if !minerNoiseClasses[r.escClass] {
		return false
	}
	// 复审#80767：候选自身 note 命中「处置败/闸坏」不构成豁免——豁免只认
	// failureScopes 中候选外独立证据行（同 scope 处置/判词/工程类事实）。
	return !failureScopes[minerScopeKey(r.escClass, r.escScope)]
}

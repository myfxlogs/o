// miner.go —— 教训矿工拍（T-0385）：ops_event 事件账窗聚类→签名级去重→
// 达阈起草工程教训 pending（fin_eng_lesson fin_0120）→裁定席既有无头裁流
// 入工程经验库。病灶对治：KB 沉淀靠人想起来写——升件/驳回/异常/返修/收口
// 偏离签名每天在账里产，无矿工拍=高信号教训随账沉没（T-0164 式「注释自白
// 盲区」案）。只挖不裁不修——矿工零 KB 直写，判词归裁定席；不引外部服务，
// 纯 PG 账内聚类；签名去重+日额防灌+无高信号零产（benny 沉默律）。
// T-0387 扩：载荷 target 域（lesson|skill_patch）——skill 签名命中簇产
// skill_patch 型 pending（产线/名册见 miner_skill.go）。
package hunger

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// 票面钦定值（T-0385 范围①④——慢拍窗/聚类阈/日额/签名冷却全票面给定，
// 不配键：键缺 fail-closed 语义非矿工域，常量在案同 silence.go 例）。
const (
	minerWindowHours = 12    // 慢拍扫窗（票面建议 12h——记忆面非急诊）
	minerClusterMin  = 2     // 聚类阈——同窗同签名≥2 起稿
	minerDailyCap    = 5     // 防灌日额——当日 pending 草案 ≤5
	minerDedupDays   = 7     // 签名冷却——同签名案 7d 内不重挖（pending 恒挡）
	minerTicket      = ""    // 矿工归属对象（纪元3票面亡——置空）
	minerSeat        = "探测席" // 矿工行席别（纪元3=探测席同 hungerSeat）
	// O-70530 订单归因扫描源（业主令复盘消费环②）：fin_position 已平仓
	// reason_code 同码聚类——判据码簇=「同一死法复发」教训信号（金费翻转
	// 杀谱系本环落地即该被自觉）。窗=7d 对齐签名冷却（慢拍账面非急诊）；
	// 阈=3 高于事件簇 2——单发判据是常态，同码三连=系统性病灶面。
	minerAttrWindowDays = 7
	minerAttrClusterMin = 3
)

// minerRedSet 红线类级集（fin_0111 ops_precedent_trg 同款黑名单——class 或
// scope 命中即单件高危直起稿；判词仍归裁定席，矿工不代裁）。
var minerRedSet = map[string]bool{
	"资金扩投": true, "新平台": true, "席位立换": true, "红线": true,
}

// minerRow 事件账行（矿工视野面——esc 列空值归一 ”）。
// attrCode=订单归因扫描源标记（O-70530——fin_position.reason_code 簇；
// 非空时 signature 走「订单归因:<code>」独立签名面，与事件账签名零撞）。
type minerRow struct {
	id                 int64
	seat, event        string
	ticket, note       string
	escClass, escScope string
	attrCode           string
}

// lessonClass 行→签名类（裁决行 note 驳回*=驳回签名类——T-0382 实证双写径；
// 收口行 note 含「偏离」=收口偏离签名类——票面签名集第五件；
// 会话收口行 note 含「手感=」=手感签名类——2026-11-14 内隐知识漏斗件
// 第六件:手感=干活中摸到但没落成 canon 的手感,同域复发=教训候选）。
func (r *minerRow) lessonClass() string {
	if r.event == "裁决" {
		return "驳回"
	}
	if r.event == "收口" {
		return "收口偏离"
	}
	if r.event == "会话收口" {
		return "手感"
	}
	return r.event
}

// handSlugRe 手感域键提取（手感=<slug>:<一句>——slug=域键,同域复发
// 聚类成簇;无 slug 退席别键防签名串并）。
var handSlugRe = regexp.MustCompile(`手感=([\p{L}\p{N}_-]+)`)

// signature 签名级去重键（票面钦维度）：订单归因源=「订单归因:<reason_code>」
// 独立签名面（O-70530——同码聚类簇键）；升件带类=esc_class+esc_scope 等值键；
// 其余=类+票号维度；无票行退席别键（无票无类行以席聚类防签名串并）。
func (r *minerRow) signature() string {
	if r.attrCode != "" {
		return "订单归因:" + r.attrCode
	}
	cls := r.lessonClass()
	if cls == "升件" && r.escClass != "" {
		return "升件:" + r.escClass + ":" + r.escScope
	}
	if cls == "手感" {
		if m := handSlugRe.FindStringSubmatch(r.note); m != nil {
			return "手感:" + m[1]
		}
	}
	key := r.ticket
	if key == "" {
		key = r.seat
	}
	return cls + ":" + key
}

// highRisk 单件高危直起稿面（票面「≥2 同类或单件高危」）：升件=已被升件者
// 筛过的高信号（0380 ff-merge 单件在案）；驳回=返修教训最直接信号（0382
// 种键案）；异常=熔断级自报；红线类/域升件=红线撞线件。返修/收口偏离=例程
// 形签名仍走 ≥2 聚类阈（返修为驳回机械后果同窗常并见，不双起稿）。
func (r *minerRow) highRisk() bool {
	switch r.lessonClass() {
	case "升件", "驳回", "异常":
		return true
	}
	return minerRedSet[r.escClass] || minerRedSet[r.escScope]
}

// mineCluster 同签名簇（证据行保序——id 升序落库锚定）。
// min=簇阈（事件簇=minerClusterMin 票面钉 2；订单归因簇=minerAttrClusterMin
// 3——O-70530 spec 钦「同码聚类≥3即升件」）。
type mineCluster struct {
	sig  string
	min  int
	rows []minerRow
}

// clusterMinOf 簇阈分派（签名面→阈——订单归因签名前缀独立判，事件簇照旧）。
func clusterMinOf(sig string) int {
	if strings.HasPrefix(sig, "订单归因:") {
		return minerAttrClusterMin
	}
	return minerClusterMin
}

// MineLessons 矿工一拍：扫窗聚类→签名去重→达阈/高危起草 pending。
// 返回本拍起草数（环级日志面——零产即零，沉默律不落空行）。
func (s *Sensor) MineLessons(ctx context.Context) (int, error) {
	rows, err := s.minerScan(ctx)
	if err != nil {
		return 0, fmt.Errorf("矿工扫窗: %w", err)
	}
	// O-70530 订单归因扫描源并入同簇面（签名前缀独立——两源簇零互染；
	// 扫描读败=矿工拍败上抛不产半成品，同 minerScan 律）。
	attrRows, err := s.minerAttrScan(ctx)
	if err != nil {
		return 0, fmt.Errorf("矿工归因扫窗: %w", err)
	}
	rows = append(rows, attrRows...)
	clusters := map[string]*mineCluster{}
	failureScopes, err := s.minerFailureScopes(ctx, rows)
	if err != nil {
		return 0, fmt.Errorf("矿工机制失效证据扫窗: %w", err)
	}
	for _, r := range rows {
		if r.minerNoise(failureScopes) {
			continue // 业务感知/卫生/动机信号不是工程病灶——无机制失效证据不进矿
		}
		sig := r.signature()
		c := clusters[sig]
		if c == nil {
			c = &mineCluster{sig: sig, min: clusterMinOf(sig)}
			clusters[sig] = c
		}
		c.rows = append(c.rows, r)
	}
	// 定排（count desc→sig asc——日额截断面可复现）。
	var sigs []string
	for sig := range clusters {
		sigs = append(sigs, sig)
	}
	sort.Slice(sigs, func(i, j int) bool {
		a, b := clusters[sigs[i]], clusters[sigs[j]]
		if len(a.rows) != len(b.rows) {
			return len(a.rows) > len(b.rows)
		}
		return a.sig < b.sig
	})
	produced := 0
	for _, sig := range sigs {
		c := clusters[sig]
		hit := len(c.rows) >= c.min
		for _, r := range c.rows {
			hit = hit || r.highRisk()
		}
		if !hit {
			continue // 未达阈且无高危——零产
		}
		ok, err := s.minerCapLeft(ctx)
		if err != nil {
			return produced, err
		}
		if !ok {
			break // 日额闸截断——今日稿额尽
		}
		dup, err := s.minerDup(ctx, sig)
		if err != nil {
			return produced, err
		}
		if dup {
			continue // 同签名重扫=去重不产
		}
		// T-0387 产线分流：skill 签名命中→skill_patch 型（日额 ≤2——
		// canon 高权文本面更严闸；额尽降级 lesson 不丢信号）。
		target := "lesson"
		skill, hits := matchSkillSig(c)
		if skill != "" {
			pok, err := s.minerPatchCapLeft(ctx)
			if err != nil {
				return produced, err
			}
			if pok {
				target = "skill_patch"
			}
		}
		if err := s.minerDraft(ctx, c, target, skill, hits); err != nil {
			return produced, err
		}
		produced++
	}
	return produced, nil
}

// minerScan 事件账窗行（签名集：升件/驳回/异常/返修＋裁决 note 驳回*双写件
// ＋收口 note 含「偏离」＋会话收口 note 含「手感=」——票面钦六类签名）。
func (s *Sensor) minerScan(ctx context.Context) ([]minerRow, error) {
	rows, err := s.pool.Query(ctx, `SELECT id,seat,event,ticket,note,
		COALESCE(esc_class,''),COALESCE(esc_scope,'') FROM ops_event
		WHERE ts>now()-make_interval(hours=>$1)
		  AND (event IN ('升件','驳回','异常','返修')
		       OR (event='裁决' AND note LIKE '驳回%')
		       OR (event='收口' AND note LIKE '%偏离%')
		       OR (event='会话收口' AND note ~ '手感='))
		ORDER BY id`, minerWindowHours)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []minerRow
	for rows.Next() {
		var r minerRow
		if err := rows.Scan(&r.id, &r.seat, &r.event, &r.ticket, &r.note,
			&r.escClass, &r.escScope); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// minerAttrScan 订单归因扫描源（O-70530 复盘消费环②——业主点破「O 只
// 消费经济经验库静态知识缺订单级实战复盘动态教训」）：fin_position 已平仓
// reason_code 簇源——同一死法复发=系统性病灶信号（金费翻转杀谱系形）。
// 簇键=reason_code（判据码规范化词表 posreason 单源）；simdrill 演习仓
// 排除（演习死法非实战教训——template_ref 前缀同 venue_pos_beat 口径）；
// 证据锚=fin_position.id（evidence_ids 载荷语义=源表行 id——簇签名
// 「订单归因:<code>」+Event=订单归因 消费面可判源别）。
func (s *Sensor) minerAttrScan(ctx context.Context) ([]minerRow, error) {
	rows, err := s.pool.Query(ctx, `SELECT p.id,p.reason_code,p.inst_id,
		COALESCE(p.settled_amount,0),COALESCE(p.settled_ccy,''),
		COALESCE(s.template_ref,'')
		FROM fin_position p LEFT JOIN fin_strategy s ON s.id=p.strategy_ref
		WHERE p.state='closed' AND p.reason_code IS NOT NULL
		  AND p.closed_at>now()-make_interval(days=>$1)
		  AND COALESCE(s.template_ref,'') NOT LIKE 'simdrill%'
		ORDER BY p.id`, minerAttrWindowDays)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []minerRow
	for rows.Next() {
		var id int64
		var code, inst, ccy, tmpl string
		var settled float64
		if err := rows.Scan(&id, &code, &inst, &settled, &ccy, &tmpl); err != nil {
			return nil, err
		}
		out = append(out, minerRow{
			id: id, seat: code, event: "订单归因",
			attrCode: code,
			note: fmt.Sprintf("fin_position#%d %s 死法=%s 实现=%+.2f%s（族=%s）",
				id, inst, code, settled, ccy, tmpl)})
	}
	return out, rows.Err()
}

// minerCapLeft 日额闸（当日已产行 < minerDailyCap 才放行——本拍已落库行
// 随查询自见勿重复计；天然日界用 PG 日界与落库 ts 同源）。
func (s *Sensor) minerCapLeft(ctx context.Context) (bool, error) {
	var n int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM fin_eng_lesson
		WHERE ts>=date_trunc('day',now())`).Scan(&n); err != nil {
		return false, fmt.Errorf("矿工日额读败: %w", err)
	}
	return n < minerDailyCap, nil
}

// minerDup 签名级去重：同签名 pending 恒挡；任意态 7d 冷却内重扫不产
// （verdicted 案冷却期外复发=新案可再挖——判词行不挡新病灶）。
func (s *Sensor) minerDup(ctx context.Context, sig string) (bool, error) {
	var n int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM fin_eng_lesson
		WHERE signature=$1 AND (status='pending'
		    OR ts>now()-make_interval(days=>$2))`,
		sig, minerDedupDays).Scan(&n); err != nil {
		return false, fmt.Errorf("矿工签名去重读败: %w", err)
	}
	return n > 0, nil
}

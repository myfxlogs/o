// desklife_lifecycle.go —— O-70090 票生命周期闭环三新扫（挂
// ProbeDeskLifecycle 同槽，单面败上抛归 hungerTick 自报位）：
//
// ①deskLandingSweep 落定事实销——码面票「无回执亦见证」：支名含
//
//	票号（desk.id∪note 内 O-/工单#号集）的落成/落地行在账且无更新
//	落地拒→close。直部署票（会话ff/历史deploypipe）落成行在账但回执
//	族缺席时，旧交付实据扫永不触发=僵尸生成器根修。
//
// ②deskDeliveredSweep 非码支——ticketLandState 拆 sawSha：无 sha
//
//	指纹票（调研/普查/审计）契形回执+证据=在案→close。原
//	ticketLanded 对非码恒 false=非码票永挂实证根修。
//
// 禁误杀硬条款同 desklife：claimed/rulable/susp 非空票一律不碰；
// 落定销/废案销均 seat=落地件 处置「工单#N 销——%」sem_gate 在册形。
package hunger

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"time"
)

const deskLifespanEscClass = "desk_lifespan"

var (
	deskBranchRe  = regexp.MustCompile(`支=([A-Za-z0-9][A-Za-z0-9._/-]*)`)
	deskTicketNum = regexp.MustCompile(`O-([0-9]+)|工单#([0-9]+)`)
	deskSuspTid   = regexp.MustCompile(`工单#([0-9]+)`)
	deskSuspHours = regexp.MustCompile(`挂起期限=([0-9]+)h`)
)

// ticketNums 票→支名候选号集：desk.id 本体 + ticket_no(O号票面——
// O代票支名/回执载O号非行id，号集缺一即失配) + note 内 O-/工单# 号
// （「待派 O-60950」类票支号=O 号非 desk.id——多源缺一不可）。
// O-99590：note 引证收窄=首个命中单条——「工单#A…工单#B」多引叙事
// 票把 B 也收进支名候选，B 支落成即误销本票（#12643/#17112/#19499
// 引证误销案族同源面；首引=主语位约定与 ops_act_parse rel0 同律，
// 深位引证不再充当支名指纹）。
func ticketNums(id int64, note, ticketNo string) []string {
	set := map[string]bool{strconv.FormatInt(id, 10): true}
	if ticketNo != "" {
		set[ticketNo] = true
	}
	if m := deskTicketNum.FindStringSubmatch(note); m != nil {
		for _, g := range m[1:] {
			if g != "" {
				set[g] = true
			}
		}
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	return out
}

// branchHasNum 支名路径段命中票号——(^|/)num([^0-9]|$)：前导必须
// 段界（/或首），尾界非数字——sha/长号内嵌子串不误中。
// O-99590：段内号可带 o/O 前缀（fix/o70440-x 现行支名族——旧判据
// 只认纯数字段界，o 前缀支名结构性失明：#79307 O-70440 落成+部署
// 毕仍挂开实证）；[oO]? 可选不破坏纯数字段兼容，段界锚防 o170440
// 类长号误中（o 后仍须全号+非数字尾界）。
func branchHasNum(branch string, nums []string) bool {
	for _, n := range nums {
		if regexp.MustCompile(`(^|/)[oO]?` + n + `([^0-9]|$)`).MatchString(branch) {
			return true
		}
	}
	return false
}

// deskLandingSweep 落定事实销：落成/落地行全域装载一次，逐票候选
// 号集配支名——落成 ts>filed_ts 在账且同支无更新 落地拒（拒于落成
// 后=返修在飞不销）→close。幂等：closed 票不入扫面。
func (s *Sensor) deskLandingSweep(ctx context.Context) error {
	type ev struct {
		ts   time.Time
		note string
	}
	load := func(q string) ([]ev, error) {
		rows, err := s.pool.Query(ctx, q)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []ev
		for rows.Next() {
			var e ev
			if err := rows.Scan(&e.ts, &e.note); err != nil {
				return nil, err
			}
			out = append(out, e)
		}
		return out, rows.Err()
	}
	// O-99590 落定事实面收窄：落地件/落地 行 note 前缀白名单
	// ^(落成|落地 |结案)——列车入列（入队快照非落地）、落地败
	// （合并失败）、落地暂缓皆非落定事实；旧全量装载把入队/败局
	// 行尖=当落定证成（与 fin_ticket_lifecycle ev 分类
	// 'train'/'reject'/'landed' 同判据——两径同源律；「落地 」
	// 尾空格形=手工合实证行 落地 支=X 合=sha 在案——lifecycle
	// landed 集漏此形，本扫面如实收，视图侧缺口另案）。落地败
	// 行另入 rejects 面——同支败行新于落成=返修在飞不销（旧径
	// 败行尖=字面命中假证成）。
	lands, err := load(`SELECT ts, note FROM ops_event
		WHERE ts > now()-interval '30 days'
		  AND (event='落成' OR (seat='落地件' AND event='落地'
		    AND note ~ '^(落成|落地 |结案)'))`)
	if err != nil {
		return fmt.Errorf("落定事实面读败: %w", err)
	}
	rejects, err := load(`SELECT ts, note FROM ops_event
		WHERE ts > now()-interval '30 days'
		  AND (event='落地拒' OR (seat='落地件' AND event='落地'
		    AND note ~ '^落地败'))`)
	if err != nil {
		return fmt.Errorf("落地拒面读败: %w", err)
	}
	// 支名→(最后落成ts, 最后拒ts) 配对
	landTs := map[string]time.Time{}
	for _, l := range lands {
		for _, m := range deskBranchRe.FindAllStringSubmatch(l.note, -1) {
			if t, ok := landTs[m[1]]; !ok || l.ts.After(t) {
				landTs[m[1]] = l.ts
			}
		}
	}
	rejTs := map[string]time.Time{}
	for _, r := range rejects {
		for _, m := range deskBranchRe.FindAllStringSubmatch(r.note, -1) {
			if t, ok := rejTs[m[1]]; !ok || r.ts.After(t) {
				rejTs[m[1]] = r.ts
			}
		}
	}
	rows, err := s.pool.Query(ctx, `SELECT id, filed_ts, COALESCE(note,''), COALESCE(ticket_no,'') FROM ops_ticket_desk
		WHERE closed IS NOT TRUE AND susp_until IS NULL AND rulable IS NOT TRUE`)
	if err != nil {
		return fmt.Errorf("落定销票面读败: %w", err)
	}
	type cand struct {
		id       int64
		filed    time.Time
		note     string
		branch   string
		landedAt time.Time
	}
	var cands []cand
	for rows.Next() {
		var id int64
		var filed time.Time
		var note, ticketNo string
		if err := rows.Scan(&id, &filed, &note, &ticketNo); err != nil {
			rows.Close()
			return fmt.Errorf("落定销票扫败: %w", err)
		}
		nums := ticketNums(id, note, ticketNo)
		for br, lt := range landTs {
			if lt.After(filed) && branchHasNum(br, nums) {
				if rt, ok := rejTs[br]; ok && rt.After(lt) {
					continue // 同支拒新于落=返修在飞
				}
				cands = append(cands, cand{id, filed, note, br, lt})
				break // 一票一支即足销——取首个命中支
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("落定销票迭代败: %w", err)
	}
	for _, c := range cands {
		if _, err := s.pool.Exec(ctx,
			`INSERT INTO ops_event(seat,event,ticket,note)
			 VALUES($1,'处置','工单',$2)`,
			"落地件",
			fmt.Sprintf("工单#%d 销——落定事实销（支=%s 落成行在账 %s——见证环O-70090）",
				c.id, c.branch, c.landedAt.Format("2006-01-02 15:04"))); err != nil {
			return fmt.Errorf("落定事实销行写败 id=%d: %w", c.id, err)
		}
	}
	return nil
}

// desklife_dangling.go —— O-70330 销票免疫闸：dangling 交付拒销+
// 周期探针（desklife_landpair.go 同票拆件——check-lines 300 棘轮；
// 票态/判词面=desklife_dangleclose.go、git 判面=desklife_danglegit.go
// +desklife_danglecontent.go）。
//
// 病灶实证（O-62622 假闭环）：施工收口 sha=4a6f3b61 在 git 在账但
// dangling 在 master 祖先链外——desk 仍销票 closed，产物 292 行
// digest 从未落仓=调研成果蒸发（私有记忆禁单存同构：commit
// dangling=会话蒸发）。销票≠落地——票生命周期终态=产物落 master
// 非事件行闭合（canon 销票≠落地条目在案）。
//
// 三件：①销票闸——closed 票收口据 sha 全不在 master（四径判：
// 祖先∥patch 等价∥票锚等价∥内容等价——desklife_danglegit/content）
// →复开
// 拒销+升件；②dangling probe——open 票据 sha 不在 master 超 24h=
// 在飞件升件，closed=假闭环升件（惧值高——交付物蒸发面）；③自愈
// 径——检出 dangling 时 merge-tree 三方合判 cherry-pick 干净度写
// 进升件 note（62622 人工修复路径机械化——外席一键判可修/需人工）。
// 非交付判词豁免（desklife_dangleclose）：销——首句判留种/误诊/
// 判废/幻票重立/已被覆盖等=销票本不主张 git 交付，检出免检——
// O-35179 判废支/O-25524 留种/O-46775 幻票重立全账实证防假阳。
//
// git 面仅宿主在场（desklifeGitFn 同闸——o-core 容器无 git 无
// /opt/o 退化零回归）；真实拍点=tools/desklifebeat land_queue 拍
// （每拍 fetch 保鲜 origin/master——constarve 同口径）。落地判三径：
// merge-base --is-ancestor（merge/ff/直推）∥ git cherry '-'（patch
// 等价——cherry-pick/rebase/重提交移位面，O-62622 实证：收口 sha
// dangling 但同 patch 275f0bdcd 已落仓=非假闭环）∥ 内容等价（rebase
// 上下文漂移/跳号改名/压并面——post-image blob 史集∥distinctive 行
// 覆盖，O-70330 全账 13 例假阳实证补径）。
package hunger

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	deskDanglingInflightEscClass = "dangling_inflight"  // 在飞件——收口据 sha 不在 master 超阈
	deskDanglingFakeEscClass     = "dangling_fakeclose" // 假闭环——已销票产物蒸发（惧值高）
	deskDanglingInflightHours    = 24                   // 在飞陈旧阈——正常 landq 管道窗内不报
	deskDanglingReopenWindow     = 72 * time.Hour       // 拒销窗——新近 illegitimate 销回开；旧账归升件交裁
)

var (
	// desklifeLandedFn 交付落地主判注入缝（单测覆写——生产=真 git
	// 祖先∥patch 等价∥内容等价三径，desklife_danglegit.go）。
	desklifeLandedFn func(ctx context.Context, sha string) (bool, error) = defaultDesklifeLanded
	// desklifePickCleanFn 自愈径 cherry-pick 干净判注入缝（merge-tree
	// 三方合——生产真 git，单测覆写）。
	desklifePickCleanFn func(ctx context.Context, sha string) (bool, error) = defaultDesklifePickClean
)

// 交付据行 sha/票号提取正则（ticketLandState 谓词同源单一出处——
// O-70330 dangling 检出与落地机检共用，禁两处各写一份漂移）。
var (
	deskTipKeyRe    = regexp.MustCompile(`(?:^|[\s@,，;；()（）])(?:sha=|支尖=|尖末=|尖=)([0-9a-f]{40})(?:[^0-9a-f]|$)`)
	deskStampRe     = regexp.MustCompile(`check-green-([0-9a-f]{40})(?:[^0-9a-f]|$)`)
	deskNoteORe     = regexp.MustCompile(`O-([0-9]+)`)
	deskNoteHashRe  = regexp.MustCompile(`工单#([0-9]+)`)
	deskTicketColRe = regexp.MustCompile(`^(?:O-|工单#)?([0-9]+)$`)
)

// deskNoteShasSplit 据行 sha 提取分层：tip=显式支尖键（sha=/支尖=/
// 尖末=/尖= 40hex——交付指纹主键）；stamp=check-green- 戳指纹中不
// 在 tip 面者（佐证面——tip 缺席时兜底）。同 sha 归 tip（戳=支尖
// 同指一物）。
func deskNoteShasSplit(note string) (tip, stamp []string) {
	seen := map[string]bool{}
	add := func(re *regexp.Regexp, dst *[]string) {
		for _, m := range re.FindAllStringSubmatch(note, -1) {
			if !seen[m[1]] {
				seen[m[1]] = true
				*dst = append(*dst, m[1])
			}
		}
	}
	add(deskTipKeyRe, &tip)
	add(deskStampRe, &stamp)
	return tip, stamp
}

// deskNoteShas 据行 sha 提取合并面（tip 优先 stamp 兜底——
// ticketLandState 落地机检同源口径）。
func deskNoteShas(note string) []string {
	tip, stamp := deskNoteShasSplit(note)
	return append(tip, stamp...)
}

// deskRowTids 据行票号三源提取（note O-N∥工单#N ∨ ticket 列整值
// ——ticketLandState 票号谓词同族口径；O-99590 后 EXISTS 支收窄=
// note 引证头锚 ^.{0,80}+ticket_no 臂，本提取面有意保持全量——
// dangling 是检出面非销闸，散文引用多票各记一笔=多查不错放
// （fail-visible 向）；ticket_no→desk.id 解耦属 O 代票同族盲区，
// 检出漏报方向保守不误报，另案处理）。
func deskRowTids(note, ticket string) []int64 {
	seen := map[int64]bool{}
	var out []int64
	add := func(s string) {
		if n, err := strconv.ParseInt(s, 10, 64); err == nil && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	for _, m := range deskNoteORe.FindAllStringSubmatch(note, -1) {
		add(m[1])
	}
	for _, m := range deskNoteHashRe.FindAllStringSubmatch(note, -1) {
		add(m[1])
	}
	if m := deskTicketColRe.FindStringSubmatch(strings.TrimSpace(ticket)); m != nil {
		add(m[1])
	}
	return out
}

// deskDanglingHit dangling 检出件（scan→sweep/dry-run 同源）。
type deskDanglingHit struct {
	tid     int64
	closed  bool
	closeTs time.Time // 末次 close/reopen act ts（closed=true 时=close ts）
	claimTs time.Time // 最新含 sha 据行 ts
	shas    []string  // 主张 sha 集（tip 键优先 stamp 兜底——deskNoteShas 序）
	detail  string    // 自愈径判词（cherry-pick 干净度）
}

// DeskDanglingScan 全账 dangling 检出（只读——dry-run/闸/探三面
// 同源）：①据行全量扫（谓词与 ticketLandState 逐字同源——完工|
// 候审|施工收口|工单完工|回执 事件族 ∨ note 头 40 字内回执词位 ∨
// 处置行^O-N…@sha；复审过/复审席/落地件豁免同）；②Go 面提 sha+票
// 号三源，逐票取最新含 sha 据行=当前交付主张；③closed 态+末次
// close/reopen ts 走 ops_event_act（全账——desk 视图 30d 窗判不了
// 假闭环旧账）；④非交付判词豁免——closed 票末次销 verdict 首句判
// 留种/误诊/判废等=销票不主张 git 交付免检（desklife_dangleclose）；
// ⑤可裁票（closed∥open 陈旧>24h——新鲜在飞=正常 landq 管道窗不报）
// sha 集逐枚落地主判，任一落地=交付在案不 dangling。git 面缺席=
// 空集零回归；单 sha 判败=跳票不指控（fail-closed）。
func (s *Sensor) DeskDanglingScan(ctx context.Context) ([]deskDanglingHit, error) {
	if desklifeGitFn == nil || !desklifeGitFn(ctx) {
		return nil, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT r.ts, r.note, COALESCE(r.ticket,'')
		FROM ops_event r
		WHERE ((r.event ~ '完工|候审|施工收口|工单完工|回执'
		  OR r.note ~ '^.{0,40}(完工回执|完工推支候审|候审回执|施工收口)'
		  OR (r.event='处置' AND r.note ~ '^O-[0-9]+[^@]*@[0-9a-f]{9,40}'))
		  AND r.note !~ '^复审过[[:space:]]*sha=' AND r.seat NOT IN ('复审席','落地件'))`)
	if err != nil {
		return nil, fmt.Errorf("dangling 据面读败: %w", err)
	}
	type claim struct {
		ts   time.Time
		shas []string
	}
	claims := map[int64]*claim{}
	for rows.Next() {
		var ts time.Time
		var note, ticket string
		if err := rows.Scan(&ts, &note, &ticket); err != nil {
			rows.Close()
			return nil, fmt.Errorf("dangling 据扫败: %w", err)
		}
		tip, stamp := deskNoteShasSplit(note)
		shas := tip
		if len(shas) == 0 {
			shas = stamp // 无支尖键据行——戳指纹兜底作主张集
		}
		if len(shas) == 0 {
			continue
		}
		for _, tid := range deskRowTids(note, ticket) {
			if c := claims[tid]; c == nil || ts.After(c.ts) {
				claims[tid] = &claim{ts: ts, shas: shas}
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("dangling 据迭代败: %w", err)
	}
	tids := make([]int64, 0, len(claims))
	for tid := range claims {
		tids = append(tids, tid)
	}
	status, err := s.deskCloseState(ctx, tids)
	if err != nil {
		return nil, err
	}
	verdicts, err := s.deskCloseVerdicts(ctx)
	if err != nil {
		return nil, err
	}
	staleBefore := time.Now().Add(-time.Duration(deskDanglingInflightHours) * time.Hour)
	landed := map[string]bool{}
	var hits []deskDanglingHit
	for tid, c := range claims {
		st, ok := status[tid]
		if !ok {
			continue // 非真票（note 散引票号）——与 desk 视图票籍对齐跳过
		}
		if st.closed {
			// 非交付判词豁免：销——首句判留种/误诊/判废/幻票重立等
			// =销票按裁定本不主张 git 交付落 master——dangling 检出
			// 对其免检（判废支交付物本就不该落地，检出=假阳性）。
			if deskNonDeliverVerdict(verdicts[tid]) {
				continue
			}
		} else if !c.ts.Before(staleBefore) {
			continue // 新鲜在飞=正常 landq 管道窗——不报
		}
		delivered, bad := false, false
		for _, sha := range c.shas {
			l, seen := landed[sha]
			if !seen {
				var err error
				if l, err = desklifeLandedFn(ctx, sha); err != nil {
					bad = true
					break
				}
				landed[sha] = l
			}
			if l {
				delivered = true
				break
			}
		}
		if bad || delivered {
			continue // 判败跳票不指控 / 任一主张 sha 落地=交付在案
		}
		hits = append(hits, deskDanglingHit{
			tid: tid, closed: st.closed, closeTs: st.lrTs,
			claimTs: c.ts, shas: c.shas, detail: s.deskPickHints(ctx, c.shas),
		})
	}
	return hits, nil
}

// deskDanglingSweep 销票免疫闸+在飞探执行面：closed+dangling→假闭环
// 升件（惧值高——产物蒸发面）+新近销（72h 窗）复开拒销；open+
// 陈旧 dangling→在飞件升件。dedup=deskEscOnce 24h 窗（持续态每
// 日一条保 pending 活——修复即清零自愈）。
func (s *Sensor) deskDanglingSweep(ctx context.Context) error {
	hits, err := s.DeskDanglingScan(ctx)
	if err != nil {
		return err
	}
	for _, h := range hits {
		scope := strconv.FormatInt(h.tid, 10)
		shas := deskSha12s(h.shas)
		if h.closed {
			note := fmt.Sprintf("dangling交付假闭环：工单#%d 已销但收口据 sha=%s 祖先∥patch等价∥内容等价三径皆否——交付物蒸发面（销票≠落地——O-70330闸）；%s；复活径=外席落地后再销∥处置裁定",
				h.tid, shas, h.detail)
			if err := s.deskEscOnce(ctx, deskDanglingFakeEscClass, scope, note, 24); err != nil {
				return err
			}
			// 销票闸①：新近 illegitimate 销→复开拒销（append-only
			// latest-of{close,reopen} 语义——fin_0341 在案）；旧账
			// 归升件交裁不自动复开（防陈年票洪泛回桌）。
			if h.closeTs.Add(deskDanglingReopenWindow).After(time.Now()) {
				if _, err := s.pool.Exec(ctx,
					`INSERT INTO ops_event(seat,event,ticket,note)
					 VALUES($1,'处置','工单',$2)`,
					"自我", // 落地件×处置矩阵只放行「工单#% 销——%」形——复开行归自我席（机杀挂起同席先例）
					fmt.Sprintf("工单#%d 复开——dangling交付拒销：收口据 sha=%s 祖先∥patch等价∥内容等价三径皆否=产物蒸发面拒销（O-70330销票免疫闸——落地后可再销）",
						h.tid, shas)); err != nil {
					return fmt.Errorf("dangling 拒销复开写败 id=%d: %w", h.tid, err)
				}
			}
			continue
		}
		note := fmt.Sprintf("dangling交付在飞：工单#%d 收口据 sha=%s 祖先∥patch等价∥内容等价三径皆否已>%dh——落地/续期/销案裁定（O-70330闸）；%s",
			h.tid, shas, deskDanglingInflightHours, h.detail)
		if err := s.deskEscOnce(ctx, deskDanglingInflightEscClass, scope, note, 24); err != nil {
			return err
		}
	}
	return nil
}

// desklife_dangleclose.go —— O-70330 dangling 闸票态/判词面拆件
// （desklife_dangling.go 300 棘轮拆分先例同 desklife_landpair）：
// closed 态+末次 close/reopen act ts 批量裁、末次销判词 verdict 提取
// （非交付判词=销票不主张 git 交付免检）、自愈径 cherry-pick 干净
// 度判词件。
package hunger

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// deskCloseReVerdict 销行票号+判词引锚：note 内一切「工单#N 销——」
// 形各记一笔（#46880 单行三票销实证——FindAll 逐票隔离 verdict 段）。
// 销字形放宽 已销/判销/销案 同锚——ops_act_parse close 谓词词表
// 比「销——」宽，判词面不得比 act 面窄（漏判=非交付票被当交付主张）。
var deskCloseReVerdict = regexp.MustCompile(`工单#([0-9]+) ?(?:已销|判销|销案|销)——`)

// deskNonDeliverRe 非交付判词标记集（销——后首句内）：留种/误诊/
// 判废/幻票重立/已被覆盖/壳票/以0交回/销案留种等=销票按裁定本不
// 主张 git 交付落 master——dangling 检出对其免检（O-35179 判废支、
// O-25524 留种、O-46775 幻票重立实证——交付物按裁定不该落地，检出
// =假阳性）。仅扫 verdict 首句（——/；/;/| 前）——「销案留种行在案
// append-only可溯」尾锅炉不伤交付判词（#76046 产物digest已落账实证）。
var deskNonDeliverRe = regexp.MustCompile(
	`留种|被.{0,30}覆盖|壳票|误诊|幻票|判废|弃案|作废|驳回|判死|不并|撤回|以0交回|销案|归位|清零|重立|退回|不采纳|零交付|非码件|簿记件`)

// deskCloseState 票 closed 态+末次 close/reopen act ts 批量裁
// （ops_event_act 全账——与 desk 视图 latest-of{close,reopen} 同
// 判据；票籍=event='工单' 行在册者，散引票号不在结果=跳过）。
func (s *Sensor) deskCloseState(ctx context.Context, tids []int64) (map[int64]struct {
	closed bool
	lrTs   time.Time
}, error) {
	out := map[int64]struct {
		closed bool
		lrTs   time.Time
	}{}
	if len(tids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT e.id, lr.act, lr.ts
		FROM ops_event e
		LEFT JOIN LATERAL (
		  SELECT a.act, a.ts FROM ops_event_act a
		  WHERE a.rel=e.id AND a.ts>e.ts AND a.act IN ('close','reopen')
		  ORDER BY a.ts DESC LIMIT 1) lr ON true
		WHERE e.event='工单' AND e.id = ANY($1)`, tids)
	if err != nil {
		return nil, fmt.Errorf("dangling 票态读败: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var act *string
		var ts *time.Time
		if err := rows.Scan(&id, &act, &ts); err != nil {
			return nil, fmt.Errorf("dangling 票态扫败: %w", err)
		}
		st := struct {
			closed bool
			lrTs   time.Time
		}{closed: act != nil && *act == "close"}
		if ts != nil {
			st.lrTs = *ts
		}
		out[id] = st
	}
	return out, rows.Err()
}

// deskCloseVerdicts 各票末次销判词 verdict 首句（map[tid]verdict——
// 最新 销—— 行赢；多票同行各记一笔）。verdict=销——后至首个
// ——/；/;/| 或下一「工单#」前的判词段。查询全量 销—— 行一次（~3k
// 行/76k 账——与据面扫同级开销，landq 拍距内可承）。
func (s *Sensor) deskCloseVerdicts(ctx context.Context) (map[int64]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT ts, note FROM ops_event
		WHERE event='处置' AND note ~ '销.{0,4}——' ORDER BY ts`)
	if err != nil {
		return nil, fmt.Errorf("dangling 判词面读败: %w", err)
	}
	defer rows.Close()
	type vw struct {
		ts      time.Time
		verdict string
	}
	latest := map[int64]vw{}
	for rows.Next() {
		var ts time.Time
		var note string
		if err := rows.Scan(&ts, &note); err != nil {
			return nil, fmt.Errorf("dangling 判词扫败: %w", err)
		}
		for _, m := range deskCloseReVerdict.FindAllStringSubmatchIndex(note, -1) {
			tid, err := strconv.ParseInt(note[m[2]:m[3]], 10, 64)
			if err != nil {
				continue
			}
			seg := note[m[1]:]
			if i := strings.Index(seg, "工单#"); i >= 0 && i > 0 {
				seg = seg[:i]
			}
			if i := strings.Index(seg, "|"); i >= 0 {
				seg = seg[:i]
			}
			// O-99870：rune 截——字节截可劈开 UTF-8 多字节符产非法串
			// （verdict 现仅内存判读不入库，同类病灶顺手根修防再流入）。
			if rs := []rune(seg); len(rs) > 150 {
				seg = string(rs[:150])
			}
			// verdict 首句————/；/; 前截（判词分句界）
			cut := len(seg)
			for _, d := range []string{"——", "；", ";"} {
				if i := strings.Index(seg, d); i >= 0 && i < cut {
					cut = i
				}
			}
			v := strings.TrimSpace(seg[:cut])
			if cur, ok := latest[tid]; !ok || ts.After(cur.ts) {
				latest[tid] = vw{ts: ts, verdict: v}
			}
		}
	}
	out := map[int64]string{}
	for tid, w := range latest {
		out[tid] = w.verdict
	}
	return out, rows.Err()
}

// deskNonDeliverVerdict 非交付判词判（verdict 首句标记命中=销票
// 不主张 git 交付——dangling 检出免检面）。
func deskNonDeliverVerdict(verdict string) bool {
	return verdict != "" && deskNonDeliverRe.MatchString(verdict)
}

// deskPickHints 自愈径判词（spec③——dangling 检出时 merge-tree
// 三方合判 cherry-pick 干净度）：每 sha 一枚「cherry-pick <12>
// （干净|有冲突|判败）」，封顶 3 枚防 note 爆（主张集通常 1 枚）。
func (s *Sensor) deskPickHints(ctx context.Context, shas []string) string {
	var parts []string
	for i, sha := range shas {
		if i >= 3 {
			break
		}
		verdict := "判败"
		if desklifePickCleanFn != nil {
			if clean, err := desklifePickCleanFn(ctx, sha); err == nil {
				if clean {
					verdict = "干净"
				} else {
					verdict = "有冲突"
				}
			}
		}
		parts = append(parts, fmt.Sprintf("cherry-pick %s（%s）", sha[:12], verdict))
	}
	if len(parts) == 0 {
		return ""
	}
	return "自愈径=" + strings.Join(parts, "∥")
}

// deskSha12s sha 集→note 片段（前 12 位∥连——全 sha 在据行可溯，
// note 只载判读够用指纹）。
func deskSha12s(shas []string) string {
	var parts []string
	for _, s := range shas {
		if len(s) >= 12 {
			parts = append(parts, s[:12])
		} else {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "∥")
}

// DeskDanglingDryRun O-70330 验收/巡检面：全账 dangling 检出只读
// 报告行（不落 act/升件——desklifebeat -dry-run 与全账零假阳性
// 验收共用；git 面缺席=空集）。
func (s *Sensor) DeskDanglingDryRun(ctx context.Context) ([]string, error) {
	hits, err := s.DeskDanglingScan(ctx)
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, h := range hits {
		state := "open"
		if h.closed {
			state = "closed"
		}
		lines = append(lines, fmt.Sprintf("dangling hit tid=%d state=%s claimTs=%s shas=%s %s",
			h.tid, state, h.claimTs.Format("01-02 15:04"), deskSha12s(h.shas), h.detail))
	}
	return lines, nil
}

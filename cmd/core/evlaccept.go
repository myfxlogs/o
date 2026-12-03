// evlaccept.go —— 阶梯 shadow 验收审计拍（工单O-60490；canonical=
// docs/designs/evidence-ladder-acceptance.md——复算口径/词表/判据层）。
//
//	审计对象=已落 ops_event 的 evidence_ladder 帧：段字段重建
//	evladder.Input→重走 Level→Suggest→NextTier（滞回史=内存孪生
//	evlHistOf 同 12 行窗语义）对拍当时发布的 lvl/rsug/sug——
//	只读复算零闸接零决策零回写，对 C1 判据语义零改动。
//	族在场缺口（fam_absent=产源读败跳族/fam_stale=枚举漂移）由
//	evlSubjects 枚举对拍末帧段面供给。
package main

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"o/internal/portfolio/evladder"
)

// evlAuditFam 单族审计聚合——跨审帧命中+末帧旗标（mi/eg/mv/hb）。
type evlAuditFam struct {
	key     string
	seen    int      // 审帧中在场数
	hits    int      // rc=match 帧数
	mism    int      // mismatch 帧数
	mismFs  string   // 首个 mismatch 的字段csv@帧序（帧序0=最新）
	mi      []string // 末帧 missing_input 旗标
	eg      []string // 末帧 evidence_gap 旗标
	mv      string   // 末帧 would-move（emitted rsug vs act）
	hb      bool     // 末帧滞回拦升（rsug>sug）
	parse   bool     // 段解析异常（lvl/rsug/sug 异形）
	inEnum  bool     // 当前枚举在册
	inFrame bool     // 末帧在场
}

// evAcceptBeat 验收审计拍——末 audit_frames 帧逐帧逐族复算对拍，
// 聚合命中率+反例清单落 evl_accept 量表（同纹抑闸同拍节）。
func (c coreService) evlAcceptBeat(ctx context.Context) {
	cfg := c.evlCfg()
	rows, err := c.pool.Query(ctx, `SELECT note FROM ops_event
		WHERE event='量表' AND ticket='evidence_ladder'
		ORDER BY id DESC LIMIT $1`, cfg.auditFrames+12)
	if err != nil {
		return
	}
	var notes []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err == nil {
			notes = append(notes, n)
		}
	}
	rows.Close()
	k := cfg.auditFrames
	if len(notes) < k {
		k = len(notes)
	}
	if k == 0 {
		return
	}
	aud := map[string]*evlAuditFam{}
	for i := 0; i < k; i++ {
		hist := notes[i+1:]
		if len(hist) > 12 {
			hist = hist[:12]
		}
		for key, kv := range evlParseSegs(notes[i]) {
			af := aud[key]
			if af == nil {
				af = &evlAuditFam{key: key}
				aud[key] = af
			}
			af.seen++
			fields, in, ok := evlRecomputeFam(kv, hist, cfg)
			switch {
			case !ok:
				af.mism++
				af.parse = true
				if af.mismFs == "" {
					af.mismFs = "parse@" + strconv.Itoa(i)
				}
			case len(fields) == 0:
				af.hits++
			default:
				af.mism++
				if af.mismFs == "" {
					af.mismFs = strings.Join(fields, ",") + "@" + strconv.Itoa(i)
				}
			}
			if i == 0 { // 末帧旗标面（mi/eg/mv/hb 全以最新帧为准）
				af.inFrame = true
				af.mi, af.eg = evlSegFlags(in, cfg.th)
				rs, su, act := evladder.TierRank(kv["rsug"]),
					evladder.TierRank(kv["sug"]), evladder.TierRank(kv["act"])
				switch {
				case !ok || rs < 0 || act < 0:
					af.mv = "-"
				case rs > act:
					af.mv = "up"
				case rs < act:
					af.mv = "dn"
				default:
					af.mv = "hold"
				}
				af.hb = ok && rs > su
			}
		}
	}
	// 枚举对拍——fam_absent（枚举在末帧缺=产源读败）/fam_stale（末帧在
	// 枚举缺=退役漂移——计数不入 fail）。枚举读败禁静默按零计
	// （absent/stale 未知→verdict 显式 enum_error，复审#60713）。
	subs, serr := c.evlSubjects(ctx)
	absent, stale := 0, 0
	enumErr := serr != nil
	if !enumErr {
		inEnum := map[string]bool{}
		for _, s := range subs {
			inEnum[s.key] = true
			if af := aud[s.key]; af == nil {
				aud[s.key] = &evlAuditFam{key: s.key, mi: []string{"fam_absent"},
					mv: "-", inEnum: true}
				absent++
			} else {
				af.inEnum = true
				if !af.inFrame { // 枚举在但末帧无段=产源读败跳族
					af.mi = append(af.mi, "fam_absent")
					absent++
				}
			}
		}
		for key, af := range aud {
			if !inEnum[key] {
				af.mi = append(af.mi, "fam_stale")
				stale++
			}
		}
	}
	// 聚合头——序=族键字典序（同枚举序防漂移）。
	keys := make([]string, 0, len(aud))
	for key := range aud {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var fps []string
	var cx []string
	hit, tot, mism, up, dn, hb, parseN := 0, 0, 0, 0, 0, 0, 0
	segs := make([]string, 0, len(keys))
	for _, key := range keys {
		af := aud[key]
		hit += af.hits
		tot += af.seen
		mism += af.mism
		if af.mismFs != "" && len(cx) < 8 {
			cx = append(cx, af.key+":"+af.mismFs)
		}
		if af.parse {
			parseN++
		}
		switch af.mv {
		case "up":
			up++
		case "dn":
			dn++
		}
		if af.hb {
			hb++
		}
		rc := "match"
		if af.seen == 0 {
			rc = "-"
		} else if af.mism > 0 {
			rc = "mism:" + strings.TrimSuffix(af.mismFs, "@0")
		}
		csv := func(xs []string) string {
			if len(xs) == 0 {
				return "-"
			}
			return strings.Join(xs, ",")
		}
		mv := af.mv
		if mv == "" {
			mv = "-"
		}
		hbN := 0
		if af.hb {
			hbN = 1
		}
		segs = append(segs, fmt.Sprintf("fam=%s hit=%d/%d rc=%s mi=%s eg=%s mv=%s hb=%d",
			af.key, af.hits, af.seen, rc, csv(af.mi), csv(af.eg), mv, hbN))
		fps = append(fps, fmt.Sprintf("%s|%d|%d|%s|%s|%d", key, af.hits, af.seen,
			af.mismFs, mv, hbN))
	}
	var why []string
	if mism > 0 {
		why = append(why, "mismatch")
	}
	if absent > 0 {
		why = append(why, "absent")
	}
	if parseN > 0 {
		why = append(why, "parse")
	}
	if enumErr {
		why = append(why, "enum_error")
	}
	verdict := "clean"
	if len(why) > 0 {
		verdict = "fail:" + strings.Join(why, ",")
	}
	fp := fpHash(append(fps, strconv.Itoa(k), strconv.Itoa(absent), fmt.Sprint(enumErr)))
	head := fmt.Sprintf("v=%s frames=%d fams=%d hit=%d/%d mism=%d up=%d dn=%d hb=%d absent=%d stale=%d verdict=%s",
		fp, k, len(keys), hit, tot, mism, up, dn, hb, absent, stale, verdict)
	if len(cx) > 0 {
		head += " cx=" + strings.Join(cx, ",")
	}
	if !gaugeDue(ctx, c, "evl_accept", fp, cfg.beatEvery) {
		return
	}
	_, _ = c.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES('探测席','量表','evl_accept',$1)`,
		head+" | "+strings.Join(segs, " | "))
}

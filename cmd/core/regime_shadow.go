// regime_shadow.go —— 网格×市场结构 regime 影子账（O-60880——影子先行
// 纪律件：只产观测量表帧，零交易行为变更）。regime 帧是观测件不占
// 待决队列（O-60830 §5a 火力纪律同守）；「若按 regime 纪律此刻该是
// 什么姿势 vs 实际姿势」分歧账逐帧落 ops_event 量表——分歧积累=证据，
// 激活归后续证据闸/C2-D 链另裁，本票不接线=明示（票文+此注双载）。
package main

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	regimeWindow   = 24 * time.Hour   // 事件证据窗
	shadowEvery    = 15 * time.Minute // 量表节流（gaugeDue 同纹抑+心跳）
	regimeTrendPct = 0.12             // klines 首末收盘漂移→trending 阈
	regimeTrendN   = 3                // 同向 rapid_move 事件数→trending 阈
	regimeMaxShow  = 12               // 帧内明细 inst 上限（census 兜底）
)

// note 机读纹解析（与 mktstruct fire() 落行形绑死——kind/sev/dir）。
var (
	reKind = regexp.MustCompile(`mkts ([a-z_]+)`)
	reSev  = regexp.MustCompile(`sev=s([0-9]+)`)
	reDir  = regexp.MustCompile(`dir=(up|down)`)
)

func re1(re *regexp.Regexp, s string) string {
	if m := re.FindStringSubmatch(s); len(m) == 2 {
		return m[1]
	}
	return ""
}

// regimeShadowCheck escLoop 同拍载——活网格×市场结构事件流×klines
// 漂移三源合成 regime 影子账帧。读败=本拍让位（fail-closed 同探针律）。
func (c coreService) regimeShadowCheck(ctx context.Context, _ map[string]time.Time) {
	// ①活网格面（fin_bot_order launched 网格单——影子账只对真敞口判）
	type gridBot struct {
		id   int64
		inst string
	}
	gr, err := c.pool.Query(ctx, `SELECT id,inst_id FROM fin_bot_order
		WHERE state='launched' AND algo_ord_type='grid' ORDER BY id`)
	if err != nil {
		return
	}
	var bots []gridBot
	gridInst := map[string]bool{}
	for gr.Next() {
		var b gridBot
		if gr.Scan(&b.id, &b.inst) == nil {
			bots = append(bots, b)
			gridInst[b.inst] = true
		}
	}
	gr.Close()

	// ②市场结构事件流（升件+观测双档皆事实——O-60830 分级后信息档
	// 仍在 ops_event 供消费；kind/sev/dir 从 note 机读纹解析）
	evRows, err := c.pool.Query(ctx, `SELECT esc_scope,note FROM ops_event
		WHERE esc_class LIKE 'market_structure%' AND event IN ('升件','观测')
		AND ts>now()-make_interval(secs=>$1)`, int64(regimeWindow/time.Second))
	if err != nil {
		return
	}
	type evAgg struct {
		breakN, rapidUp, rapidDn, volN int
		hasEv                          bool
	}
	agg := map[string]*evAgg{}
	for evRows.Next() {
		var scope, note string
		if evRows.Scan(&scope, &note) != nil {
			continue
		}
		a := agg[scope]
		if a == nil {
			a = &evAgg{}
			agg[scope] = a
		}
		a.hasEv = true
		switch kind, sev, dir := re1(reKind, note), atoiOr(re1(reSev, note), 0), re1(reDir, note); {
		case kind == "range_break":
			a.breakN++
		case kind == "vol_spike":
			a.volN++
		case kind == "rapid_move" && sev >= 3:
			a.breakN++ // 崩盘级 rapid=破位级证据
		case kind == "rapid_move" && dir == "up":
			a.rapidUp++
		case kind == "rapid_move":
			a.rapidDn++
		}
	}
	evRows.Close()

	// ③klines 漂移（活网格 inst 专属——无事件品种的趋势兜底证据：
	// 首末确认 1D 棒收盘 |chg|≥12%=trending）
	drift := map[string]float64{}
	for _, b := range bots {
		if _, ok := drift[b.inst]; ok {
			continue
		}
		var first, last float64
		if err := c.pool.QueryRow(ctx, `SELECT c FROM md_klines
			WHERE venue='okx' AND inst_id=$1 AND bar='1D' AND confirm
			ORDER BY ts ASC LIMIT 1`, b.inst).Scan(&first); err != nil || first <= 0 {
			continue
		}
		if err := c.pool.QueryRow(ctx, `SELECT c FROM md_klines
			WHERE venue='okx' AND inst_id=$1 AND bar='1D' AND confirm
			ORDER BY ts DESC LIMIT 1`, b.inst).Scan(&last); err != nil {
			continue
		}
		drift[b.inst] = last/first - 1
	}

	// ④regime 判级——评估集=活网格 inst ∪ 24h 有结构事件 inst
	type verdict struct {
		state, conf, dir string
	}
	verd := map[string]verdict{}
	insts := map[string]bool{}
	for k := range agg {
		insts[k] = true
	}
	for k := range gridInst {
		insts[k] = true
	}
	for inst := range insts {
		a := agg[inst]
		v := verdict{state: "ranging", conf: "lo"}
		switch {
		case a != nil && a.breakN > 0:
			v = verdict{state: "breaking", conf: "hi"}
		case a != nil && (a.rapidUp >= regimeTrendN || a.rapidDn >= regimeTrendN):
			v = verdict{state: "trending", conf: "mid"}
			if a.rapidUp >= regimeTrendN {
				v.dir = "up"
			} else {
				v.dir = "down"
			}
		case gridInst[inst] && absF(drift[inst]) >= regimeTrendPct:
			v = verdict{state: "trending", conf: "mid"}
			if drift[inst] > 0 {
				v.dir = "up"
			} else {
				v.dir = "down"
			}
		case a != nil && a.hasEv:
			v.conf = "mid" // 有近期活动证据但未达 trending=盘整偏活
		}
		verd[inst] = v
	}

	// ⑤影子姿势对照——纪律映射：breaking=停开新仓/收紧、trending=
	// 降档、ranging=正常；活网格实际姿势恒=运行。分歧=证据本体。
	posture := map[string]string{"breaking": "停开·收紧", "trending": "降档", "ranging": "正常"}
	census := map[string]int{}
	keys := make([]string, 0, len(verd))
	for k := range verd {
		keys = append(keys, k)
		census[verd[k].state]++
	}
	sort.Strings(keys)
	var detail []string
	var diverge, shown int
	for _, inst := range keys {
		v := verd[inst]
		seg := fmt.Sprintf("%s:%s/%s", inst, v.state, v.conf)
		if v.dir != "" {
			seg += "/" + v.dir
		}
		if gridInst[inst] {
			seg += fmt.Sprintf("[网格→%s]", posture[v.state])
			if v.state != "ranging" {
				diverge++
				seg += "⚠分歧"
			}
		}
		if (gridInst[inst] || v.state != "ranging") && shown < regimeMaxShow {
			detail = append(detail, seg)
			shown++
		}
	}

	// fp=态集签名——regime 图变=新帧；同图 15min 心跳兜底。
	fpIn := []string{fmt.Sprintf("%d破/%d趋/%d盘/%d差",
		census["breaking"], census["trending"], census["ranging"], diverge)}
	for _, inst := range keys {
		if gridInst[inst] || verd[inst].state != "ranging" {
			fpIn = append(fpIn, inst+":"+verd[inst].state+verd[inst].dir)
		}
	}
	sort.Strings(fpIn)
	fp := fpHash(fpIn)
	if !gaugeDue(ctx, c, "regime_shadow", fp, shadowEvery) {
		return
	}
	note := fmt.Sprintf("v=%s regime_shadow: 判=%d破/%d趋/%d盘 网格=%d 差异=%d",
		fp, census["breaking"], census["trending"], census["ranging"], len(bots), diverge)
	if len(detail) > 0 {
		note += " | " + strings.Join(detail, " ")
	}
	if _, err := c.pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('探测席','量表','regime_shadow',$1)`, note); err != nil {
		return
	}
}

func absF(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}

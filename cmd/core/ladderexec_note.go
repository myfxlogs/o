// ladderexec_note.go —— 规模阶梯 active 量表文面+虚拟态解析
// （工单O-70510 C2）。机读契约同 evidence_ladder/alloc_shadow：
// 行首「v=<fp>」指纹前缀（gaugeDue 同纹抑闸），头注键值，族段
// 「fam=<key> k=v …」空格分字段「 | 」分隔；解析只认本契约字段，
// 异形段跳过（shadow 虚拟态=末帧 nxt/stt 回读——active 期虚拟态
// 不消费，真源=app_config ladder.* 键域）。
package main

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// lxRow 单族拍产出（喂 note+指纹+写径判定）。
type lxRow struct {
	fam    string
	cur    string // 当前执档（shadow=虚拟态）
	nxt    string // 目标执档（lxNext.Next）
	stt    int64  // 入档时戳（写径=态变即 now，否则保原）
	sug    int    // 阶梯 sug 档序数（-1=帧缺段）
	eff    int    // 封顶律后有效档序数
	lvl    int    // 阶梯 lvl 隐含档
	capUSD float64
	do     string // 动作词 lxAct*
	why    string
	kill   bool
	// 写径判定原料（active 期对拍 cur 快照）
	wSt   bool // 态变→写 ladder.st
	wStt  bool // 入档时戳变→写 ladder.stt
	wCap  bool // 帽变→写 ladder.cap.*.usd
	wKill bool // 退役新入→写 gate.kill=true
}

// lxSeg 族段文面——cap=NaN 如实「nan」（frame_absent 保原帽哨兵）。
func lxSeg(r lxRow) string {
	return fmt.Sprintf("fam=%s cur=%s nxt=%s stt=%d sug=%s eff=%s lvl=%d cap=%s do=%s why=%s kill=%d",
		r.fam, r.cur, r.nxt, r.stt,
		lxTierName(r.sug), lxTierName(r.eff), r.lvl, lxF(r.capUSD),
		r.do, r.why, b2i(r.kill))
}

func lxTierName(rank int) string {
	if rank < 0 {
		return "-"
	}
	return lxStateOf(rank)
}

func lxF(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "nan"
	}
	return strconv.FormatFloat(v, 'g', 4, 64)
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// lxFPPart 指纹段——判定字段全入纹（cur/nxt/sug/eff/lvl/cap/do/why/
// kill——任一变=新现实自报；stt 不入纹=时序推进不刷帧）。
func lxFPPart(r lxRow) string {
	return fmt.Sprintf("%s|%s|%s|%s|%d|%s|%s|%s|%d",
		r.fam, r.cur, r.nxt, lxTierName(r.sug), r.lvl, lxF(r.capUSD),
		r.do, r.why, b2i(r.kill))
}

// lxNote 全行文面——v=指纹+mode/evl/nav/ins/flip 头注+族段连接。
// evl#=阶梯帧 id 证据锚（帧龄判原料——不入指纹：id 恒变会破同纹抑闸）。
// flip=shadow 自翻判定（""=active 期/未评；pending_*=对照未过；
// flipped=本拍自翻成）。
func lxNote(fp string, mode string, evlID int64, nav float64,
	ins []string, flip string, rows []lxRow) string {
	segs := make([]string, 0, len(rows))
	for _, r := range rows {
		segs = append(segs, lxSeg(r))
	}
	insStr := "-"
	if len(ins) > 0 {
		insStr = strings.Join(ins, ",")
	}
	flipStr := "-"
	if flip != "" {
		flipStr = flip
	}
	return fmt.Sprintf("v=%s mode=%s evl#%d nav=%s ins=%s flip=%s %s",
		fp, mode, evlID, lxF(nav), insStr, flipStr, strings.Join(segs, " | "))
}

// lxVirtualStates 末帧 ladder_exec note→fam→虚拟执档（nxt/stt 回读
// ——shadow 期状态载体=帧流自身，零配置写对照拍语义）。
// 解析只认本契约；active 期帧同形——shadow 重启对照时虚拟态
// 自然续接（nxt 即上拍目标档）。
func lxVirtualStates(note string) map[string]lxCur {
	out := map[string]lxCur{}
	for fam, kv := range evlParseSegs(note) {
		st := kv["nxt"]
		if st == "" {
			continue
		}
		var stt int64
		if n, err := strconv.ParseInt(kv["stt"], 10, 64); err == nil {
			stt = n
		}
		var cap float64
		if v := ashParseF(kv["cap"]); !math.IsNaN(v) {
			cap = v
		}
		out[fam] = lxCur{st: st, stt: stt, cap: cap, hasSt: true, hasCp: true}
	}
	return out
}

// lxParseState ladder.st.<fam> 值解析——cooling 携带持档位
// "cooling:<holdTier>"（档名或序数均可——序数优先判）。
// 返回 (state名, holdRank, ok)。异形/空=ok=false（调用侧按未管起算）。
func lxParseState(v string) (string, int, bool) {
	name, rest, has := cutColon(v)
	switch name {
	case lxDormant, lxPaper, lxProbe, lxLiveSmall, lxLiveScaled:
		return name, -1, true
	case lxCooling:
		if !has {
			return "", -1, false // cooling 缺持档=异形拒
		}
		if r := lxTierRank(rest); r >= 0 {
			return lxCooling, r, true
		}
		return "", -1, false
	case lxRetired:
		return lxRetired, -1, true
	}
	return "", -1, false
}

func cutColon(s string) (string, string, bool) {
	for i := 0; i < len(s); i++ {
		if s[i] == ':' {
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}

// lxStateString 执档+持档→存储串（cooling=<tier> 编码）。
func lxStateString(state string, holdRank int) string {
	if state == lxCooling {
		return lxCooling + ":" + lxStateOf(holdRank)
	}
	return state
}

// lxHoldState 帧缺段 hold——保原档名（cooling 编码不丢持档）。
func lxHoldState(st string) string {
	if name, _, ok := lxParseState(st); ok {
		if name == lxCooling {
			return st
		}
		return name
	}
	return lxDormant
}

// lxFrameSpan 拍史窗统计——count+最老 ts（对照窗判据原料）。
func (c coreService) lxFrameSpan(ctx context.Context, since time.Time) (int, time.Time, error) {
	var n int
	var oldest *time.Time
	if err := c.pool.QueryRow(ctx, `SELECT count(*), min(ts) FROM ops_event
		WHERE event='量表' AND ticket='ladder_exec' AND ts>$1`,
		since).Scan(&n, &oldest); err != nil {
		return 0, time.Time{}, err
	}
	if oldest == nil {
		return n, time.Time{}, nil
	}
	return n, *oldest, nil
}

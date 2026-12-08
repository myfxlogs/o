// btcwatch.go —— BTC 决策点阈值升件探针（工单O-70350——业主令
// 2026-12-07「60K=决策点非自动开仓点」）：hedge.paused=true 冻结态下
// BTC 触及 hedge.resume_watch_btc_usd 阈值（穿越沿双向——上行回到
// 决策点/下行破位同为裁决时点）→ 升件提醒业主裁决对冲恢复；探针只
// 报不裁——复 hedge.paused 翻回归 directiveGate/业主径，本件零下单
// 零写阈（阈值调整=config 写非码改钉契）。
//
// 数据面=legset.MarkPx（md_ticks∪md_mark_index 中价同源——hedge 仓/
// 腿覆盖探针同一价源面，票面「同数据面」钉件）；价源双源冗余——
// 主源=hedge.inst_id（对冲标的价=决策相关价），SWAP 形缺行/陈旧→
// 现货孪生（-SWAP 尾剥）备源（决策点=BTC 价位非单 feed——主源断供
// 期现货面仍可观测；双死才上抛 fail-visible）。拍距=独立慢拍槽
// （lifecycle btcWatchLoop——hungerTick 6h 对触价粒度太粗，intakeCap
// Loop「拍距不够快不入本拍」同型先例）。
//
// 触发=穿越沿（sign(px-thr) 变）非驻留——60K 上下震荡不刷屏。
// 防抖=首触豁免+带外重装：每向首响免费（决策点首触必报——漏报劣于
// 多报）；此后该向再响须 px 曾深入带外（thr∓0.5%≈$300——贴线 chop
// 单次响，V 形浅插不重复惊动业主）。带位双 latch：Below=px≤bandLo
// 自上次 up 响后、Above=px≥bandHi 自上次 down 响后。
// 态件双层：内存 btcWatch map 存末见 px+双 latch（每拍推进——穿越判
// 锚）；app_config hedge.resume_watch_state jsonb 只在响/latch 翻转/
// 冷启收编时落（reflexarc 态写先例——5min 拍距每拍写 config=全端
// Watch 快照重载洪泛，故脏才写）。重启冷启：恢复 latch+跳过首拍
// 穿越判只收编 px（停机窗内穿越不可观测在案）。
// 首见初始化（无持久态）：px 已在阈上=触价在案补报一次（部署时点
// 决策点已到不漏报），px 在阈下=静默待沿（首触豁免保证其后首个
// 上穿必响）。
// 抑制：hedge.paused≠true=对冲已复/闸未收紧→watch 失义静默让位；
// 阈键缺/非正=disarm 静默；MarkPx 无行/价<=0/行龄超鲜窗=上抛归槽
// 自报（fail-visible——价源死=决策点不可见是真盲区非静默）。
package hunger

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"o/internal/platform/legset"
)

const (
	btcWatchPausedKey = "hedge.paused"
	btcWatchThrKey    = "hedge.resume_watch_btc_usd"
	btcWatchInstKey   = "hedge.inst_id"
	btcWatchStateKey  = "hedge.resume_watch_state"
	btcWatchVenue     = "okx"
	btcWatchDefInst   = "BTC-USDT-SWAP"
	btcWatchEscScope  = "hedge.resume_watch"
	btcWatchEscClass  = "业主裁决"
	btcWatchTicket    = "O-70350"
	// btcWatchHystBand 触阈防抖带（阈值±0.5%——60K≈$300 贴线带；
	// 响后该向须 px 回带外才重新武装——chop 单次响）。
	btcWatchHystBand = 0.005
	// btcWatchFreshMin 价源鲜度界（分钟——collector 实时推送面，超龄=
	// 行情断供非「价稳」；宽于 coverFreshMin=10min 留拍距裕度）。
	btcWatchFreshMin = 30
)

// btcWatchState watch 沿态件（app_config jsonb——px=末见价锚穿越判、
// up/down_fired=两向首触已响 latch、below/above=带外深历 latch、
// ts=末拍戳审计面；内存镜像同构加 cold/dirty）。
type btcWatchState struct {
	Px        float64 `json:"px"`
	UpFired   bool    `json:"up_fired"`
	DownFired bool    `json:"down_fired"`
	Below     bool    `json:"below"`
	Above     bool    `json:"above"`
	Ts        string  `json:"ts"`
}

// btcWatchMem 内存沿态（btcWatchLoop 单协程访问免锁——Sensor 共享面
// 先例 coverSeen/depLegSeen 同律）：st=活态；cold=重启冷启首拍标
// （跳穿越判只收编 px）；dirty=持久面待写标（响/latch 翻转/冷启收编）。
type btcWatchMem struct {
	st    btcWatchState
	cold  bool
	dirty bool
}

// ProbeBtcResumeWatch BTC 决策点阈值一拍：armed 判→价读→穿越沿判→
// 响则升件+脏态落。全败上抛归调用槽自报（btcWatchTick 同款败情隔离位）。
func (s *Sensor) ProbeBtcResumeWatch(ctx context.Context) error {
	paused, err := s.cfg.GetBool(btcWatchPausedKey)
	if err != nil {
		return fmt.Errorf("BTC阈值watch 暂停键读败: %w", err)
	}
	if !paused {
		return nil // 对冲未冻结=watch 失义——复 hedge.paused 翻回即静默
	}
	thr, err := s.cfg.GetFloat(btcWatchThrKey)
	if err != nil {
		return fmt.Errorf("BTC阈值watch 阈键读败: %w", err)
	}
	if thr <= 0 {
		return nil // 阈缺/非正=disarm 静默（键面即开关——0 关）
	}
	instID, err := s.cfg.GetString(btcWatchInstKey)
	if err != nil || instID == "" {
		instID = btcWatchDefInst
	}
	px, srcInst, err := s.btcWatchPx(ctx, instID)
	if err != nil {
		return err
	}

	stateKey := btcWatchKeyFor(instID)
	if s.btcWatch == nil {
		s.btcWatch = map[string]*btcWatchMem{}
	}
	m := s.btcWatch[instID]
	firstSeen := false
	if m == nil {
		m = &btcWatchMem{}
		if raw, gerr := s.cfg.Get(stateKey); gerr == nil {
			var pst btcWatchState
			if jerr := json.Unmarshal(raw, &pst); jerr == nil && pst.Px > 0 {
				m.st, m.cold, m.dirty = pst, true, false
			}
		}
		if m.st.Px <= 0 { // 无持久态=首见初始化（部署时点决策点已到不漏报）
			bandLo, bandHi := thr*(1-btcWatchHystBand), thr*(1+btcWatchHystBand)
			m.st = btcWatchState{Px: px, Below: px <= bandLo, Above: px >= bandHi,
				Ts: s.now().UTC().Format(time.RFC3339)}
			m.dirty, firstSeen = true, true
		}
		s.btcWatch[instID] = m
	}

	fireDir := ""
	bandLo, bandHi := thr*(1-btcWatchHystBand), thr*(1+btcWatchHystBand)
	if firstSeen && px >= thr {
		// 首见且价已在阈上=触价在案补报一次（穿越沿判对「部署前已过
		// 阈」结构性失明——决策点已到不漏报；up 方向首触即耗）。
		fireDir, m.st.UpFired = "up", true
	} else if m.cold {
		// 冷启首拍：停机窗内穿越不可观测——收编 px+latch 按当前侧
		// 自校准补记，跳过穿越判（武装位语义不破）。
		m.cold = false
		if px <= bandLo {
			m.st.Below = true
		}
		if px >= bandHi {
			m.st.Above = true
		}
		m.st.Px, m.st.Ts = px, s.now().UTC().Format(time.RFC3339)
		m.dirty = true // 冷启收编落账——重启后首拍即持久面对齐
	} else {
		// 带外 latch 先行（本拍 px 位置先入册——跳空单拍亦如实记）。
		if px <= bandLo && !m.st.Below {
			m.st.Below, m.dirty = true, true
		}
		if px >= bandHi && !m.st.Above {
			m.st.Above, m.dirty = true, true
		}
		prevAbove, curAbove := m.st.Px >= thr, px >= thr
		if prevAbove != curAbove { // 穿越沿（含跳空双向——拍距内往返双穿=快照限度在案）
			if curAbove {
				// 首触豁免∨带外重装→up 响；响后 Below latch 耗复位。
				// 抑制沿（已响∧未带外）=语义零变不脏写——chop 拍距
				// 不刷 config_changed 重载洪泛。
				if !m.st.UpFired || m.st.Below {
					fireDir, m.st.Below, m.dirty = "up", false, true
				}
				m.st.UpFired = true
			} else {
				if !m.st.DownFired || m.st.Above {
					fireDir, m.st.Above, m.dirty = "down", false, true
				}
				m.st.DownFired = true
			}
		}
		m.st.Px, m.st.Ts = px, s.now().UTC().Format(time.RFC3339)
	}
	// 响先于态落——升件写败则 latch 未耗（内存已翻转但持久面仍
	// armed，重启可补响）；态写败升件已在=告警不丢（重启或致重响
	// 一次=可接受冗对重丢）。
	if fireDir != "" {
		dirWord := "上行触价"
		if fireDir == "down" {
			dirWord = "下行破价"
		}
		if _, err := s.pool.Exec(ctx,
			`INSERT INTO ops_event(seat,event,ticket,note,esc_class,esc_scope)
			VALUES($1,'升件',$2,$3,$4,$5)`,
			hungerSeat, btcWatchTicket,
			fmt.Sprintf("BTC决策点阈值触价：%s inst=%s px=%.0f 阈=%s——hedge.paused 冻结中，业主令60K=对冲恢复裁决点（决策点非自动开仓点；裁决归业主，探针只报不裁）",
				dirWord, srcInst, px, jsonNumber(thr)),
			btcWatchEscClass, btcWatchEscScope); err != nil {
			return fmt.Errorf("BTC阈值watch 升件行: %w", err)
		}
	}
	if !m.dirty {
		return nil
	}
	if err := s.saveBtcWatchState(ctx, stateKey, m.st); err != nil {
		return err
	}
	m.dirty = false
	return nil
}

// btcWatchPx 价源双源读：候选链=主源 instID∥SWAP 现货孪生（-SWAP
// 尾剥——非 SWAP 形单源）；逐候选 MarkPx 鲜行判（无行/价<=0/龄超
// btcWatchFreshMin 皆让位下家）。全灭=上抛（fail-visible——决策点
// 不可见是真盲区非静默）。返回 px+实读 inst（升件 note 审计面——
// 备源接管须可见非静默换源）。
func (s *Sensor) btcWatchPx(ctx context.Context, instID string) (float64, string, error) {
	cands := []string{instID}
	if spot := strings.TrimSuffix(instID, "-SWAP"); spot != instID {
		cands = append(cands, spot)
	}
	for _, cand := range cands {
		px, markTS, _, ok := legset.MarkPx(ctx, s.pool, btcWatchVenue, cand)
		if !ok || px <= 0 {
			continue
		}
		if age := s.now().Sub(markTS); age > btcWatchFreshMin*time.Minute {
			continue
		}
		return px, cand, nil
	}
	return 0, "", fmt.Errorf("BTC阈值watch 价源不可用 inst=%s（候选 %s——无行/陈旧/非正）——决策点不可见",
		instID, strings.Join(cands, "+"))
}

// btcWatchKeyFor 沿态键名（instID 入键名防多 inst 串态——当前域单
// inst 形 preemptive 分键；缺省 inst 用基键不加后缀）。
func btcWatchKeyFor(instID string) string {
	if instID != "" && instID != btcWatchDefInst {
		return btcWatchStateKey + "." + instID
	}
	return btcWatchStateKey
}

// saveBtcWatchState 沿态件落 app_config（reflexarc 直写先例同径——
// updated_by=hunger/btcwatch 审计列留痕；键/值域钉死本件无裁量面）。
func (s *Sensor) saveBtcWatchState(ctx context.Context, key string, st btcWatchState) error {
	b, err := json.Marshal(st)
	if err != nil {
		return fmt.Errorf("BTC阈值watch 态件序列化: %w", err)
	}
	if _, err := s.pool.Exec(ctx,
		`INSERT INTO app_config(key,value,updated_by) VALUES($1,$2::jsonb,'hunger/btcwatch')
		 ON CONFLICT (key) DO UPDATE SET value=$2::jsonb,updated_by='hunger/btcwatch'`,
		key, string(b)); err != nil {
		return fmt.Errorf("BTC阈值watch 态件写败: %w", err)
	}
	return nil
}

// jsonNumber 阈值人读形（60000 不带小数尾——note 可读性，判据锚=阈键本体）。
func jsonNumber(f float64) string {
	return fmt.Sprintf("%g", f)
}

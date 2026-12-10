// perfnav_strike.go —— O-100003 B6 scheduler 拍件：每日 UTC
// 00:00–01:30 窗口试 official（StrikeTS=日界钉死；缺 official
// 基准/证据=落 rejected_incomplete 显式行不硬凑）；窗外 intraday
// shadow（4h 节流——venue 读面成本约束，同 nav_date 覆写幂等）。
// 读件注入式同 fundingLive/posLive 律——nil/读败=MissingLeg
// 显式列 fail-closed，禁半腿成账/假零。腿装配面=perfnav_collect/
// reads/mt5/scope 分件（行数棘轮拆分）。
package main

import (
	"context"
	"log"
	"sync"
	"time"

	"o/internal/ledger/perfnav"
)

// ── 拍态（包级——coreService 单例语义同 mdStats 律）─────────────

var perfnavBeat struct {
	mu            sync.Mutex
	lastShadowNav string    // 最近成功 shadow 落账的 nav_date
	lastShadowAt  time.Time // 节流锚
	officialTried map[string]bool
}

const perfnavShadowInterval = 4 * time.Hour
const perfnavOfficialWindow = 90 * time.Minute // UTC 00:00 起 90min

// perfnavStrikeBeat B6 scheduler 拍件——metricBeats 群挂点。
// 全程 fail-soft：读败/写败=log WARN 不炸 feed 环；写径幂等
// （同 hash=原样不动）重拍安全。
func (c coreService) perfnavStrikeBeat(ctx context.Context) {
	if c.perfnavReads == nil {
		return // 读件束缺席=面不启（凭据缺期零误报）
	}
	now := time.Now().UTC()
	navDate := now.Truncate(24 * time.Hour)
	nd := navDate.Format("2006-01-02")

	perfnavBeat.mu.Lock()
	inOfficialWindow := now.Sub(navDate) < perfnavOfficialWindow
	officialDue := inOfficialWindow && !perfnavBeat.officialTried[nd]
	shadowDue := !officialDue && perfnavShadowDueLocked(nd, now)
	if officialDue {
		if perfnavBeat.officialTried == nil {
			perfnavBeat.officialTried = map[string]bool{}
		}
		perfnavBeat.officialTried[nd] = true
	}
	perfnavBeat.mu.Unlock()

	if officialDue {
		c.perfnavWriteStrike(ctx, navDate, now, false)
		// official 成功则当日 shadow 让位（official→shadow 覆写
		// 被态机禁——写了也只会败，白费 venue 读面）。
		if row, err := perfnav.GetStrike(ctx, c.pool, navDate); err == nil &&
			row != nil && row.State == perfnav.StrikeOfficial {
			return
		}
	}
	if shadowDue {
		c.perfnavWriteStrike(ctx, navDate, now, true)
	}
}

// perfnavShadowDueLocked 节流判（调用方持锁）——当日首拍必跑
// （新 nav_date 无旧 shadow 可复用），窗内 4h 一拍。
func perfnavShadowDueLocked(nd string, now time.Time) bool {
	if perfnavBeat.lastShadowNav != nd {
		return true
	}
	return now.Sub(perfnavBeat.lastShadowAt) >= perfnavShadowInterval
}

// perfnavWriteStrike 单次 strike 装配+落账。intraday=false=official
// 尝试（现基准面无 official→落 rejected_incomplete 显式行，候
// 业主/COS 批 baseline 后自然转正——禁自造基准）。
func (c coreService) perfnavWriteStrike(ctx context.Context,
	navDate, strikeNow time.Time, intraday bool) {
	req, legsN, missN, err := c.perfnavAssembleReq(ctx, navDate, strikeNow, intraday)
	if err != nil {
		log.Printf("WARN: perfnav strike 装配败 nav=%s intraday=%v: %v",
			navDate.Format("2006-01-02"), intraday, err)
		return
	}
	a, err := perfnav.Assemble(req)
	if err != nil {
		log.Printf("WARN: perfnav assemble 败: %v", err)
		return
	}
	if err := perfnav.WriteStrike(ctx, c.pool, req, a); err != nil {
		log.Printf("WARN: perfnav strike 写败 nav=%s state=%s: %v",
			navDate.Format("2006-01-02"), a.State, err)
		return
	}
	if intraday {
		perfnavBeat.mu.Lock()
		perfnavBeat.lastShadowNav = navDate.Format("2006-01-02")
		perfnavBeat.lastShadowAt = time.Now()
		perfnavBeat.mu.Unlock()
	}
	log.Printf("INFO: perfnav strike 落账 nav=%s state=%s legs=%d missing=%d",
		navDate.Format("2006-01-02"), a.State, legsN, missN)
}

// perfnavAssembleReq 腿采集+StrikeRequest 装配（纯装配零写——

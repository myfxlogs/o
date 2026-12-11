// t1state.go —— O-100007 T1 cohort 册读件+回填游标态持久化。
// cohort=app_config md.t0.cohort（O-100006 persistCohort 双落证据——
// fin 正本写/PG-md projector 只读副本，本侧只读不直写）；游标态=
// md_t1_backfill upsert 全字段覆写（单写者臂每步落最新态——断点续传
// 凭据即此表，重启零损）。
package okxws

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"
)

// t1Cohort 当前 cohort 册（app_config md.t0.cohort——O-100006 persistCohort
// 双落证据；inst→mkt 'spot'|'swap'）。60s 缓存防逐扫读库；册缺席/解析败
// 返错=臂闲（不虚构标的集——fail-closed 同 activeSet 律）。
func (c *Collector) t1Cohort(ctx context.Context) (map[string]string, error) {
	c.t1Mu.Lock()
	defer c.t1Mu.Unlock()
	if c.t1CohortCache != nil && time.Since(c.t1CohortAt) < time.Minute {
		return c.t1CohortCache, nil
	}
	// app_config bridge 副本经 c.pool 只读（fin 正本→projector 镜像——
	// 60s 缓存+订阅 30s 重订节拍下分钟级镜像滞后无碍；cfg.Get 裸读
	// 闸外不走——JSON 对象键非标量读法）。
	var b []byte
	if err := c.pool.QueryRow(ctx,
		`SELECT value FROM app_config WHERE key='md.t0.cohort'`).Scan(&b); err != nil {
		return nil, err
	}
	raw := json.RawMessage(b)
	var co struct {
		Members []struct {
			InstID string `json:"inst_id"`
			Mkt    string `json:"mkt"`
		} `json:"members"`
	}
	if err := json.Unmarshal(raw, &co); err != nil {
		return nil, fmt.Errorf("cohort 解析败: %w", err)
	}
	set := make(map[string]string, len(co.Members))
	for _, m := range co.Members {
		if m.InstID != "" {
			set[m.InstID] = m.Mkt
		}
	}
	c.t1CohortCache, c.t1CohortAt = set, time.Now()
	return set, nil
}

// t1WriteGate T1 写面双判闸（O-100021——宿位标记∧表存在实证，缺一面闲
// 不虚构）。旧闸「restGet!=nil 即 T1 面」=假前提实证：cmd/core SG 瘦件
// attachLocalWritePred 注 restGet（#13065③日K史面）后 T1 订阅/回填双臂
// 误上 SG 库——cohort 册 app_config 镜像在册非空→订 candle1m/5m+回填，
// SG 无 md_1122 表→insertBatch 42P01 批毒连丢 ticks/funding（2026-12-11
// 02:11-02:15Z 实证）。restGet 保留为回填读件前提（非面归属判据）。
func (c *Collector) t1WriteGate(ctx context.Context) bool {
	if !c.T1Surface || c.restGet == nil || c.pool == nil {
		return false
	}
	return c.t1TablesReady(ctx)
}

// t1TablesReady md_1122 四表存在实证（60s 缓存——to_regclass 与 INSERT
// 同 search_path 解析同径；读败=fail-closed 判未备不炸臂）。四表=
// T1 独占写面全集（md_funding 共享老表不入判——缺它是部署面异病）。
func (c *Collector) t1TablesReady(ctx context.Context) bool {
	c.t1Mu.Lock()
	defer c.t1Mu.Unlock()
	if c.t1TablesOK != nil && time.Since(c.t1TablesAt) < time.Minute {
		return *c.t1TablesOK
	}
	ok := false
	if err := c.pool.QueryRow(ctx, `SELECT to_regclass('md_klines_1m') IS NOT NULL
		AND to_regclass('md_klines_5m') IS NOT NULL
		AND to_regclass('md_t1_backfill') IS NOT NULL
		AND to_regclass('md_oi_hist') IS NOT NULL`).Scan(&ok); err != nil {
		ok = false
	}
	c.t1TablesOK, c.t1TablesAt = &ok, time.Now()
	return ok
}

// t1State 回填游标行（md_t1_backfill——bar 词表见迁移注）。
type t1State struct {
	cursorMs    *int64
	edgeTs      *time.Time
	windowStart time.Time
	done        bool
	pages       int
	rowsWritten int64
	lastErr     string
}

// t1LoadStates 全册回填状态载入（每扫一次——单写者臂读改写同轮一致）。
func (c *Collector) t1LoadStates(ctx context.Context) (map[string]*t1State, error) {
	rows, err := c.pool.Query(ctx,
		`SELECT inst_id, bar, cursor_ms, edge_ts, window_start, done, pages, rows_written, last_err
		 FROM md_t1_backfill WHERE venue='okx'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]*t1State{}
	for rows.Next() {
		var inst, bar string
		var st t1State
		var edge *time.Time
		var ws time.Time
		var curMs *int64
		var lastErr *string
		if err := rows.Scan(&inst, &bar, &curMs, &edge, &ws, &st.done, &st.pages, &st.rowsWritten, &lastErr); err != nil {
			return nil, err
		}
		st.cursorMs = curMs
		if edge != nil {
			t := edge.UTC()
			st.edgeTs = &t
		}
		st.windowStart = ws.UTC()
		if lastErr != nil {
			st.lastErr = *lastErr
		}
		out[t1SeriesKey(inst, bar)] = &st
		if bar == "1m" || bar == "5m" {
			c.t1LandedSeed(t1SeriesKey(inst, bar), st.rowsWritten) // 重启垫底——持久值=上次同步落账数
		}
	}
	return out, rows.Err()
}

// t1LandedAdd 落账计数入账（insertBatch 批成后调——批败整批弃不计）。
func (c *Collector) t1LandedAdd(key string, n int64) {
	c.t1LandedMu.Lock()
	defer c.t1LandedMu.Unlock()
	if c.t1Landed == nil {
		c.t1Landed = map[string]int64{}
	}
	c.t1Landed[key] += n
}

// t1LandedGet 序列真落账累计（t1SaveState 同步 rows_written 用）。
func (c *Collector) t1LandedGet(key string) int64 {
	c.t1LandedMu.Lock()
	defer c.t1LandedMu.Unlock()
	return c.t1Landed[key]
}

// t1LandedSeed 态载入垫底——仅 key 缺席时种（在册后 insertBatch 单调增，
// 持久值滞后于内存不回写，防每扫重载把已落未存差值抹掉）。
func (c *Collector) t1LandedSeed(key string, n int64) {
	c.t1LandedMu.Lock()
	defer c.t1LandedMu.Unlock()
	if c.t1Landed == nil {
		c.t1Landed = map[string]int64{}
	}
	if _, ok := c.t1Landed[key]; !ok {
		c.t1Landed[key] = n
	}
}

// t1SaveState 游标落账（upsert 全字段——单写者臂每步覆写最新态）。
// K线臂 rows_written 同步真落账计数（O-100007 验收败修——enqueue 计数
// 在批级 prepare 败时假进展；oi5m/fund 直写 pool 本即落账计数不动）。
func (c *Collector) t1SaveState(ctx context.Context, inst, bar string, st *t1State) {
	if bar == "1m" || bar == "5m" {
		st.rowsWritten = c.t1LandedGet(t1SeriesKey(inst, bar))
	}
	_, err := c.pool.Exec(ctx, `INSERT INTO md_t1_backfill
		(venue,inst_id,bar,cursor_ms,edge_ts,window_start,done,pages,rows_written,last_err,updated_at)
		VALUES('okx',$1,$2,$3,$4,$5,$6,$7,$8,$9,now())
		ON CONFLICT (venue,inst_id,bar) DO UPDATE SET cursor_ms=EXCLUDED.cursor_ms,
		edge_ts=EXCLUDED.edge_ts,window_start=EXCLUDED.window_start,done=EXCLUDED.done,
		pages=EXCLUDED.pages,rows_written=EXCLUDED.rows_written,last_err=EXCLUDED.last_err,
		updated_at=now()`,
		inst, bar, st.cursorMs, st.edgeTs, st.windowStart, st.done, st.pages, st.rowsWritten,
		nullIfEmpty(st.lastErr))
	if err != nil {
		c.rej.Inc("t1_state_err")
		log.Printf("[okxws] t1 状态落账败 %s|%s: %v", inst, bar, err)
	}
}

func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

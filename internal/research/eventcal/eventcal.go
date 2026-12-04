// eventcal.go —— 事件历感知细胞（工单O-60840①：宏观历+代币化股票历，
// 防御优先纯机械零LLM）。三源：FF周历XML（宏观 High/Medium）+FOMC钦定
// 静态表（federalreserve.gov 公示日程，30d+ horizon 补周历盲区）+
// Nasdaq 财报历×OKX 股票代币名册（instCategory=3 实拉）+NYSE 休市
// 规则历。产出=信息档帧（probe_info 专用表——O-60840 容量裁定：信息档
// 不入 ops_event 事实账，永不占 ops_esc 待决队列）；事件窗前后各挂一帧
// （pre/post 相位幂等纹），
// 供网格/仓位面将来消费；读败 fail-closed 该源让位不发假行。
package eventcal

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/probeinfo"
)

const (
	scanEvery   = 30 * time.Minute // escLoop 60s 拍内自节流
	srcEvery    = 6 * time.Hour    // 外源刷新节距（FF周历/财报/名册日内不变）
	fireCap     = 40               // 单拍落件上限（O-60830 契约）
	preLead     = 24 * time.Hour   // 事件前置信号窗
	postLead    = 6 * time.Hour    // 事件后置信号窗（休市=30h 次日晨）
	holiPost    = 30 * time.Hour
	earnHorizon = 14 * 24 * time.Hour // Nasdaq 财报前瞻窗
)

type Detector struct {
	pool     *pgxpool.Pool
	http     *http.Client
	lastAt   time.Time
	ffAt     time.Time
	nasAt    time.Time
	rosterAt time.Time
	events   []calEvent
	roster   map[string]bool // 股票代币 base ticker 集（X 剥除后）
}

func New(pool *pgxpool.Pool) *Detector {
	return &Detector{pool: pool, http: &http.Client{Timeout: 15 * time.Second},
		roster: map[string]bool{}}
}

type calEvent struct {
	Kind  string // 宏观/FOMC/休市/财报
	Slug  string // 幂等键成分
	Title string
	At    time.Time
}

// Scan 一拍——escLoop 每 60s 调，本件 30min 自节流；源各自 6h 刷新，
// 相位判定每拍重算（事件窗边界分钟级精度不需等源刷新）。
func (d *Detector) Scan(ctx context.Context) {
	if d.pool == nil {
		return
	}
	now := time.Now()
	if !d.lastAt.IsZero() && now.Sub(d.lastAt) < scanEvery {
		return
	}
	d.lastAt = now
	// 源刷新（各自节距+fail-closed 让位——败源保旧缓存不清不炸）
	if now.Sub(d.ffAt) >= srcEvery {
		if evs, err := d.pullFF(ctx); err == nil {
			d.ffAt = now
			d.merge(evs, "宏观")
		} else {
			log.Printf("[事件历] FF feed 拉取败（fail-closed 让位下拍）: %v", err)
		}
	}
	if now.Sub(d.rosterAt) >= srcEvery {
		if r, err := d.pullRoster(ctx); err == nil {
			d.rosterAt, d.roster = now, r
		} else {
			log.Printf("[事件历] OKX 名册拉取败（fail-closed 让位）: %v", err)
		}
	}
	if now.Sub(d.nasAt) >= srcEvery && len(d.roster) > 0 {
		if evs, err := d.pullNasdaq(ctx, now); err == nil {
			d.nasAt = now
			d.merge(evs, "财报")
		} else {
			log.Printf("[事件历] Nasdaq 财报历拉取败（fail-closed 让位）: %v", err)
		}
	}
	// 本地历（FOMC 钦定表+NYSE 休市规则——零外源恒可算）
	d.merge(fomcEvents(now), "FOMC")
	d.merge(nyseHolidays(now), "休市")
	d.emit(ctx, now)
	probeinfo.Prune(ctx, d.pool, "事件历") // 信息档保留窗顺手清（60d>40d对账窗）
}

// merge 源事件并入缓存——同 (kind,slug) 去重（多源同事件取先到）。
func (d *Detector) merge(evs []calEvent, kind string) {
	seen := map[string]bool{}
	for _, e := range d.events {
		seen[e.Kind+"/"+e.Slug] = true
	}
	for _, e := range evs {
		e.Kind = kind
		k := kind + "/" + e.Slug
		if !seen[k] {
			d.events = append(d.events, e)
			seen[k] = true
		}
	}
	// 窗外老事件裁剪——pre 窗最远 24h+post 最远 30h，留 40d 余量防 slug 复算
	cut := time.Now().Add(-40 * 24 * time.Hour)
	kept := d.events[:0]
	for _, e := range d.events {
		if e.At.After(cut) {
			kept = append(kept, e)
		}
	}
	d.events = kept
}

// emit 相位判定+幂等落件——pre/post 各一帧，skey=事件历/<kind>/<slug>/<相位>
// （信息档专用表 probe_info——O-60840 容量裁定：信息档不入 ops_event 事实账）。
func (d *Detector) emit(ctx context.Context, now time.Time) {
	rows := d.plan(now)
	if len(rows) == 0 {
		return
	}
	// 已落 skey 批量对账（重启零内存依赖——probeinfo.Seen 同原 scope 对账径）
	existing, err := probeinfo.Seen(ctx, d.pool, "事件历", 40*24*time.Hour)
	if err != nil {
		log.Printf("[事件历] 已见键对账读败（fail-open 空图+PK幂等兜底）: %v", err)
		existing = map[string]bool{}
	}
	n := 0
	for _, r := range rows {
		if n >= fireCap {
			break
		}
		scope := "事件历/" + r.Kind + "/" + r.Slug + "/" + r.Phase
		if existing[scope] {
			continue
		}
		note := fmt.Sprintf("事件历 %s %s——%s（%s 相位窗，信息档不占待决/O-60840）",
			r.Kind, r.Title, r.At.UTC().Format("01-02 15:04Z"), r.Phase)
		if err := probeinfo.Record(ctx, d.pool, "事件历", scope, note); err != nil {
			log.Printf("[事件历] 信息档写败 %s: %v", scope, err)
			continue
		}
		existing[scope] = true
		n++
	}
}

type emitRow struct {
	Kind, Slug, Title, Phase string
	At                       time.Time
}

// plan 纯函数相位判定——测试面（无 DB）：pre=[T-24h,T) post=[T,T+post)。
func (d *Detector) plan(now time.Time) []emitRow {
	var out []emitRow
	for _, e := range d.events {
		post := postLead
		if e.Kind == "休市" {
			post = holiPost
		}
		for _, ph := range []struct {
			name     string
			from, to time.Time
		}{
			{"pre", e.At.Add(-preLead), e.At},
			{"post", e.At, e.At.Add(post)},
		} {
			if !now.Before(ph.from) && now.Before(ph.to) {
				out = append(out, emitRow{Kind: e.Kind, Slug: e.Slug, Title: e.Title,
					Phase: ph.name, At: e.At})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out
}

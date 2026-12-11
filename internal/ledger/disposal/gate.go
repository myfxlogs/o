// Package disposal —— O-100015 资产处置章法机制面(c)：阈值闸双层
// 的 ledger 面主闸（D-0050 章法第二条阈值分级机读化）。
//
//	分级（阈值走 app_config，CTO 季度复核）：
//	  usd <  disposal.free_usd(默认1)          → 机器自由核销
//	  usd ≤  min(disposal.threshold_usd(50),
//	             disposal.nav_pct(0.005)×最新official NAV) → 机器批量
//	             （当日简报义务归 disposalbeat 探针面，本闸只放行）
//	  usd >  上阈 → 事前裁决必填：ruling_ref 须解析到 ops_event
//	             event='裁决' ∧ seat∈{业主,COS} ∧ note 含资产名
//	             的在案行，否则 fail-closed 拒。
//	册别闸（先于阈值）：strategic 永禁动 / strategy 生命周期全权 /
//	ambiguous（宇宙外未归类）超 free_usd 禁处置无论金额——章法第一条。
//
// execution convert 原语硬闸=ExecuteConvert：超阈值无 ruling_ref
// 在 venue 调用前 fail-closed——纵深防绕，execution 保持哑管
// （本包只做闸+转发，不内嵌交易语义）。
package disposal

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/ledger/assetbook"
)

// ConvertAPI convert 原语依赖面——okxexec.Client.Post 同形
// （ledger 不引 trading 域，接口本地声明环引隔离）。
type ConvertAPI interface {
	Post(ctx context.Context, path string, body []byte) (json.RawMessage, error)
}

// Req 处置请求——USDEst=调用侧估值（asset/convert 路径可用
// estimate-quote 实值；easy-convert 路径调用侧估——诚实边界在案，
// 闸不替调用侧发明价格）。
type Req struct {
	Venue, Account, Asset string
	USDEst                float64
	RulingRef             string // ops_event 裁决行 id（超阈值必填）
}

// Permit 放行凭据——落账/审计用（book+tier+ruling）。
type Permit struct {
	Book      assetbook.Book
	Tier      string // free|brief|ruling
	Threshold float64
	RulingID  int64
}

// cfgThresholds 阈值三键（app_config 直读带缺省——config 装载面
// 归调用侧，本闸自含读免二次依赖）。
type cfgThresholds struct {
	freeUSD   float64
	threshold float64
	navPct    float64
}

func (g *Gate) thresholds(ctx context.Context) (cfgThresholds, error) {
	var t cfgThresholds
	t.freeUSD, t.threshold, t.navPct = 1, 50, 0.005
	rows, err := g.pool.Query(ctx,
		`SELECT key,value FROM app_config WHERE key IN
		 ('disposal.free_usd','disposal.threshold_usd','disposal.nav_pct')`)
	if err != nil {
		return t, err
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var v json.RawMessage
		if err := rows.Scan(&k, &v); err != nil {
			return t, err
		}
		var f float64
		if json.Unmarshal(v, &f) != nil {
			continue // 非数值形不覆写缺省
		}
		switch k {
		case "disposal.free_usd":
			t.freeUSD = f
		case "disposal.threshold_usd":
			t.threshold = f
		case "disposal.nav_pct":
			t.navPct = f
		}
	}
	return t, rows.Err()
}

// navUSD 最新 official strike 净资产（0.5%NAV 分母）——无 official
// 行=0（pct 阈退化为无穷大，USD 阈独存——NAV 未立时 $50 必为低者）。
func (g *Gate) navUSD(ctx context.Context) (float64, error) {
	var nav float64
	err := g.pool.QueryRow(ctx, `SELECT COALESCE(total_net_assets_usd,0)
		FROM fin_perf_nav_strike WHERE state='official'
		ORDER BY nav_date DESC LIMIT 1`).Scan(&nav)
	if err == pgx.ErrNoRows {
		return 0, nil
	}
	return nav, err
}

// rulingOK 裁决行核验——ruling_ref=ops_event.id 十进制；行须
// event='裁决'∧seat∈{业主,COS}∧note 含资产名（裁定域绑定防
// A资产裁决行冒充B资产授权）。
func (g *Gate) rulingOK(ctx context.Context, ref, asset string) (int64, bool, error) {
	var id int64
	err := g.pool.QueryRow(ctx, `SELECT id FROM ops_event
		WHERE id=$1 AND event='裁决' AND seat IN ('业主','COS')
		  AND note ILIKE '%'||$2||'%'`, ref, asset).Scan(&id)
	if err != nil {
		return 0, false, nil // 无行/查败=不放行（err 不区分——fail-closed 同果）
	}
	return id, true, nil
}

// Gate 处置闸——pool+册索引（Load 每请求重载：册表小、处置低频，
// 免缓存陈旧——fail-closed 语义优先于性能）。
type Gate struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Gate { return &Gate{pool: pool} }

// Authorize 处置授权判定——返回 Permit 或 error（拒因即章法条款）。
func (g *Gate) Authorize(ctx context.Context, req Req) (Permit, error) {
	idx, err := assetbook.Load(ctx, g.pool)
	if err != nil {
		return Permit{}, fmt.Errorf("disposal: 册载败: %w", err)
	}
	book, _ := idx.Resolve(req.Venue, req.Account, req.Asset)
	if book == assetbook.Strategic {
		return Permit{}, fmt.Errorf("disposal: %s/%s=%s 册——战略持仓永禁动（D-0050第一条）", req.Venue, req.Asset, book)
	}
	if book == assetbook.Strategy {
		return Permit{}, fmt.Errorf("disposal: %s/%s=策略仓册——生命周期系统全权，核销类动作禁止触碰", req.Venue, req.Asset)
	}
	th, err := g.thresholds(ctx)
	if err != nil {
		return Permit{}, fmt.Errorf("disposal: 阈值配置读败: %w", err)
	}
	if book == assetbook.Ambiguous && req.USDEst > th.freeUSD {
		return Permit{}, fmt.Errorf("disposal: %s/%s 未归类歧义资产超$%.2f——章法第一条：先归类裁定落ops_event判词行再处置", req.Asset, req.Venue, th.freeUSD)
	}
	nav, err := g.navUSD(ctx)
	if err != nil {
		return Permit{}, fmt.Errorf("disposal: NAV 读败: %w", err)
	}
	eff := th.threshold
	if nav > 0 && th.navPct*nav < eff {
		eff = th.navPct * nav
	}
	p := Permit{Book: book, Threshold: eff}
	switch {
	case req.USDEst <= th.freeUSD:
		p.Tier = "free"
		return p, nil
	case req.USDEst <= eff:
		p.Tier = "brief" // 当日简报义务归 beat 面——闸放行
		return p, nil
	default:
		if req.RulingRef == "" {
			return Permit{}, fmt.Errorf("disposal: %s 超阈值 $%.2f>min($%.0f,%.1f%%NAV=$%.2f)——事前裁决行必填(ruling_ref=ops_event裁决id)", req.Asset, req.USDEst, th.threshold, th.navPct*100, th.navPct*nav)
		}
		id, ok, err := g.rulingOK(ctx, req.RulingRef, req.Asset)
		if err != nil {
			return Permit{}, fmt.Errorf("disposal: 裁决行核验败: %w", err)
		}
		if !ok {
			return Permit{}, fmt.Errorf("disposal: ruling_ref=%s 无在案裁决行(event=裁决∧seat∈业主/COS∧note含%s)——fail-closed", req.RulingRef, req.Asset)
		}
		p.Tier, p.RulingID = "ruling", id
		return p, nil
	}
}

// ExecuteConvert execution convert 原语硬闸——authorize 先行，
// 超阈值无 ruling_ref 在 venue 调用前 fail-closed；放行后按
// kind 转发对应端点（body 由调用侧组——本原语只做闸+透传，
// execution 保持哑管）。返回 venue 原始响应。
func (g *Gate) ExecuteConvert(ctx context.Context, api ConvertAPI, kind string, req Req, body []byte) (json.RawMessage, error) {
	if _, err := g.Authorize(ctx, req); err != nil {
		return nil, err
	}
	path := map[string]string{
		"easy-convert":  "/api/v5/trade/easy-convert",
		"asset-convert": "/api/v5/asset/convert/trade",
	}[kind]
	if path == "" {
		return nil, fmt.Errorf("disposal: 未知 convert kind %q", kind)
	}
	return api.Post(ctx, path, body)
}

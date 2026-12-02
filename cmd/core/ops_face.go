// ops_face.go —— 系统健康+复盘读面（T-0170——/md/status、/report 手集 JSON
// 收编入 CoreService 契约，D-0009：有 proto 的面=绝对 proto）。判据全在
// 服务端算定（节拍阈值逐件钦定），前端零判据零计算——所见即所判。
package main

import (
	"context"
	"encoding/json"
	"log"
	"sort"
	"strconv"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"o/internal/gen/dashboardv1"
)

// GetSystemHealth 采集健康全集：逐件足迹新鲜度（服务端判态）+进程内指标
// （帧计数/最近帧/拒因/带宽——原 /md/status 三件收编）。
func (c coreService) GetSystemHealth(ctx context.Context,
	_ *dashboardv1.GetSystemHealthRequest) (*dashboardv1.GetSystemHealthResponse, error) {
	r := &dashboardv1.GetSystemHealthResponse{}
	for _, b := range healthComps() {
		comp := &dashboardv1.SystemComponent{Component: b.name, Fact: b.fact,
			Host: b.host, Exch: b.exch, Cat: b.cat, State: 0, Note: ""}
		var ts *time.Time
		if err := c.pool.QueryRow(ctx, b.query).Scan(&ts); err != nil {
			comp.State, comp.Note = 2, "查询败（读件缺）"
		} else if ts == nil {
			if b.zeroNote != "" { // 语义空态面（空行≠死）——逐件钦定注
				comp.State, comp.Note = b.zeroState, b.zeroNote
			} else { // 常规面零行=读件缺（禁假绿）
				comp.State, comp.Note = 2, "零行——读件缺"
			}
		} else {
			comp.LastWrite = tsProto(*ts)
			switch d := time.Since(*ts); {
			case d > b.dead:
				comp.State = 2
			case d > b.warn:
				comp.State = 1
			}
			// 黄/红=附处理建议（runbook 指针——规则化诊断非臆测；绿不带建议）。
			if comp.State != 0 && b.fix != "" {
				if comp.Note != "" {
					comp.Note += "；"
				}
				comp.Note += b.fix
			}
		}
		r.Components = append(r.Components, comp)
	}
	// T-0218：「评估与队列」语义哨兵四行（鲜度环外的判词/积压/名册面——
	// 管「判词说什么」非「数据来没来」；host=sg cat=ops 钦定）。
	r.Components = append(r.Components, c.evalQueueRows(ctx)...)
	if c.md != nil {
		r.Frames = c.md.frames()
		r.Rejects = map[string]int64{}
		for k, v := range c.md.rejects() {
			r.Rejects[k] = v
		}
		r.NetKbps = c.md.netKbps()
		r.NetChannels = map[string]int64{}
		for k, v := range c.md.netChannels() {
			r.NetChannels[k] = v
		}
		if t := c.md.lastFrame(); !t.IsZero() {
			r.LastFrame = tsProto(t)
		}
	}
	return r, nil
}

// ListReports fin_report 直出（metrics jsonb 服务端解键值对——键序稳定输出）。
func (c coreService) ListReports(ctx context.Context,
	req *dashboardv1.ListReportsRequest) (*dashboardv1.ListReportsResponse, error) {
	period := req.GetPeriod()
	if period == "" {
		period = "daily"
	}
	n := int(req.GetN())
	if n <= 0 || n > 90 {
		n = 8
	}
	r := &dashboardv1.ListReportsResponse{}
	var total int32
	if err := c.pool.QueryRow(ctx,
		"SELECT count(*) FROM fin_report WHERE period=$1", period).Scan(&total); err != nil {
		return nil, err
	}
	r.Total = total
	rows, err := c.pool.Query(ctx, `SELECT period,period_start,period_end,metrics,note,generated_at
		FROM fin_report WHERE period=$1 ORDER BY period_start DESC LIMIT $2 OFFSET $3`,
		period, n, int(req.GetOffset()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p, note string
		var s, e, g time.Time
		var raw json.RawMessage
		if err := rows.Scan(&p, &s, &e, &raw, &note, &g); err != nil {
			return nil, err
		}
		row := &dashboardv1.ReportRow{Period: p, Note: note,
			PeriodStart: tsProto(s), PeriodEnd: tsProto(e), GeneratedAt: tsProto(g)}
		var m map[string]float64
		if err := json.Unmarshal(raw, &m); err != nil {
			log.Printf("[ops] report %s metrics 解码败: %v", p, err)
		}
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			row.Metrics = append(row.Metrics, &dashboardv1.ReportMetric{K: k, V: m[k]})
		}
		r.Reports = append(r.Reports, row)
	}
	return r, rows.Err()
}

// GetEquityCurve NAV 日桶曲线（md_equity_curve ccy='NAV' 行——report 日拍供数；
// last(equity,ts)=timescale 末值聚，当日多拍（重启补拍）取末）。
func (c coreService) GetEquityCurve(ctx context.Context,
	req *dashboardv1.GetEquityCurveRequest) (*dashboardv1.GetEquityCurveResponse, error) {
	days := int(req.GetDays())
	if days <= 0 {
		days = 90
	}
	rows, err := c.pool.Query(ctx, `SELECT time_bucket('1 day',ts) AS day, last(equity,ts)
		FROM md_equity_curve WHERE ccy='NAV' AND ts>now()-make_interval(days=>$1)
		GROUP BY 1 ORDER BY 1`, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	r := &dashboardv1.GetEquityCurveResponse{}
	for rows.Next() {
		var day time.Time
		var eq float64
		if err := rows.Scan(&day, &eq); err != nil {
			return nil, err
		}
		r.Points = append(r.Points, &dashboardv1.EquityPoint{Day: tsProto(day), Nav: eq})
	}
	return r, rows.Err()
}

// ListCashflows 现金流全量下钻（kind 筛+分页下推——复盘面供数）。
func (c coreService) ListCashflows(ctx context.Context,
	req *dashboardv1.ListCashflowsRequest) (*dashboardv1.ListCashflowsResponse, error) {
	limit := int(req.GetLimit())
	if limit <= 0 {
		limit = 50
	}
	kind := req.GetKind()
	venue := req.GetVenue()
	r := &dashboardv1.ListCashflowsResponse{}
	var total int32
	// count 与 select 各自独立参数组（复用切片=占位符错位、$1 无引用 42P18 病灶）。
	cargs := []any{}
	cq := `SELECT count(*) FROM fin_cashflow WHERE 1=1`
	if kind != "" {
		cargs = append(cargs, kind)
		cq += ` AND kind=$` + strconv.Itoa(len(cargs)) + `::text`
	}
	if venue != "" {
		cargs = append(cargs, venue)
		cq += ` AND venue=$` + strconv.Itoa(len(cargs)) + `::text`
	}
	if err := c.pool.QueryRow(ctx, cq, cargs...).Scan(&total); err != nil {
		return nil, err
	}
	r.Total = total
	q := `SELECT id,occurred_at,kind,ccy,amount,coalesce(venue,'') FROM fin_cashflow WHERE 1=1`
	args := []any{}
	if kind != "" {
		args = append(args, kind)
		q += ` AND kind=$` + strconv.Itoa(len(args)) + `::text`
	}
	if venue != "" {
		args = append(args, venue)
		q += ` AND venue=$` + strconv.Itoa(len(args)) + `::text`
	}
	q += ` ORDER BY id DESC LIMIT $` + strconv.Itoa(len(args)+1) + ` OFFSET $` + strconv.Itoa(len(args)+2)
	args = append(args, limit, int(req.GetOffset()))
	rows, err := c.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var at time.Time
		var kind, ccy, venue string
		var amt float64
		if err := rows.Scan(&id, &at, &kind, &ccy, &amt, &venue); err != nil {
			return nil, err
		}
		r.Rows = append(r.Rows, &dashboardv1.CashflowRow{Id: id,
			OccurredAt: tsProto(at), Kind: kind, Ccy: ccy, Amount: amt, Venue: venue})
	}
	return r, rows.Err()
}

func tsProto(t time.Time) *timestamppb.Timestamp {
	return timestamppb.New(t.UTC())
}

// cockpit_face.go —— T-0239 业主驾驶舱 GetCockpit：五块只读聚合
// （存活+钱面+工单+待开仓+在做什么）。服务端判态派生，前端零判据。
package main

import (
	"context"
	"time"

	"o/internal/gen/dashboardv1"
	"o/internal/ledger/report"
	"o/internal/platform/capscope"
)

// stageOf 事件→阶段派生（钦定映射：领单=施工/收口·移交=等审计/挂起=挂起/
// 裁决=闭环；开工=调研中——票面语「各席最新一条自报映射」）。
func stageOf(ev string) string {
	switch ev {
	case "领单", "开工":
		return "施工"
	case "收口", "移交":
		return "等审计"
	case "挂起":
		return "挂起"
	case "裁决":
		return "闭环"
	default:
		return ev
	}
}

func (c coreService) GetCockpit(ctx context.Context,
	req *dashboardv1.GetCockpitRequest) (*dashboardv1.GetCockpitResponse, error) {
	r := &dashboardv1.GetCockpitResponse{Money: &dashboardv1.CockpitMoney{}}
	var minBeat *time.Time
	var worstSeat *string

	// ①⑤ 存活面+在做什么：每席最新自报→阶段派生
	rows, err := c.pool.Query(ctx,
		`SELECT seat,ticket,event,ts,note FROM ops_seat_latest`)
	if err != nil {
		r.Missing = append(r.Missing, "seats")
	}
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var s dashboardv1.CockpitSeat
			var ts *time.Time
			if err := rows.Scan(&s.Seat, &s.Ticket, &s.Event, &ts, &s.Note); err == nil {
				s.Stage = stageOf(s.Event)
				if ts != nil {
					s.Ts = tsProto(*ts)
				}
				r.Seats = append(r.Seats, &s)
			}
		}
		if rows.Err() != nil {
			r.Missing = append(r.Missing, "seats")
		}
	}

	// ①⑥ T-0308：①存活瓦片改生产岗册源（fin_employee_registry——meta
	// ops_seat_latest/ops_headless 出业主 KPI 视线；同 GetFlowPulse 口径
	// 勿双写——同名 SQL 式内查；读败=missing "roster"）。
	// T-0344：pure_interactive 席形（COS——无心跳径，闲=设计态非病态）豁免
	// worst-lag 与 active 计数；headless 岗 600s 钉红判据零放宽。
	if err := c.pool.QueryRow(ctx, `SELECT count(*), min(last_beat),
		(SELECT name FROM fin_employee_registry WHERE status='active' AND meta->>'form' IS DISTINCT FROM 'pure_interactive' ORDER BY last_beat LIMIT 1)
		FROM fin_employee_registry WHERE status='active' AND meta->>'form' IS DISTINCT FROM 'pure_interactive'`).
		Scan(&r.RosterActive, &minBeat, &worstSeat); err != nil {
		r.Missing = append(r.Missing, "roster")
	} else if minBeat != nil {
		r.RosterWorstLagS = int64(time.Since(*minBeat).Seconds())
		if worstSeat != nil {
			r.RosterWorstSeat = *worstSeat
		}
	}

	// ② 钱面：月净利+本金水位+近30d 日净序列——T-0422 统一实现盈亏口径
	// （report.Realized 单源四面同读；旧 5-kind 全腿径把开仓置换流出当亏
	// =月净假红病灶根修。UTC 月界 Go 侧钉死）。
	moneyErr := false
	mnow := time.Now()
	my, mm, _ := mnow.UTC().Date()
	if v, err := report.Realized(ctx, c.pool,
		time.Date(my, mm, 1, 0, 0, 0, 0, time.UTC), mnow); err != nil {
		moneyErr = true
	} else {
		r.Money.NetMonth = v
	}
	// T-0363 分母钉义：crypto 已入=cashflow deposit+withdraw 净+recon_adjust
	// （对账真钱属本金），滤 venue 出 mt5——mt5 deposit 基行走 mt5Live equity
	// 入账，不滤=同一笔 MT5 本金双计（病灶①）；recon_adjust 漏计（病灶③）。
	var cryptoIn float64
	if err := c.pool.QueryRow(ctx,
		`SELECT COALESCE(sum(amount),0) FROM fin_cashflow
		 WHERE kind IN ('deposit','withdraw','recon_adjust') AND venue<>'mt5' AND ccy IN ('USDT','USD') `).Scan(&cryptoIn); err != nil {
		moneyErr = true
	}
	if ds, derr := report.RealizedDaily(ctx, c.pool,
		mnow.Add(-30*24*time.Hour)); derr == nil {
		r.Money.Daily = append(r.Money.Daily, ds...)
	} else {
		moneyErr = true
	}
	// 敞口段（T-0241 D-0038 标尺）：未平名义合计 vs 本金×10% 硬上限——
	// 三态服务端判（<90%绿 顶格黄 越限红）；查询败=missing 显缺非冒零。
	// T-0351 双账合一：敞口改读统一持仓读面——执行仓未平 USD + 产品仓 dcd
	// 凭据 Σamt 估值（USDT/USD 直入，余按最新 tick；无 tick=0 不虚计，valCcy
	// 同径）。deny 凭据行不入（未执行拒单）。风险闸写径（risk/check.go）仍
	// fin_position 单账——闸面口径对齐归决策另裁，本票只动读面。
	// T-0364：kind='dcd'=策略域——业主域凭据视图分流 kind='dcd_owner'
	// 剔出敞口分子（业主独立仓收归，显示面最简隐；闸面同源）。
	// O-41395 件①：dcd 凭据估值改走 dcdExposureUSD→ccyPxUSD 鲜度优先
	// 共享件（原内联 LATERAL 只吃落库 UNION——index-tickers REST 现拉源
	// 两面同吃，散修即分叉禁复制）；USDT/USD 直入、无价=0 不虚计语义不变。
	var exposure float64
	expoOK := true
	if err := c.pool.QueryRow(ctx,
		`SELECT COALESCE(sum(notional_usd),0) FROM fin_position WHERE state<>'closed'`,
	).Scan(&exposure); err != nil {
		expoOK = false
	} else if d, derr := dcdExposureUSD(ctx, c.pool); derr != nil {
		expoOK = false
	} else {
		r.Money.Exposure = exposure + d
	}
	if !expoOK {
		moneyErr = true
	}
	if moneyErr {
		r.Missing = append(r.Missing, "money")
	}
	// 平台分列（T-0241 D-0038⑤升维——承诺/已入/停泊/敞口×平台+合计；
	// committed=配置键 cockpit.committed_<plat>（归属业主候答——键面留位）；
	// crypto=fin_cashflow 已入净（deposit+withdraw+recon_adjust 滤 mt5）；
	// MT5=mt5Live equity 现读）。
	// ②committed 键缺席显缺非吞零（驳回修②——三律③同口径）：键缺
	// =missing 名段+该行 committed 字段置 -1 哨兵（前端显「未设」非 0）。
	var commC, commM float64
	if err := c.pool.QueryRow(ctx, `SELECT value::float FROM app_config WHERE key='cockpit.committed_crypto'`).Scan(&commC); err != nil {
		commC, r.Missing = -1, append(r.Missing, "committed")
	}
	if err := c.pool.QueryRow(ctx, `SELECT value::float FROM app_config WHERE key='cockpit.committed_mt5'`).Scan(&commM); err != nil {
		commM = -1
		if !containsStr(r.Missing, "committed") {
			r.Missing = append(r.Missing, "committed")
		}
	}
	var parked float64
	_ = c.pool.QueryRow(ctx, `SELECT COALESCE(sum(amount),0) FROM fin_cashflow
		WHERE kind IN ('earn_in','earn_out') AND ccy IN ('USDT','USD') `).Scan(&parked)
	crow := &dashboardv1.CockpitPlatformRow{Platform: "crypto", Committed: commC,
		Deposited: cryptoIn, Parked: parked, Exposure: r.Money.Exposure}
	r.Money.Platforms = append(r.Money.Platforms, crow)
	mrow := &dashboardv1.CockpitPlatformRow{Platform: "MT5", Committed: commM}
	if c.mt5Live != nil {
		if accts, e := c.mt5Live(ctx); e == nil {
			// O-99980：本金水位=资本面——与 moneyRows 同源 capscope
			// SSOT 过滤（retired/excluded 户 equity 不进分母；册读败
			// 降级 nil=旧径全计——与 moneyRows 读败让位同律）。
			scopes, serr := capscope.Load(ctx, c.pool)
			if serr != nil {
				scopes = nil
			}
			for _, a := range accts {
				acctID := a.Venue + ":" + a.Login
				if scopes != nil && !scopes.Included(acctID, capscope.IncludeNAV) {
					continue
				}
				mrow.Deposited += a.Equity
			}
		} else {
			r.Missing = append(r.Missing, "exness")
		}
	}
	r.Money.Platforms = append(r.Money.Platforms, mrow)
	tot := &dashboardv1.CockpitPlatformRow{Platform: "total",
		Committed: commC + commM, Deposited: crow.Deposited + mrow.Deposited,
		Parked: crow.Parked + mrow.Parked, Exposure: crow.Exposure + mrow.Exposure}
	r.Money.Platforms = append(r.Money.Platforms, tot)
	// ①敞口分母=跨平台已入合计（D-0038 帽按全平台本金非 crypto 单口径——
	// 驳回修①：MT5 equity 3.2K 入分母防假红）。T-0363：本金水位 Capital
	// 同钉此口径（跨平台已入合计——对拍业主实数 okx+mt5）。
	r.Money.Capital = tot.Deposited
	r.Money.ExposureLimit = tot.Deposited * 0.10
	if r.Money.ExposureLimit > 0 {
		switch ratio := tot.Exposure / r.Money.ExposureLimit; {
		case ratio > 1.0:
			r.Money.ExposureState = 2
		case ratio >= 0.9:
			r.Money.ExposureState = 1
		default:
			r.Money.ExposureState = 0
		}
	}
	now := time.Now()
	r.AsOf = tsProto(now)

	// ③ 工单板：ops_ticket_state 派生态（闭环只看近 7d——过滤谓词下推 SQL）；
	// T-0262 真分页：稳定序 ts DESC,ticket DESC（ticket 唯一=决胜键，同 ts
	// 不漂移）+LIMIT/OFFSET，tickets_total=同谓词计数（前端零判据口径）。
	const ticketFilter = `event IN ('领单','开工','收口','移交','挂起') OR ts>now()-interval '7 days'`
	lim := int(req.GetTicketLimit())
	if lim <= 0 {
		lim = 10
	}
	off := max(int(req.GetTicketOffset()), 0)
	if err := c.pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_ticket_state WHERE `+ticketFilter).Scan(&r.TicketsTotal); err != nil {
		r.Missing = append(r.Missing, "tickets")
	}
	// T-0267 件A：票→累计 token 聚合 LEFT JOIN（ops_ticket_usage——零账行
	// =usage_rows 0，前端显「—」分辨「零用量」与「无账」）。
	tr, err := c.pool.Query(ctx,
		`SELECT t.ticket,t.event,t.ts,t.seat,
			COALESCE(u.toks,0),COALESCE(u.n,0)
		 FROM ops_ticket_state t
		 LEFT JOIN (
			SELECT ticket,count(*) n,
				sum(COALESCE(prompt_tokens,0))+sum(COALESCE(completion_tokens,0)) toks
			FROM ops_ticket_usage GROUP BY ticket
		 ) u ON u.ticket=t.ticket
		 WHERE `+ticketFilter+
			` ORDER BY t.ts DESC, t.ticket DESC LIMIT $1 OFFSET $2`, lim, off)
	if err != nil && !containsStr(r.Missing, "tickets") {
		r.Missing = append(r.Missing, "tickets")
	}
	if err == nil {
		defer tr.Close()
		for tr.Next() {
			var tk dashboardv1.CockpitTicket
			var ts *time.Time
			if tr.Scan(&tk.Ticket, &tk.State, &ts, &tk.Seat,
				&tk.TotalTokens, &tk.UsageRows) != nil {
				continue
			}
			switch tk.State {
			case "领单", "开工", "收口", "移交":
				tk.State = "在飞"
			case "挂起":
				tk.State = "挂起"
			default:
				tk.State = "闭环"
			}
			if ts != nil {
				tk.Ts = tsProto(*ts)
			}
			r.Tickets = append(r.Tickets, &tk)
		}
	}

	// ④ 待开仓：armed 提案+TTL 倒计时（24h 默认同 lifecycle 口径）
	ar, err := c.pool.Query(ctx,
		`SELECT id,inst_id,direction,created_at,
			COALESCE((SELECT value::float FROM app_config WHERE key='lifecycle.armed_ttl_h'),24)-EXTRACT(EPOCH FROM now()-created_at)/3600.0
		 FROM fin_proposal WHERE state='fin_armed' ORDER BY created_at`)
	if err != nil {
		r.Missing = append(r.Missing, "armed")
	}
	if err == nil {
		defer ar.Close()
		for ar.Next() {
			var a dashboardv1.CockpitArmed
			var t time.Time
			if ar.Scan(&a.Id, &a.InstId, &a.Direction, &t, &a.TtlHoursLeft) == nil {
				a.Created = tsProto(t)
				r.Armed = append(r.Armed, &a)
			}
		}
	}

	// ⑥ 无头状态面并入首帧（T-0268——getHeadless 并入 getCockpit 一往返；
	// unary GetHeadless 保留=断流复连回补径）。读败=missing 名段显缺非冒零。
	if hl, herr := c.GetHeadless(ctx, &dashboardv1.GetHeadlessRequest{}); herr != nil {
		r.Missing = append(r.Missing, "headless")
	} else {
		r.Headless = hl
	}
	// ⑦ 工作流管道并入首帧（驾驶舱 v4 三卡合一——ops_event 流水重建管道，
	// 一往返同族径）。读败=missing 名段显缺非冒零。
	if pl, perr := c.GetPipeline(ctx, &dashboardv1.GetPipelineRequest{}); perr != nil {
		r.Missing = append(r.Missing, "pipeline")
	} else {
		r.Pipeline = pl
	}
	// ⑧ 在办检查点面并入首帧（在办契读侧件——每场 unit 各自在办什么;
	// 判态/闭账逻辑件见 doing_face.go）。读败=missing 名段显缺非冒零。
	c.doingRows(ctx, r)
	return r, nil
}

// containsStr 名段判存（missing 幂等件）。
func containsStr(xs []string, v string) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

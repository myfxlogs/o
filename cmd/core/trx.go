// trx.go —— TRX 自营盘采集臂装配（T-0108 nox 移植；T-0110 整品升级——
// 独立页+全功能读面+trxvote 引擎旗歇）。trx 链上 4 采集器+cmc 采集+WS 事件流，
// Poll 周期=app_config trx.poll_seconds（缺 300s fail-closed 跳臂）。凭据=
// app_secrets 密文列解（业主条件请求未供=臂让位显形不假零）。D-629：全面
// 「业绩外·自营盘」——数据面独挂不塞 Overview/nav_total。
package main

import (
	"context"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/data/cmc"
	"o/internal/data/fact"
	"o/internal/data/trx"
	"o/internal/platform/condreq"
	"o/internal/platform/config"
	"o/internal/platform/roster"
	"o/internal/store/pgstore"
)

// trxWiring 采集件共享装配（T-0110——采集臂与读面/刷新踢/投票引擎同源单例；
// nil 件=让位显形不假零）。
type trxWiring struct {
	pool        *pgxpool.Pool
	cfg         *config.Client
	st          *pgstore.Store
	accts       *trx.AccountCollector
	txs         *trx.TxsCollector
	wit         *trx.WitnessCollector
	apr         *trx.AprCollector
	cmcLive     func() cmc.LiveState // nil=WS 未接线（freshLive DB 兜底径）
	cmcWsHealth func() bool          // nil=false（REST 兜底显形）
}

// trxArms 双臂发射+装配返回（T-0110：wiring 供读面/刷新踢/引擎同源消费）。
func trxArms(ctx context.Context, errc chan<- error, pool *pgxpool.Pool, cfg *config.Client) *trxWiring {
	w := &trxWiring{pool: pool, cfg: cfg, st: pgstore.NewStore(pool)}
	go trxArm(ctx, errc, w)
	go cmcArm(ctx, errc, w)
	go trxvoteArm(ctx, errc, w) // T-0110 旗歇引擎（trx.vote_enabled=false 停驶待令）
	return w
}

// trxArm TRX 链上采集臂（地址缺=让位不误报——业主条件请求件）。
func trxArm(ctx context.Context, errc chan<- error, w *trxWiring) {
	addr, err := w.cfg.GetString("trx.stake_address")
	if err != nil || addr == "" {
		log.Printf("[trx] stake_address 键缺/空——链上采集臂让位（业主条件请求件）")
		return
	}
	secs := 300
	if v, e := w.cfg.GetFloat("trx.poll_seconds"); e == nil && v > 0 {
		secs = int(v)
	}
	apiKey := func() string { v, _ := w.cfg.GetString("trx.trongrid_api_key"); return v }
	w.accts = trx.NewAccountCollector(addr, w.st, "https://api.trongrid.io",
		"https://apilist.tronscan.org", apiKey)
	// T-0182 凭据语义错配根修：/v1//wallet 径=TronGrid 面（TRON-PRO-API-KEY
	// 成对）；tronscan /api/ 径=公开面零凭据（trongrid key 灌 tronscan=401 间歇
	// 实证病灶——凭据语义错配典型坑）。witness/apr 基址同律纠。
	// T-0265：rental_payers/floor 双硬码回归根修——装配面热读 app_config
	// （getter 按次读=严格热启非 boot 捕获；rental_payers=逗号分隔地址集）。
	payers := trxRentalPayersGetter(w.cfg)
	floor := func() float64 {
		v, _ := w.cfg.GetFloat("trx.floor_pct")
		return v
	}
	w.txs = trx.NewTxsCollector(addr, w.st, "https://api.trongrid.io",
		apiKey, "https://apilist.tronscan.org", payers, floor)
	// 装配面防再发断言（T-0265 钦定四④）：名单空→ops_event 告警不静默空跑。
	if len(payers()) == 0 {
		log.Printf("[trx] trx.rental_payers 键缺/空——rental_income 分类降级 deposit（ops_event 告警落行）")
		if err := trxAlertRentalPayersEmpty(ctx, w.pool); err != nil {
			log.Printf("[trx] ops_event 告警写败: %v", err)
		}
	}
	w.wit = trx.NewWitnessCollector(addr, w.st, "https://api.trongrid.io", apiKey)
	w.apr = trx.NewAprCollector(addr, w.st, "https://apilist.tronscan.org")
	if err := roster.Register(ctx, w.pool, "TRX 链上采集", "trx",
		"账户资源+txs+witness+APR 采集岗", nil); err != nil {
		errc <- err
		return
	}
	poll := func() {
		if _, err := w.accts.Poll(ctx); err != nil {
			log.Printf("[trx] account 采集败: %v", err)
		}
		if _, err := w.txs.Poll(ctx); err != nil {
			log.Printf("[trx] txs 采集败: %v", err)
		}
		if _, err := w.wit.Poll(ctx); err != nil {
			log.Printf("[trx] witness 采集败: %v", err)
		}
		if _, err := w.apr.Poll(ctx); err != nil {
			log.Printf("[trx] apr 采集败: %v", err)
		}
		trxRollup(ctx, w) // T-0110：日终 rollup（幂等 ON CONFLICT(day)——随拍补当日）
	}
	go roster.BeatLoop(ctx, w.pool, "TRX 链上采集", 30*time.Second, errc)
	log.Printf("[trx] 链上采集臂上岗 addr=%s poll=%ds", addr, secs)
	poll()
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Duration(secs) * time.Second): // sched-exempt-ok：外部 venue 采集节拍（非周期环病——Poll 单次真读）
			poll()
		}
	}
}

// trxRentalPayersGetter app_config trx.rental_payers 热读取件（T-0265——
// 逗号分隔地址集；键缺/空=空集，由装配面断言显形非静默）。返回值已 trim
// 去空——len==0 即 collector 实效空集。
func trxRentalPayersGetter(cfg *config.Client) func() []string {
	return func() []string {
		v, err := cfg.GetString("trx.rental_payers")
		if err != nil {
			return nil
		}
		var out []string
		for _, a := range strings.Split(v, ",") {
			if a = strings.TrimSpace(a); a != "" {
				out = append(out, a)
			}
		}
		return out
	}
}

// trxAlertRentalPayersEmpty 名单空告警落 ops_event（T-0265 钦定四④）。
// seat=o-core/event=异常——席存活面显形；ticket 空挂——工单板轴
// ops_ticket_state 只收 ticket 非空行，不污染 T-0265 调度相位。
func trxAlertRentalPayersEmpty(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('o-core','异常','','trx.rental_payers 键缺/空——rental_income 分类降级 deposit（T-0265 防再发断言）')`)
	return err
}

// cmcArm CMC 纯读采集臂（凭据未供=让位显形——业主条件请求件 fin_condition_gap）。
func cmcArm(ctx context.Context, errc chan<- error, w *trxWiring) {
	// 凭据密文列解（凭据归 pg 律——app_config 禁明文凭据，T-0108 返修）。
	sec := func(k string) string {
		b, err := w.cfg.Secret(ctx, k)
		if err != nil {
			return ""
		}
		return string(b)
	}
	cmc.SetCreateTplHex(sec("cmc.create_tpl")) // 重登模板密件注入（nox wire_cmc.go:22 同位）
	email, pass := sec("cmc.email"), sec("cmc.password")
	acctS, _ := w.cfg.GetString("cmc.account_id") // 非密装配键（账户号非凭据）
	acct, _ := strconv.ParseInt(acctS, 10, 64)
	if email == "" || pass == "" || acct == 0 {
		log.Printf("[cmc] 凭据键缺——采集臂让位（业主条件请求件——对冲腿显读件缺）")
		_ = condreq.Request(ctx, w.pool, "credential", "cmc", "cmc.email+cmc.password+cmc.account_id",
			`{"missing":"凭据/账户号三件","impact":"CMC 对冲腿采集臂停摆"}`)
		return
	}
	pool, st := w.pool, w.st
	// 中继径判定:cmc.ws_base/cmc.rest_base 任一覆写→浏览器单会话径,Go 侧
	// 零会话(单会话制——任何 createsession 踢掉浏览器 web 会话,SG 23:04
	// 乒乓实证;auth 帧中继不验,REST 由浏览器页内 fetch 代发)。
	wsBase, _ := w.cfg.GetString("cmc.ws_base")
	restBase, _ := w.cfg.GetString("cmc.rest_base")
	if restBase == "" {
		restBase = cmc.DefaultRestBase
	}
	var auth cmc.JWTProvider
	relayMode := wsBase != "" || restBase != cmc.DefaultRestBase
	if relayMode {
		auth = cmc.NewStaticJWT("relay")
		log.Printf("[cmc] 中继径——Go 侧零会话(浏览器单会话制) ws=%s rest=%s", wsBase, restBase)
	} else {
		am := cmc.NewAuthManager(email, pass, acct, cmc.DefaultPlatformBase)
		go am.StartRefresh(ctx)
		auth = am
	}
	// WS 事件流（T-0110：LiveState 内存态=对冲结构 freshLive 主源；ws_disabled
	// 热启回退全 REST——nox wire_cmc 同语义）。
	wsOff, _ := w.cfg.GetBool("cmc.ws_disabled")
	var wsClient *cmc.WsClient
	if !wsOff {
		if wsBase == "" {
			wsBase = cmc.DefaultWsBase
		}
		ws := cmc.NewWsClient(auth, acct, st, wsBase, restBase)
		wsClient = ws
		w.cmcLive = ws.LiveState
		w.cmcWsHealth = ws.IsHealthy
		go ws.Run(ctx) // sched-exempt-ok：WS 事件流（有流用流——断流自愈循环）
		log.Printf("[cmc] WS 事件流接线（LiveState 内存态供数）")
	}
	if err := roster.Register(ctx, pool, "CMC CFD 采集", "cmc", "prices/account/history 纯读采集岗", nil); err != nil {
		errc <- err
		return
	}
	go roster.BeatLoop(ctx, pool, "CMC CFD 采集", 30*time.Second, errc)
	prices := cmc.NewPricesCollector(auth, "X-AFQUL", st, restBase)
	accts := cmc.NewAccountCollector(auth, acct, st, restBase)
	hist := cmc.NewHistoryCollector(auth, acct, st, restBase)
	beat := cmc.NewConsumeBeat(0) // 54609 消费龄心跳——空仓vs断供可分观察面
	// 腿级 90s 时限：采集 HTTP 走 http.DefaultClient 无自超时——挂死楔 poll
	// goroutine=静默死第四形态（54609 病灶机制）。腿 ctx 截断→败情可见+龄攀升件。
	pollLeg := func(leg string, f func(context.Context) ([]fact.Fact, error)) {
		lctx, cancel := context.WithTimeout(ctx, 90*time.Second)
		defer cancel()
		if _, err := f(lctx); err != nil {
			log.Printf("[cmc] %s 采集败: %v", leg, err)
		} else {
			beat.OK(leg)
		}
	}
	poll := func() {
		if err := auth.Login(ctx); err != nil {
			log.Printf("[cmc] login 败（本轮采集让位）: %v", err)
			return
		}
		pollLeg("prices", prices.Poll)
		pollLeg("account", accts.Poll)
		pollLeg("history", hist.Poll)
		beat.Beat(ctx, w.pool, wsClient)
	}
	log.Printf("[cmc] 纯读采集臂上岗 acct=%d", acct)
	poll()
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Minute): // sched-exempt-ok：CMC REST 采集节拍（venue 限频礼貌）
			poll()
		}
	}
}

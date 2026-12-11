// collector —— 采集面外置开发机蒸馏件（采集器机）（T-0137/D-0020）：dev 跑全宇宙 WS
// （index-tickers/mark-price/funding-rate 全量），蒸馏态 upsert 直写 SG md_* 表
// （SSH 隧道径——写权 collector_rw 收窄件）。键域契约：同键 upsert 最新 ts 赢。
// T-0171 快照价格全面退役：spot_last/mark_price REST 轮询兜底件全撤——
// mark/index 行唯一来源=WS 全量订阅（REST 只准条款/目录注册面）。
package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/data/btcwatch"
	"o/internal/data/mdsnap"
	"o/internal/data/okxws"
	"o/internal/mt5"
	"o/internal/platform/config"
	"o/internal/platform/hostmetrics"
	"o/internal/platform/pgguard"
	"o/internal/platform/roster"
	"o/internal/platform/writefail"
	"o/internal/research/sigdist"
	"o/internal/trading/okxexec"
)

func main() {
	ctx := context.Background()
	dsn := os.Getenv("SG_PG_DSN") // env 白名单件（隧道终点 SG PG——开发机出口）
	if dsn == "" {
		log.Fatal("SG_PG_DSN 缺——桥写径无目的地 fail-closed")
	}
	pcfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		log.Fatalf("SG PG DSN 解析败: %v", err)
	}
	pgguard.GuardPool(pcfg) // T-0154 事务残留守卫（同源普查——自建池同守）
	pool, err := pgxpool.NewWithConfig(ctx, pcfg)
	if err != nil {
		log.Fatalf("SG PG 连接败: %v", err)
	}
	defer pool.Close()
	// T-0169 分域：席位台账归 SG 册（fin_employee_registry）——ROSTER_PG_DSN 钉
	// 隧道径池（D-0030 §五直 beat）；业务写面=本池（PG-md 正本）。
	var rpool *pgxpool.Pool
	if rp := os.Getenv("ROSTER_PG_DSN"); rp != "" {
		var rerr error
		rpool, rerr = pgxpool.New(ctx, rp)
		if rerr != nil {
			log.Fatalf("roster 池连接败: %v", rerr)
		}
		defer rpool.Close()
		// T-0173 主机自报 30s 拍；T-0434 一体装配对机停拍探针（o-core 死本侧代吼）。
		go hostmetrics.Start(ctx, rpool, "dev", "/", 30*time.Second)
		roster.SetRegistryPool(rpool)
		writefail.SetPool(rpool) // 写败/断流升件自报面（池未装配=nil 守位——O-99998 律）
	}
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		log.Fatalf("config load: %v", err)
	}
	go func() { // 快照热载（config_changed 重载——凭据/址链/符号集热更免重启）
		if err := cfg.Watch(ctx); err != nil && ctx.Err() == nil {
			log.Printf("[collector] config watch 终: %v", err)
		}
	}()
	cli := okxexec.NewClient(okxexec.Credentials{}, false) // 公开面零凭据
	// T-0416 宇宙扩件=单一供给件（目录实读+TTL 常驻缓存）——订阅扩件与
	// 粗扫臂谱域同一供给件同读（原 universe() 桥面复制件归一）。
	uni := okxws.NewUniverseCatalog(cli.PublicGet, okxws.UniverseTTL)
	c := okxws.NewCollector(pool, cfg)
	c.AttachRestGet(cli.PublicGet) // 工单#13065③:日K史面回填读件（公开零凭据）
	c.FullSub = true               // 桥面=全量订阅（不受 SG 瘦身口径）
	c.T1Surface = true             // O-100021：T1 写面宿主标记——本件=OCI T1 唯一写域（md_1122 表在册侧）
	c.AlertKind = "bridge_stale"   // 面死告警 kind 覆写（T-0137 设计钉）
	c.ExpandSymbols = uni.Symbols
	c.AttachCTV(ctvFeed(cli))                             // T-0139 depth5 USD 额换算（instruments SWAP ctVal 实读）
	c.AttachOptChain(okxws.NewOptChain(cli.PublicGet, 0)) // O-32540 期权链采集面（covered-call 数据前置——加法件）
	errc := make(chan error, 4)
	go c.Run(ctx, errc)
	// T-0401 粗扫层：REST tickers 60s 全谱→md_tick_scan（两级采集制①——
	// 筛选精度层钦定例外件；执行精度仍归 WS tickers 流）。T-0416：谱域=
	// 宇宙扩件目录全集（目录读败 fail-closed 不虚构谱域）。T-0427 粗扫
	// 扩全宇宙：三族各一发各判——族读败该族让位他族照常（同供给件
	// FamSet 逐族挂线，fail-closed 粒度到族）。
	sp := okxws.NewScanPoller(pool, cfg, cli.PublicGet)
	sp.Gates = map[string]okxws.ScanGate{
		"SWAP":    uni.FamSet("SWAP"),
		"SPOT":    uni.FamSet("SPOT"),
		"FUTURES": uni.FamSet("FUTURES"),
	}
	go sp.Run(ctx, errc)
	// O-35587②/#35490：OI 状态拍臂（md_open_interest——OKX OI 无 WS 频道
	// REST 快照唯一取数道；清算流归 okxws liquidation-orders WS 订阅在 collector 内）。
	go okxws.NewOIPoller(pool, cli.PublicGet).Run(ctx, errc)
	sd := sigdist.New(pool)
	sd.AttachConfig(cfg)
	go sd.Run(ctx, errc) // 桥二期信号蒸馏拍（basis_ann/funding_view/xvenue→md_signal）
	// T-0141 MT5 quote-only 桥腿（共享会话纯消费腿——<venue>.session_token
	// 共享行复挂，永不 ConnectEx）。O-37448：桥腿编目=<venue> 自
	// bridge.<venue>.symbols 键枚举（app_config 桥域——PG-md 可读零 roster
	// 依赖；键增删 60s 重扫即拍即起停——加户零码同汇市巡径）。
	go bridgeLegs(ctx, pool, cfg, errc)
	// O-100006 CN-005 T0 易腐公开数据面：OKX books5 1min 快照+trades
	// 事件级(top10)/1m 聚合(全 cohort)→md 三超表。pool=md 域写径；
	// ev=rpool fin 域证据面（app_config 正本+ops_event——rpool 缺=
	// 证据停摆如实记不装死，同 btcwatch 守位律）。
	mds := mdsnap.New(pool, rpool, cli.PublicGet)
	go mds.Run(ctx, errc)
	// O-47513 BTC 链上入金盯——esplora 零凭据证据链（证据面=ops_event SG
	// 侧，rpool=ROSTER_PG_DSN 隧道径 roster_rw INSERT+SELECT 在案实测；
	// 池缺=SG 不可达本件无处落证据，守位不起拍不装死）。
	if store := btcwatch.NewPGStore(rpool); store != nil {
		go btcwatch.New(store).Run(ctx, errc)
	} else {
		log.Printf("[collector] BTC 链上盯守位——ROSTER_PG_DSN 缺（ops_event 无落点）")
	}
	log.Printf("[collector] 采集桥起——全宇宙蒸馏写 SG（共写语义：同键最新 ts 赢）")
	for {
		select {
		case err := <-errc:
			if err != nil {
				log.Fatalf("[collector] 岗终: %v", err)
			}
		case <-ctx.Done():
			return
		}
	}
}

// bridgeLegs 桥腿编目环——bridge.<venue>.symbols 键集=quote 腿编制册
// （键在=该户起腿，键删=收腿；60s 重扫热更免重启）。每腿独立 ctx——
// 单腿死只退避本腿（BridgeCollector.Run 自带重连环不 return 至 ctx 终）。
func bridgeLegs(ctx context.Context, pool *pgxpool.Pool, cfg *config.Client, errc chan<- error) {
	legs := map[string]context.CancelFunc{}
	scan := func() {
		rows, err := pool.Query(ctx,
			`SELECT key FROM app_config WHERE key LIKE 'bridge.%.symbols'`)
		if err != nil {
			log.Printf("[collector] 桥腿编目读败本拍让位: %v", err)
			return
		}
		want := map[string]bool{}
		for rows.Next() {
			var k string
			if err := rows.Scan(&k); err != nil {
				continue
			}
			v := strings.TrimSuffix(strings.TrimPrefix(k, "bridge."), ".symbols")
			if v != "" {
				want[v] = true
			}
		}
		rows.Close()
		for v := range want {
			if _, ok := legs[v]; ok {
				continue
			}
			bc, err := mt5.NewBridgeCollector(pool, cfg, v)
			if err != nil {
				log.Printf("[collector] 桥腿 venue=%s 装配败: %v", v, err)
				continue
			}
			lctx, cancel := context.WithCancel(ctx)
			legs[v] = cancel
			go bc.Run(lctx, errc)
			log.Printf("[collector] 桥腿 venue=%s 起（bridge.%s.symbols 在册）", v, v)
		}
		for v, cancel := range legs {
			if !want[v] {
				cancel()
				delete(legs, v)
				log.Printf("[collector] 桥腿 venue=%s 键删——收腿", v)
			}
		}
	}
	scan()
	t := time.NewTicker(time.Minute) // sched-exempt-ok 桥腿编目热读拍（非业务轮询——venue 增删事件面）
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			for _, cancel := range legs {
				cancel()
			}
			return
		case <-t.C:
			scan()
		}
	}
}

// ctvFeed SWAP 合约面值实读（instruments SWAP——ctVal 币数/张；depth5 USD
// 额=px×sz×ctVal 换算源）。
func ctvFeed(cli *okxexec.Client) func(ctx context.Context) (map[string]float64, error) {
	return func(ctx context.Context) (map[string]float64, error) {
		raw, err := cli.PublicGet(ctx, "/api/v5/public/instruments?instType=SWAP")
		if err != nil {
			return nil, err
		}
		var rows []struct {
			InstID string `json:"instId"`
			CtVal  string `json:"ctVal"`
		}
		if err := json.Unmarshal(raw, &rows); err != nil {
			return nil, err
		}
		m := map[string]float64{}
		for _, r := range rows {
			v, err := strconv.ParseFloat(r.CtVal, 64)
			if err == nil && v > 0 {
				m[r.InstID] = v
			}
		}
		return m, nil
	}
}

// dcd.go —— dcd 臂+差扫岗装配（T-0102——research 域零 venue 依赖红线：
// feed/probe 闭包在此以 okcli 落地，解析/分类逻辑在域内纯函数。
// T-0170 认证读面：闭包参数换 authGetter 窄面——无凭据件与 readcred 持守件
// （401 自重取）同形透明）。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/data/okxws"
	"o/internal/platform/config"
	"o/internal/platform/notify"
	"o/internal/platform/rejects"

	"o/internal/research/analyst"
	"o/internal/research/band"
	"o/internal/research/banrecheck"
	ctxcoll "o/internal/research/ctx"
	"o/internal/research/dcd"
	"o/internal/research/dirmom"
	"o/internal/research/dirtrend"
	"o/internal/research/funding"
	"o/internal/research/gapscan"
	"o/internal/research/grammar"
	"o/internal/research/gridcfd"
	"o/internal/research/gridfit"
	"o/internal/research/hypothesis"
	"o/internal/research/oppsurface"
	"o/internal/research/ossfam"
	"o/internal/research/regime"
	"o/internal/research/researcher"
	"o/internal/research/scout"
	"o/internal/research/sigdist"
	"o/internal/research/trendmech"
	"o/internal/trading/okxexec"
	"o/internal/venue/onboard"
	"o/internal/venue/survey"
)

// dcdFeedFor 双币赢枚举 REST 面（<endpoint_family>/currency-pair → products?uly=
// 全对在架；信封数字 code 由 okxexec flexCode 兼容——坑条 okx-dcd-endpoint-dialect）。
// 非价格源：本面=静态条款/目录注册（strike/expiry/apr）——价格消费只准
// WS 流径行（T-0171 价格源律）。
// get429 限频退避重读件（T-0117 根修：boot 两臂同打 DCD 产品端点撞 429
// fail-closed 让位成静默死亡——429/5xx ≤3 次指数退避重试再让位；4xx 不重试）。
func get429(ctx context.Context, okcli authGetter, path string) ([]byte, error) {
	var raw []byte
	var err error
	for try := 0; try < 4; try++ {
		raw, err = okcli.Get(ctx, path)
		if err == nil {
			return raw, nil
		}
		msg := err.Error()
		if !strings.Contains(msg, "429") && !strings.Contains(msg, "http 5") {
			return nil, err // 非限频/服务端错不重试
		}
		if try == 3 {
			break
		}
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(time.Duration(1<<try) * time.Second): // sched-exempt-ok：429 退避
		}
	}
	return nil, err
}

func dcdFeedFor(okcli authGetter, rej *rejects.Door) dcd.Feed {
	return func(ctx context.Context, s dcd.Surface) ([]dcd.Product, error) {
		if okcli == nil {
			return nil, fmt.Errorf("dcd feed 缺席（凭据缺）")
		}
		raw, err := get429(ctx, okcli, s.EndpointFamily+"/currency-pair")
		if err != nil {
			return nil, err
		}
		pairs, err := dcd.ParseCurrencyPairs(raw)
		if err != nil {
			return nil, err
		}
		var out []dcd.Product
		var fail int
		for i, pr := range pairs {
			if i > 0 {
				time.Sleep(300 * time.Millisecond) // sched-exempt-ok：限流件——退避节拍（429 实证逐对连发风暴；sfp 族限速紧非轮询）
			}
			raw2, err := get429(ctx, okcli, fmt.Sprintf("%s/products?baseCcy=%s&quoteCcy=%s&optType=%s",
				s.EndpointFamily, pr.BaseCcy, pr.QuoteCcy, pr.OptType))
			if err != nil {
				fail++
				if rej != nil {
					rej.Inc("dcd_pair_429")
				}
				continue // T-0180：单对败=跳过续跑（部分集>全集成败丢弃——枚举是覆盖面非事务）
			}
			ps, err := dcd.ParseProducts(raw2)
			if err != nil {
				fail++
				if rej != nil {
					rej.Inc("dcd_pair_429")
				}
				continue // 解析败同型容错（部分集续跑）
			}
			out = append(out, ps...)
		}
		if len(pairs) > 0 && fail*2 > len(pairs) {
			// 半数级失败=系统性断供分型（非零星限频——整面照让位 fail-closed）
			return nil, fmt.Errorf("dcd feed 对级失败率>50%%（%d/%d——系统性断供分型整面让位）", fail, len(pairs))
		}
		return out, nil
	}
}

var httpStatusRe = regexp.MustCompile(`^http (\d{3}):`)

// gapProbeFor 差扫面探针（签名 GET+响应形通用提取：JSON 数组长=products 计数、
// avgRate/annualizedYield 正值=收益带位；错误分型=面缺席〔404/405〕/业务拒
// 〔APIError〕/瞬态〔其余上抛——fail-closed 不裁死〕）。
func gapProbeFor(okcli authGetter) gapscan.Probe {
	return func(ctx context.Context, f gapscan.ProbeFace) (gapscan.ProbeResult, error) {
		if okcli == nil {
			return gapscan.ProbeResult{}, fmt.Errorf("probe 缺席（凭据缺）")
		}
		raw, err := get429(ctx, okcli, f.Endpoint)
		if err != nil {
			var ae *okxexec.APIError
			if errors.As(err, &ae) {
				return gapscan.ProbeResult{}, &gapscan.FaceBizError{Code: ae.Code, Msg: ae.Msg}
			}
			if m := httpStatusRe.FindStringSubmatch(err.Error()); m != nil {
				st, _ := strconv.Atoi(m[1])
				if st == 404 || st == 405 {
					return gapscan.ProbeResult{}, &gapscan.FaceAbsentError{Status: st}
				}
			}
			return gapscan.ProbeResult{}, err
		}
		res := gapscan.ProbeResult{}
		var rows []map[string]any
		if json.Unmarshal(raw, &rows) == nil {
			res.Products = len(rows)
			for _, r := range rows {
				for _, k := range []string{"avgRate", "annualizedYield"} {
					if v, ok := r[k].(string); ok {
						if fv, e2 := strconv.ParseFloat(v, 64); e2 == nil && fv > 0 {
							res.YieldBearing = true
						}
					}
				}
			}
		} else {
			res.Products = 1 // 非数组形（单对象）——面通
		}
		return res, nil
	}
}

// researchArms 研究域四臂发射（T-0117：funding/dcd/差扫/假想官静默告警同挂
// 业主通道——读件缺席=让位 WARN 不炸 boot）。
// T-0353：finPool 贯通（件④业主资产域分流+件③升件行写径）；boot 族级阈
// 两级档红线审计（band.Audit——白名单外族<0.06/近确定族<0.04=漂移 Alert）。
func researchArms(ctx context.Context, errc chan<- error, pool *pgxpool.Pool,
	cfg *config.Client, finPool *pgxpool.Pool, finCfg *config.Client, okcli authGetter, alerter *notify.Alerter, rej *rejects.Door) {
	if bad := band.Audit(cfg.GetFloat); len(bad) > 0 {
		msg := fmt.Sprintf("族级阈两级档漂移（近确定族<0.04 或白名单外族<0.06——禁静默）: %v", bad)
		log.Printf("WARN [o-research] %s", msg)
		alerter.Alert(ctx, "band_audit_drift", msg)
	}
	fr := funding.NewRunner(pool, cfg)
	fr.AttachAlerter(alerter)
	// T-0150 起草闸读件：SPOT 目录复用 market/tickers 全量面（零新端点）。
	fr.AttachSpotFeed(func(ctx context.Context) ([]byte, error) {
		return get429(ctx, okcli, "/api/v5/market/tickers?instType=SPOT")
	})
	go fr.Run(ctx, errc)
	if en, err := cfg.GetBool("research.dcd.enabled"); err == nil && !en {
		log.Printf("[o-research] dcd 枚举臂退役（research.dcd.enabled=false——D-0037 退场）")
	} else {
		go dcd.NewRunner(pool, cfg).AttachFeed(dcdFeedFor(okcli, rej)).
			AttachCoins(okxCoinsFor(pool, okcli)).AttachFin(finPool).AttachAlerter(alerter).Run(ctx, errc)
	}
	go gapscan.NewRunner(pool, cfg).AttachProbe(gapProbeFor(okcli)).AttachAlerter(alerter).Run(ctx, errc)
	go oppsurface.NewRunner(pool, cfg).AttachFin(finPool).AttachAlerter(alerter).Run(ctx, errc) // O-49732 机会面五面量表臂（纯观测零处置——enabled 热启闸在臂内）
	hr := hypothesis.NewRunner(pool, cfg).AttachFin(finPool)                                    // T-0408 影域呈批径 fin 池
	hr.AttachAlerter(alerter)
	hr.AttachSignals(hypoSignalReader(pool)) // T-0140 信号读闸接线（sig 域→hypothesis 域投影）
	// T-0416 提名 catalog 闸：宇宙扩件同一供给件（venue 目录实读+TTL 缓存）
	// ——MUU 型假符（目录外 inst）进 fin_sub_request 前拒掉。
	uniCat := okxws.NewUniverseCatalog(okcli.Get, okxws.UniverseTTL)
	hr.AttachCatalog(uniCat.Set)
	go hr.Run(ctx, errc)
	gr := grammar.NewRunner(pool, cfg).AttachCoins(okxCoinsFor(pool, okcli)).
		AttachFin(finPool).AttachAlerter(alerter)
	if err := gr.ConfigureVolSell(); err != nil {
		log.Printf("WARN [o-research] vol-sell 复役闸未开启（fail-closed）: %v", err)
	}
	go gr.Run(ctx, errc) // T-0120 文法枚举臂；T-0215 vol-sell 实评 coins 缝；T-0356 SG enabled/连败闸
	// T-0300 venue scout 骨架臂（公开面零凭据——凭据型端点调用=票级禁线）。
	go scout.NewRunner(pool, cfg).AttachAlerter(alerter).Run(ctx, errc)
	// 棒1 方向族评估臂（dir_perp_mom paper-only——md_klines 1D→z 分→eval/
	// proposal；真单径未建，paper 结算域贯通登记）。
	go dirmom.NewRunner(pool, cfg).AttachAlerter(alerter).Run(ctx, errc)
	// 工单#11481 方向趋势族评估臂（perp-trend-daily paper-only——md_klines
	// 1D→Donchian 突破+winrate-CI→eval/proposal；真单径未建同棒1裁定）。
	go dirtrend.NewRunner(pool, cfg).AttachAlerter(alerter).Run(ctx, errc)
	// 工单O-32604 机械趋势假想卡②评估臂（trend_mech——BTC-USDT-SWAP 1D
	// Donchian20/10 手术刀 paper 模拟→fin_opp_eval；卡留 proposed 归死刑
	// 审查裁，本臂影子产出零执行零提案径）。
	go trendmech.NewRunner(pool, cfg).AttachAlerter(alerter).Run(ctx, errc)
	// 工单#25737 网格评估族臂（grid_spot——md_klines 1D OHLC 现货宇宙
	// →网格带回放→eval/proposal；execfam 已册 paper 域贯通#25840，
	// 真单径=okxgrid 双闸未通）。
	go gridfit.NewRunner(pool, cfg).AttachAlerter(alerter).Run(ctx, errc)
	// 工单O-41369 CFD 网格评估影子臂（grid_cfd——venue='exness'
	// md_klines 1D 全目录→网格带回放+价差成本模型→eval/proposal；
	// execfam 未册=影子族闸 exec_family_missing，执行零径）。
	go gridcfd.NewRunnerVenue(pool, cfg, "exness", "grid_cfd", "网格评估-cfd").AttachAlerter(alerter).Run(ctx, errc)
	// 工单O-41394 OSS 三族骨架评估臂（径乙——candidate 态三族有名无实
	// fin_opp_eval 全 0 行 breed_stall 误火；逐族 Runner 仿 dirmom/
	// gridcfd 臂形影子产出零执行零提案，判据=fin_0243/0278 机读 fail-closed）。
	go ossfam.NewFundingRunner(pool, cfg).AttachAlerter(alerter).Run(ctx, errc)
	go ossfam.NewDislocRunner(pool, cfg).AttachAlerter(alerter).Run(ctx, errc)
	go ossfam.NewXsecRunner(pool, cfg).AttachAlerter(alerter).Run(ctx, errc)
	// O-49322 假想卡筛查臂（parked/proposed 族枚举→hypcard:* unevaluable 筛行——零行才是病）。
	go ossfam.NewHypSweepRunner(pool, cfg).AttachAlerter(alerter).Run(ctx, errc)
	// 工单#25750 regime→结构映射器（有界钦定形——md_klines 1D 全宇宙
	// 五态分类→人维护映射表→族覆盖缺口→族提案升件；影子产出零执行，
	// 映射表外族永不提案 fail-closed；ops_event 写径挂 fin 池）。
	go regime.NewRunner(pool, cfg).AttachAlerter(alerter).AttachEscPool(finPool).Run(ctx, errc)
	// 工单O-33393 模板禁前提复核拍（独立提案面——眼死了探照灯也得亮：
	// enabled=f∧ban_premise 行周期重核，前提证伪升件复审非自动解禁）。
	go banrecheck.NewRunner(pool, cfg).AttachEscPool(finPool).
		AttachCheck(banrecheckCheckFor(okcli, cfg, rej)).AttachAlerter(alerter).Run(ctx, errc)
	// 工单#25563 MT5 影子评估臂（venue='exness' 全目录→同 z 分判据——O-39440① venue 改名；
	// execfam 未册=判词全落 exec_family_missing，影域评分先行执行零径）。
	go dirmom.NewRunnerVenue(pool, cfg, "exness", "%", "mt5_dir_mom", "MT5方向评估").
		AttachAlerter(alerter).Run(ctx, errc)
	// 工单O-41376 XM 上桌二期评估宇宙注册（venue 参数化构造器设计预留位
	// 落地——xmglobal 桥腿供数后 klines 空态容忍：scan 对空宇宙零卡零炸；
	// fin_opp_eval 卡片键 template+inst_id，XM 符方言天然错开 exness
	// （GOLD24-7# vs XAUUSDm）零碰撞；seat 名唯一防 roster.Register 撞名）。
	go dirmom.NewRunnerVenue(pool, cfg, "xmglobal", "%", "mt5_dir_mom", "MT5方向评估-xm").
		AttachAlerter(alerter).Run(ctx, errc)
	go gridcfd.NewRunnerVenue(pool, cfg, "xmglobal", "grid_cfd", "网格评估-cfd-xm").
		AttachAlerter(alerter).Run(ctx, errc)
	// T-0379 MT5 族 broker 接入标准径臂（凭据发现→探测→映射闸→paper 态——
	// md=候选正本池/fin=凭据+ops_event+请求盒正本池；凭据域只读）。
	// AttachUniverse=okx.symbols=['*'] 通配展开缝（uniCat 同供给件——字面
	// '*' 当 base 找配对=结构性永零实证病灶）。
	go onboard.New(pool, finPool, cfg).AttachUniverse(uniCat.Symbols).Run(ctx, errc)
	// O-41375 venue 上岗普查臂（fin_venue_candidate 状态机驱动五步检查表
	// 全读面——证据机写+承接面判词升件；md=候选正本/fin=roster+凭据+
	// ops_event 正本+OpenSession 会话面；venue-agnostic 零写单）。
	go survey.New(pool, finPool, cfg).Run(ctx, errc)
	// T-0310 regime 分析席臂+ctx 采集臂（mql5/OI/FRED/COT/news 公开面——
	// analyst=LLM 判词缝缺守位；ctx=四源采集事实行）。
	go analyst.NewRunner(pool, cfg).AttachAlerter(alerter).Run(ctx, errc)
	// T-0311 返修⑤：FRED 键每拍自取（AttachFredFn——boot 一次性读瞬败=
	// 整源哑到重启的实击坑；Secret 按次直读钦定口径本尊）。
	// T-0429：断供探针升件写径挂 fin 池（ops_event 驻 fin 域——md 池无
	// ops_event 面；FIN_PG_DSN role=review_rw 持 ops_event INSERT 实证）。
	go ctxcoll.NewRunner(pool).AttachFredFn(func(c context.Context) (string, error) {
		k, err := finCfg.Secret(c, "fred_api_key")
		return string(k), err
	}).AttachEscPool(finPool).Run(ctx, errc)
	// 研究员席静默看门（T-0121：短会话岗无臂拍——DB 双源锚 14 天窗，core 代守）
	sw := researcher.NewSilentWatch(pool)
	sw.AttachAlerter(alerter)
	go sw.Run(ctx)
	// T-0165：backend_xmin 哨兵留 SG（守 PG 非守臂——票面钉死未迁）。
}

// hypoSignalReader 信号读闸出口（T-0140 接线件——sigdist.SurfaceSignals
// 语义映射+Fresh 闸，投影 hypothesis.Sig 窄形：包间类型隔离）。
func hypoSignalReader(pool *pgxpool.Pool) hypothesis.SignalReader {
	adapter := sigdist.SurfaceAdapter(pool)
	return func(ctx context.Context, venue, surface string) ([]hypothesis.Sig, bool, error) {
		ss, ok, err := adapter(ctx, venue, surface)
		if err != nil || !ok {
			return nil, ok, err
		}
		out := make([]hypothesis.Sig, 0, len(ss))
		for _, x := range ss {
			out = append(out, hypothesis.Sig{Kind: x.Kind, Key: x.Key, Val: x.Val, Meta: x.Meta})
		}
		return out, true, nil
	}
}

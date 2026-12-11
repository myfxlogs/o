package ledger

import (
	"context"
	"fmt"
	"log"
	"o/internal/platform/events"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/notify"
	"o/internal/platform/rejects"
	"o/internal/platform/roster"
)

// Runner 司账+核账双岗（结算闭环+对账环——账本只消费事实行不触发钱动作）。
type Runner struct {
	al *notify.Alerter
	// mtm 对账净值偏移读件（T-0076 合约盯市增量+T-0087 现货全值并轨——venue
	// 权益含现货资产市值随价动，ledger 侧现货腿加全值、合约腿加增量使 NAV 同
	// 口径；缺件=0 不判 fail-closed 让位）。
	mtm func(ctx context.Context) (map[[2]string]float64, error)
	// bal venue 侧余额现读件（T-0048：对账=检查时点 balances+savings 直连——
	// (venue,ccy)→equity 实读聚合；nil=对账件缺席跳过不炸）。
	// O-36964：同读面附分量集（VenueParts——人话段「App实存分量相加」
	// 原料，零扩 API 面；nil/缺键=分量读面缺白话段降级不虚构）。
	bal func(ctx context.Context) (map[[2]string]float64, VenueParts, error)
	// okxVerify okx 交易户 REST 余额兜底取证件（O-97743——WS 部分推送
	// 帧缺席币种=证据不足非真零；ccy→cashBal+stgyEq 原生量；
	// nil=不兜底照旧判）。
	okxVerify func(ctx context.Context) (map[string]float64, error)
	// earnings savings 累计收益读件（T-0055 利息入账源）。
	earnings func(ctx context.Context) (map[string]float64, error)
	pool     *pgxpool.Pool
	cfg      *config.Client
	rej      *rejects.Door
	// settleGrace/settleCap 结算延迟窗/兜底时帽（O-53410——SQL interval
	// 字面量；缺省 settleGraceDef/settleCapDef，simdrill 同拍即结置 0）。
	settleGrace string
	settleCap   string
	// mirrorSig 守恒闸拒/在途抑制日志节流面（O-53707 R4 spec⑤——
	// 键=kind|gkey|acct 值=符号|金额带签名；同形态静默，状态变更落行，
	// 消解键拍尾清扫）。
	mirrorSig map[string]string
	// reconSweepAt/IvlD 手动操作归因环节流面（O-70340——scan 事件
	// 驱动拍内自持拍距，零值 IvlD=缺省 manualReconIvl）。
	reconSweepAt   time.Time
	reconSweepIvlD time.Duration
}

// WithAlerter 挂告警器（nil=静默降级）。
func (r *Runner) WithAlerter(a *notify.Alerter) *Runner { r.al = a; return r }

// WithEarnEarnings 挂 savings 累计收益读件（T-0055——cmd 注入 ccy→earnings 累计值；
// Earn 利息 bills 无此面实证，唯 savings/balance.earnings 字段为真源）。
func (r *Runner) WithEarnEarnings(fn func(ctx context.Context) (map[string]float64, error)) *Runner {
	r.earnings = fn
	return r
}

// WithBalances 挂 venue 侧余额现读件（cmd 装配层接线——对账检查时点直读；
// 第二返参=同读面分量集 O-36964 人话段原料，可返 nil）。
func (r *Runner) WithBalances(fn func(ctx context.Context) (map[[2]string]float64, VenueParts, error)) *Runner {
	r.bal = fn
	return r
}

// WithOKXBalanceVerify 挂 okx 交易户 REST 余额兜底取证件（O-97743——
// cmd 装配层接 /account/balance 现读；对账面账户域键缺席+台账有量
// 时补证，nil=关）。
func (r *Runner) WithOKXBalanceVerify(fn func(ctx context.Context) (map[string]float64, error)) *Runner {
	r.okxVerify = fn
	return r
}

// WithMTM 挂持仓盯市偏移读件（T-0076——venue×ccy 偏移额；无持仓=空 map）。
func (r *Runner) WithMTM(fn func(ctx context.Context) (map[[2]string]float64, error)) *Runner {
	r.mtm = fn
	return r
}

func NewRunner(pool *pgxpool.Pool, cfg *config.Client) *Runner {
	return &Runner{pool: pool, cfg: cfg,
		rej: rejects.New("ledger", "diff_alert", "diff_noise_floor", "diff_same_value", "missing_param", "bal_missing", "write_err",
			"recon_probe_failed", "postmortem_anomaly", "diag_task_err",
			"transit_suppressed", "transit_uncovered", "fee_dust", "diff_inflight"),
		settleGrace: settleGraceDef, settleCap: settleCapDef,
		reconSweepIvlD: manualReconIvl}
}

// WithSettleGrace 结算延迟窗覆写（O-53410——simdrill 腿同拍簿齐无须
// 等 venue 滞后域，置 0=即结；产线 Run 缺省 90s 不变）。d≤0 视 0。
func (r *Runner) WithSettleGrace(d time.Duration) *Runner {
	if d < 0 {
		d = 0
	}
	r.settleGrace = fmt.Sprintf("%d seconds", int64(d.Seconds()))
	return r
}

// ScanOnce 一拍账务的外部驱动缝（T-0426 执行径演习——simdrill 跨包驱动
// 同一结算拍跑产线 settle/对账径；产线路径 Run/ListenLoop 不变）。
func (r *Runner) ScanOnce(ctx context.Context) error { return r.scan(ctx) }

func (r *Runner) Run(ctx context.Context, errc chan<- error) {
	for _, e := range [][3]string{{"司账", "ledger", "入账+结算岗"}, {"核账", "ledger", "对账环岗"}} {
		if err := roster.Register(ctx, r.pool, e[0], e[1], e[2], nil); err != nil {
			errc <- fmt.Errorf("%s register: %w", e[0], err)
			return
		}
		go roster.BeatLoop(ctx, r.pool, e[0], 30*time.Second, errc)
	}
	// 事件化（T-0048：周期环拆——cashflow 写+venue 余额帧+仓行变驱动）。
	events.ListenLoop(ctx, r.pool, "ledger",
		[]string{"ev_cashflow", "ev_account", "ev_position"}, r.scan)
}

func (r *Runner) tol(ctx context.Context) (float64, error) {
	return r.cfg.GetFloat("ledger.recon_tol_usd")
}

// inflightActive 执行/划转在途窗探测（reconcile 判差前置与
// rebaseDecree 重锚前置同源——30s 内活动=不判不锚,容差不降）。
func (r *Runner) inflightActive(ctx context.Context) (bool, error) {
	var inflight bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS(
		SELECT 1 FROM fin_order_leg WHERE ts > now()-interval '30 seconds'
		UNION SELECT 1 FROM fin_execution WHERE created_at > now()-interval '30 seconds'
		UNION SELECT 1 FROM fin_cashflow WHERE kind IN ('earn_in','earn_out')
			AND ts > now()-interval '30 seconds'
		UNION SELECT 1 FROM fin_risk_decision WHERE reason='transfer'
			AND ts > now()-interval '30 seconds')`).Scan(&inflight)
	return inflight, err
}

// scan 一拍：①closed 仓结算落位 ②业主令重锚（armed 一次性——O-33206,
// 败不挡对账径）③对账环（快照 vs 净额，差即计门）④日切快照。
func (r *Runner) scan(ctx context.Context) error {
	if err := r.settle(ctx); err != nil {
		return err
	}
	r.rebaseDecree(ctx)
	rErr := r.reconcile(ctx)
	// O-70340：外部手动操作归因环独立于对账成败——venue 读败期
	// bills/仓位证据仍可消化存量对账升件（自带拍距节流）。
	r.manualReconSweepLogged(ctx)
	if rErr != nil {
		return rErr
	}
	return r.daySnapshot(ctx)
}

// reconcile 快照 equity vs 账本净额（venue×ccy 配对；容差热启，差即 diff_alert 计门——
// 快照陈>5min 不判〔okx-private-ws 契约：静户零事件≠WS 死，陈=fail-closed 不单边判〕）。
func (r *Runner) reconcile(ctx context.Context) error {
	tol, err := r.tol(ctx)
	if err != nil {
		r.rej.Inc("missing_param")
		return err
	}
	// O-37868：迟簿双计自愈先于一切判定——armed 键迟到账补负腿，
	// 纯账本内修正不依赖 venue 现读/在途窗（inflight 期照跑不误判）。
	if err := r.compensateLateBaselineBooks(ctx); err != nil {
		r.rej.Inc("write_err")
		log.Printf("WARN [ledger] 迟簿补偿腿写败——本轮对账让位: %v", err)
		return nil
	}
	// T-0048 根修：venue 侧=检查时点 balances+savings 现读聚合（快照行出局——
	// 判定面只读现读；读件缺席=对账面让位不炸——司账/结算径仍事件驱动）。
	if r.bal == nil {
		r.rej.Inc("bal_missing")
		log.Printf("WARN [ledger] 对账 venue 现读件未挂接——对账缺岗可见（fail-closed 让位）")
		return nil
	}
	// T-0062 根修③+T-0087 扩面：在途换形/划转窗 debounce——30s 内有执行活动
	// （leg/execution）或划转活动=本轮跳过不判，容差不降。划转触发面两件：
	// fin_cashflow earn_in/earn_out 行（票面钦定）+fin_risk_decision transfer 行
	// （T-0060 停写 earn 行后划转的唯一实况留痕，afterMove 每动必落）。
	// 列名勘误：fin_order_leg 时间列=ts、fin_execution=created_at（0009 schema）
	// ——旧式 created_at/opened_at 恒报错被吞，debounce 自立起未生效过（T-0087 实证）。
	inflight, err := r.inflightActive(ctx)
	if err != nil {
		r.rej.Inc("recon_probe_failed")
		log.Printf("WARN [ledger] 在途窗探测败——本轮对账让位不判: %v", err)
		return nil
	}
	if inflight {
		log.Printf("[ledger] 对账跳过——执行/划转在途窗（30s 内活动，不判不警）")
		return nil
	}
	// T-0055：Earn 利息先入账再对拍（savings amt 已含应计利息——不入账=账本
	// 系统性偏低且逐日走阔；事件化高水位幂等）。
	r.postInterest(ctx)
	ven, vparts, err := r.bal(ctx)
	if err != nil {
		r.rej.Inc("write_err")
		return fmt.Errorf("venue 现读: %w", err)
	}
	// T-0100 ①③+T-0101+O-39440：对拍白名单=ReconSets 三件一次出（账户域
	// 白名单+停泊/dcd/原生币台账量）；非本位键 ledger 侧按币量建键——
	// venue=币数同径比对，单位错配爆雷根除。台账有量账户无行=补零强制
	// 比对（漏报根修）。对拍面=账户粒度：遍历 fin_account active 行，
	// 读面缺席账户（cred_gap 已升）不判不警不造 0。
	wl, parked, dcdBase, nativeBase, err := ReconSets(ctx, r.pool)
	if err != nil {
		r.rej.Inc("write_err")
		return err
	}
	// 基线武装径仍 venue 粒度（native_baseline intent 域键=venue+ccy
	// 原样——账户归属由 compAccount 规则在净额装配时归位）。
	venV, wlV := foldAcctKeys(ven, wl)
	if err := r.armNativeBaselines(ctx, venV, wlV, parked, dcdBase, nativeBase); err != nil {
		r.rej.Inc("write_err")
		return err
	}
	return r.reconAccounts(ctx, ven, vparts, wl, parked, dcdBase, nativeBase, tol)
}

// daySnapshot 日切（venue×ccy 净额行——NAV=venue 总权益口径 T-0060 钉死；
// earn_in/earn_out 内部划转显式排除=过滤非删；venue='sim' 夹具域同拒）。
func (r *Runner) daySnapshot(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO fin_ledger_snapshot(venue,ccy,net_usd,snap_date)
		SELECT venue,ccy,sum(amount),CURRENT_DATE FROM fin_cashflow
		WHERE kind NOT IN ('earn_in','earn_out') AND venue<>'sim' GROUP BY venue,ccy
		ON CONFLICT(venue,ccy,snap_date) DO UPDATE SET net_usd=EXCLUDED.net_usd,ts=now()`)
	return err
}

// postInterest Earn 利息事件化入账：earnings 累计值 vs 最近 earn_interest 事件行
// 高水位，delta≥0.005 → 落事件行（append-only 真源）+interest cashflow 行
// （source=事件行——禁推断记账）。首拍=播种事件行零入账（历史累计归基线校准面）。
func (r *Runner) postInterest(ctx context.Context) {
	if r.earnings == nil {
		return
	}
	ens, err := r.earnings(ctx)
	if err != nil {
		r.rej.Inc("bal_missing")
		return
	}
	for ccy, cur := range ens {
		if ccy != "USDT" && ccy != "USD" {
			continue
		}
		var last *float64
		_ = r.pool.QueryRow(ctx, `SELECT (data->>'earnings')::numeric FROM md_account_events
			WHERE venue='okx' AND channel='earn_interest' AND ccy=$1 ORDER BY ts DESC LIMIT 1`, ccy).Scan(&last)
		// O-46776 复位检测：venue earnings 累计字段单调不减——cur<last 只可能
		// 是 venue 归零重累（大赎兑付应计入资金户=transfer 守恒腿非新收入，
		// 已 accrue 息此前逐拍已簿，复位非损失）。旧径 cur-last<0.005 恒
		// continue 吞掉负 delta→水位钉死高位息簿记静默死（11-22 业主大赎
		// ~$10k 后 earnings 85.94→4.03 实证断流 8 天）。复位=重锚 cur 本拍
		// 不簿，次拍起 delta 自新水位正常累计。
		reset := last != nil && cur < *last
		if last != nil && !reset && cur-*last < 0.005 {
			continue // 应计不足半分不入账（逐拍对拍不放大 REST/写面）
		}
		// md_account_events 状态表化（T-0123）——source_ref=行 ts 毫秒
		//（upsert 末帧覆盖仍单调，真源定位口径同前：source_table+ts 毫秒）。
		var evID int64
		if err := r.pool.QueryRow(ctx, `INSERT INTO md_account_events(ts,venue,channel,ccy,data)
			VALUES(now(),'okx','earn_interest',$1,jsonb_build_object('earnings',$2::numeric))
			ON CONFLICT (venue,channel,ccy,inst_id) DO UPDATE SET ts=EXCLUDED.ts,
			data=EXCLUDED.data,recv_ts=now()
			RETURNING (extract(epoch from ts)*1000)::bigint`,
			ccy, cur).Scan(&evID); err != nil {
			r.rej.Inc("write_err")
			continue
		}
		if last == nil {
			continue // bootstrap 播种：高水位立起，零入账
		}
		if reset {
			log.Printf("[ledger] earn_interest 水位复位 %s %.4f→%.4f（venue earnings 归零重累=兑付应计守恒腿非新收入，本拍不簿）", ccy, *last, cur)
			continue
		}
		if delta := cur - *last; delta > 0 {
			if _, err := Post(ctx, r.pool, Entry{Kind: "interest", Venue: "okx", Ccy: ccy,
				Amount: delta, SourceRef: evID, SourceTable: "md_account_events"}); err != nil {
				r.rej.Inc("write_err")
				log.Printf("[ledger] interest 入账败: %v", err)
			}
		}
	}
}

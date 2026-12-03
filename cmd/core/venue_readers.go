package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/guard"
	"o/internal/ledger"
	"o/internal/mt5"
	"o/internal/risk"
	"o/internal/trading/okxexec"
)

// attachVenueReaders venue 现读件装配（T-0048 返修②口径钉死——快照行全域出局）：
//   - okx 权益/闲余=md_account_events 最新 account/balance_and_position 帧解
//     （details eqUsd 总权益/availBal 闲余；push-on-change——帧龄不判陈，陈度归 WS 活性件管）。
//   - okx 对账聚合=事件帧交易户 eq+REST /asset/balances(funding)+/finance/savings/balance(amt)
//     现读合 {okx,USDT}——资金/停泊户无推送面（skill 在案）；mt5=AccountSummary 现读。
//
// 凭据缺席=boot 明示 WARN 不静默缺岗；各闭包判 nil 不 panic。
func attachVenueReaders(riskGate *risk.Gate, wd *guard.Warden, ledgerR *ledger.Runner,
	pool *pgxpool.Pool, okcli *okxexec.Client,
	openMt5For func(venue string) func(context.Context) (*mt5.Client, error)) {
	vg := newVenueFailGate(pool) // T-0352 venue 读败连败升件闸（观测面——不改读径）
	// frameVals 事件帧现读（okx 交易户同源读，REST 非判据源——帧龄不判陈）。
	frameVals := func(ctx context.Context) (eq, avail float64, err error) {
		if pool == nil {
			return 0, 0, fmt.Errorf("pool 缺")
		}
		// account 帧=details[] per-ccy（eqUsd/availBal）；balance_and_position 帧=顶字段。
		var ch string
		var data json.RawMessage
		err = pool.QueryRow(ctx, `SELECT channel,data FROM md_account_events
			WHERE channel IN ('account','balance_and_position') ORDER BY ts DESC LIMIT 1`).Scan(&ch, &data)
		if err != nil {
			return 0, 0, err
		}
		if ch == "account" {
			var top struct {
				Details []struct {
					EqUsd    string `json:"eqUsd"`
					AvailBal string `json:"availBal"`
					Ccy      string `json:"ccy"`
				} `json:"details"`
			}
			if jerr := json.Unmarshal(data, &top); jerr == nil && len(top.Details) > 0 {
				for _, d := range top.Details {
					eq += parseNum(d.EqUsd) // 全币行求和=交易户总 USD 权益（持仓含现货值）
					if d.Ccy == "USDT" {
						avail = parseNum(d.AvailBal)
					}
				}
				return eq, avail, nil
			}
		}
		var top2 struct {
			EqUsd    string `json:"eqUsd"`
			AvailBal string `json:"availBal"`
			Details  []struct {
				EqUsd    string `json:"eqUsd"`
				AvailBal string `json:"availBal"`
				Ccy      string `json:"ccy"`
			} `json:"details"`
		}
		_ = json.Unmarshal(data, &top2)
		if len(top2.Details) > 0 {
			for _, d := range top2.Details {
				eq += parseNum(d.EqUsd) // 全币行求和=总 USD 权益
				if d.Ccy == "USDT" {
					avail = parseNum(d.AvailBal)
				}
			}
			return eq, avail, nil
		}
		return parseNum(top2.EqUsd), parseNum(top2.AvailBal), nil
	}
	// tradingVals 帧先 REST 兜底读件（T-0058 根修+T-0071 全币求和——帧败/
	// eq=0→/account/balance 兜底；兜底再败=err 上抛 fail-closed 禁部分聚合）。
	tradingValsRaw := func(ctx context.Context) (eq, avail float64, err error) {
		if eq, avail, err = frameVals(ctx); err == nil && eq != 0 {
			return eq, avail, nil
		}
		raw, rerr := okcli.Get(ctx, "/api/v5/account/balance")
		if rerr != nil {
			return 0, 0, fmt.Errorf("帧缺+REST 兜底败: %w", rerr)
		}
		var rows []struct {
			Details []struct {
				Ccy      string `json:"ccy"`
				EqUsd    string `json:"eqUsd"`
				AvailBal string `json:"availBal"`
			} `json:"details"`
		}
		if uerr := json.Unmarshal(raw, &rows); uerr != nil || len(rows) == 0 {
			return 0, 0, fmt.Errorf("balance parse: %v", uerr)
		}
		for _, d := range rows[0].Details {
			eq += parseNum(d.EqUsd) // 全币行求和=总 USD 权益（REST 兜底同口径）
			if d.Ccy == "USDT" {
				avail = parseNum(d.AvailBal)
			}
		}
		if eq == 0 {
			return 0, 0, fmt.Errorf("details 缺席")
		}
		return eq, avail, nil
	}
	// T-0352 闸接线：okx 权益读面（risk 硬线+wd 守卫共享源——venue 级跨面计数）。
	tradingVals := func(ctx context.Context) (float64, float64, error) {
		eq, avail, err := tradingValsRaw(ctx)
		if err != nil {
			vg.fail(ctx, "okx", err)
		} else {
			vg.ok("okx")
		}
		return eq, avail, err
	}
	if okcli == nil {
		log.Printf("WARN: venue 现读件未挂接（okx 凭据缺席）——risk equity/dd 硬线/对账 fail-closed 让位")
		return
	}
	// okx 权益=帧先 REST 兜底现读（T-0058：帧龄不判陈但帧缺必兜底）。
	// 升件#9802④：okxEq 三分量单闭包两挂点共享——dd 硬线（AttachEquity）与
	// riskGate 集中度闸同口径同闭包（T-0264 钦定/KB equity-caliber-multi-
	// consumer-drift 判例：交易户单口径挂 dd=停泊态假回撤/假死基线误杀面）。
	okxEq := func(ctx context.Context) (float64, error) {
		// T-0050 停泊态口径：venue 权益=交易户+funding 户+Earn 停泊（D-0006
		// 资本可及面——闲资默认停 Earn，只读交易户 eq=停泊态下集中度闸永拒）。
		// T-0058 根修：三分量任一读败=err 上抛 fail-closed（静默跳腿=假差病灶）。
		// T-0100：usd=true 非本位停泊币按估值入权益求和（币量≠USD 禁混）。
		eq, _, err := tradingVals(ctx)
		if err != nil {
			return 0, err
		}
		fs := map[[2]string]float64{}
		if err := fundSaveBalances(ctx, pool, okcli, fs, true, nil); err != nil {
			vg.fail(ctx, "okx", err) // T-0352：风控权益面 funding/savings/dcd 读败入闸（与对账面同源计数）
			return 0, err
		}
		vg.ok("okx")
		for _, v := range fs {
			eq += v
		}
		return eq, nil
	}
	// 升件#52098 根修：cfd 户 equity 派件名册驱动——原闭包硬编码 exness 支
	// （exness 已 disabled=死支空挂）而名册唯一 active+execute 户 xmglobal
	// 无支路,产线 mt5_dir_mom 毕业开仓 intent 入闸恒 deny equity_missing
	// 死径。76be5a50f「venue→account 硬编码全撤」同口径:IsCfdProtoVenue
	// 名册判定后逐 venue 路由 mt5SummaryOnce——名册轮换（户增退）派件
	// 结构自闭,不再有幸存硬编码面。
	riskGate.WithEquity(func(ctx context.Context, venue string) (float64, error) {
		if venue == "okx" {
			return okxEq(ctx)
		}
		if mt5.IsCfdProtoVenue(ctx, pool, venue) {
			if openMt5For == nil {
				return 0, fmt.Errorf("mt5 权益件缺席") // 件缺席≠读败——boot WARN 显缺径，不入闸
			}
			a, err := mt5SummaryOnce(ctx, pool, nil, venue, openMt5For(venue))
			if err != nil {
				vg.fail(ctx, venue, err) // T-0352：风控权益面读败入闸
				return 0, err
			}
			vg.ok(venue)
			return a.Equity, nil
		}
		return 0, fmt.Errorf("venue 无权益件: %s", venue)
	})
	wd.AttachEquity(okxEq)
	// T-0055：savings 累计收益读件（利息事件化入账源——earnings 字段真源）。
	ledgerR.WithEarnEarnings(func(ctx context.Context) (map[string]float64, error) {
		out := map[string]float64{}
		if okcli == nil {
			return out, fmt.Errorf("earnings 件缺席（凭据缺）")
		}
		sav, err := okcli.SavingsBalance(ctx)
		if err != nil {
			return nil, err
		}
		var rows []struct {
			Ccy      string `json:"ccy"`
			Earnings string `json:"earnings"`
		}
		if json.Unmarshal(sav, &rows) != nil {
			return nil, fmt.Errorf("savings parse")
		}
		for _, r2 := range rows {
			out[r2.Ccy] = okxexec.ParseF(r2.Earnings)
		}
		return out, nil
	})
	// 对账聚合=帧 eq+REST funding+savings（无推送户）+mt5 AccountSummary。
	// T-0058 根修：三分量任一读败=整读 err（对账轮跳过非假差——
	// 「读件缺席跳过本轮」与「真差超限」两文本分径）。
	// T-0095 v2：交易户贡献=基金口径过滤求和（USDT∪open 腿基币行 eqUsd——
	// 不按全账户取，账外尘口径内天然排除），白名单 FundCcy 同源。
	ledgerR.WithMTM(mtmReader(pool)) // 现货量镜像（T-0076 upl 径工单#58664 退役——现金基对拍）
	// O-36422：dcd_mtm_drift resolver 退役（custody 纯币量裁示）——
	// WithDcdOrders 读件缝随 resolver 三件套摘除。
	ledgerR.WithBalances(func(ctx context.Context) (map[[2]string]float64, ledger.VenueParts, error) {
		out := map[[2]string]float64{}
		parts := ledger.VenueParts{}
		// O-34287 验收②：交易户逐币原生量径——details[].cashBal+stgyEq
		// 逐 ccy 并入（eqUsd=USD 估值字段禁入簿记对拍径；BTC/ETH 持仓不再折 USDT）。
		nat, err := tradingFundMap(ctx, pool, okcli)
		if err != nil {
			vg.fail(ctx, "okx", err) // T-0352：对账面读败入闸（生产病灶拍——5s 连败刷日志零升件）
			return nil, nil, fmt.Errorf("trading 读败: %w", err)
		}
		vg.ok("okx")
		for ccy, v := range nat {
			out[[2]string{"okx:trading", ccy}] += v // O-39440：账户域键（/account/balance→trading 子户）
			if v != 0 {
				k := [2]string{"okx:trading", ccy}
				parts[k] = append(parts[k], ledger.BalPart{Name: "trading", Amount: v})
			}
		}
		// T-0100 ③：对拍径 usd=false 原币量入键——ledger 侧非本位键按币量
		// 建键（ParkedAmt 台账），venue/ledger 单位同径不错配。
		// O-36964：同读面分量集——funding/earn/dcd 三源 emit 分账（人话段原料）。
		if err := fundSaveBalances(ctx, pool, okcli, out, false, parts); err != nil {
			vg.fail(ctx, "okx", err)
			return nil, nil, err
		}
		vg.ok("okx")
		// O-39440：mt5 逐户实读——fin_account active main 行逐户开会话
		// （roster venue token 按 login 解；凭据缺席/会话败=cred_gap 升件
		// 不猜数不造 0，该账户缺席对拍面自然跳过）。
		for _, ra := range mt5RosterAccounts(ctx, pool) {
			if openMt5For == nil {
				credGapEsc(ctx, pool, ra.accountID, "mt5 实读件缺席")
				continue
			}
			a, cerr := mt5SummaryOnce(ctx, pool, nil, ra.tok, openMt5For(ra.tok))
			if cerr != nil {
				credGapEsc(ctx, pool, ra.accountID, fmt.Sprintf("mt5 会话读败: %v", cerr))
				continue
			}
			// 工单#54944 现基一致化根修：对拍 venue 侧取 Balance 非 Equity——
			// MT5 balance 现金基（平仓才动，浮盈不现）与 cashflow 簿记同基
			// （realized 径 OrderHistory deal 行入账）；原取 Equity 含浮盈，
			// 镜像件 mtmReader 对 cfd 品种全盲（GOLD#/BTCUSD# 非 -SWAP 命名
			// 裂口）→浮盈全额成假差（实证 2026-12-02：balance=1000.0000 恰平
			// 账而 equity 含 o54600 实验仓浮盈 +8.37——$0.57 升件同构）。
			// 现金基不变量：venue=balance ⇔ 台账=cashflow+realized——浮盈
			// 两侧同不入，平仓 realized 经 deal 行守恒落账。
			out[[2]string{ra.accountID, "USD"}] = a.Balance
			parts[[2]string{ra.accountID, "USD"}] = []ledger.BalPart{{Name: "account", Amount: a.Balance}}
			// O-47356：新开户首读落 owner_in 开张立账（幂等——账户零
			// 簿记行才落一次；写败只记日志不拖垮对账读面）。
			// 工单#54944：锚量同现基化取 Balance——opening 若含浮盈，平仓
			// realized 经 deal 行入账时浮盈段双计（现金基守恒断）。
			if err := ledger.EnsureOpening(ctx, pool, ra.accountID, a.Balance); err != nil {
				log.Printf("WARN [ledger] 开张立账 %s 败: %v", ra.accountID, err)
			}
		}
		return out, parts, nil
	})
}

func parseNum(s string) float64 {
	var v float64
	_, _ = fmt.Sscanf(s, "%f", &v)
	return v
}

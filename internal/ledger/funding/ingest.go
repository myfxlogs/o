// Package funding —— venue bills→fin_cashflow.funding_settle/fee 记账件（T-0044）。
// 铁律：billId 幂等（fin_venue_bill 主键——重启/重放不双记）；触发=事件驱动
// （私流余额帧钩子，D-0008 禁轮询主径——REST 只事件后拉取+boot 补漏）；杂币不
// 入账（ccy 闭集外弃记留源行）；禁推断记账——cashflow 行 source_ref=源表行。
package funding

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/rejects"
)

// fundCcyOK 原生币形闸（O-34287——镜像 ledger.CcyOK 同形 ^[A-Z0-9]{2,20}$；
// 分层禁 funding→ledger 反向 import，双写以 DB CHECK+Post 闭集为终闸）。
var fundCcyOK = regexp.MustCompile(`^[A-Z0-9]{2,20}$`).MatchString

// Bill venue 账单行（域自有型——ledger 不反向依赖交易域，装配层适配 okxexec.Bill）。
// O-39310：ClOrdID=计价腿判别键（命中 fin_order_leg.cl_ord_id+已记 legCash
// 现金行=O 自执行单跳过防双计；不命中=venue 侧 bot/手动单落 bill 侧对称径）。
type Bill struct {
	BillID   string
	Type     string
	SubType  string
	InstID   string
	InstType string
	Ccy      string
	TsMs     int64
	BalChg   float64
	Fee      float64
	Pnl      float64
	Sz       float64
	Px       float64
	OrdID    string
	ClOrdID  string
	Raw      json.RawMessage
}

// BillSource 账单源（新→旧序单页拉取；afterBillID=分页游标——空=最新页）。
type BillSource interface {
	Bills(ctx context.Context, instType, afterBillID string) ([]Bill, error)
}

const (
	// OKX 账单子类型（官方 docs-v5 核证）：173 资金费支出/174 资金费收入。
	subFundingPay = "173"
	subFundingRcv = "174"
	// O-33362 取证定案：/account/bills subType 160-163=type=6 保证金子型
	// （/account/subtypes 权威典+真户 bills?ordId 实证——DCD 订单零行），
	// 非双币赢流水；原 subDcd* 映射系误配已摘除（保证金行落 unmapped_bill
	// 残差域如实待归因）。真 DCD 现金腿=/asset/bills(-history) type
	// 160-163（funding 户，无 ordId 键）——counted 腿由 dcdrecon 簿记
	// 环按订单枚举直写，本 ingest 面不重复入账防双计。
	// 升件#14671：册载 dust/supply/airdrop kind 子型映射（2026-11-13 实拉
	// /api/v5/account/subtypes 权威典核证）——Easy convert=残币归口面；
	// Auto Earn+ 息/质押奖/奖券=理财收益；bot airdrop/trading bonus 进出=
	// 空投奖励域（出向负号原生=收益回冲如实）。
	subEasyConvertIn  = "236" // type28 Easy convert in
	subEasyConvertOut = "237" // type28 Easy convert out
	subEarnInterest   = "381" // type1 Auto Earn+ lending interest
	subEarnStaking    = "392" // type1 Auto Earn+ staking reward
	subEarnBonus      = "429" // type1 Auto Earn+ Bonus
	subBotAirdropIn   = "372" // type12 Bot airdrop transfer in
	subBotAirdropOut  = "373" // type12 Bot airdrop transfer out
	subAirdropReclIn  = "374" // type12 Bot airdrop reclaim transfer in
	subAirdropReclOut = "375" // type12 Bot airdrop reclaim transfer out
	subTradingBonusIn = "288" // type1 Trading bonus transfer in
	subBonusReclamOut = "292" // type1 Trading bonus reclamation transfer out
	// type1 划转双腿——残差守恒排外域：内部划转现金由 withdrawal/deposit
	// 终证扫描径记账（withdraw 案行钦定「划转行禁记账」），bill 侧补记=双计。
	// O-70690 注：funding↔trading 对腿实由 /asset/bills acctTransferPair
	// 对家腿覆盖（sub11/12 raw.from/to 实证方向可推断但双源同簿=双计，
	// 排外维持）；earn↔trading 直转形 asset bills 不可见仍走镜像径。
	subTransferIn  = "11" // type1 Transfer in
	subTransferOut = "12" // type1 Transfer out
	maxPages       = 5    // 单次事件拉取上限页（100/页——常规结算拍远不及）
)

// instTypesAll 账单拉取型谱（T-0062 根修②：SWAP+SPOT 双采——现货腿成本归集）。
// T-0160 三返修②：instType 过滤域实证「ASSET」=51000 非法参——改无过滤
// 拉取面（空串=/account/bills 不带 instType 唯一捕获径）；SWAP/SPOT 分型
// 显注 record 分派面（O-33362 取证修正：dcd 现金腿不在此口——实在
// /asset/bills type 160-163，见 subDcd* 摘除注）。
var instTypesAll = []string{""}

// Ingester 记账执事。
type Ingester struct {
	pool *pgxpool.Pool
	src  BillSource
	rej  *rejects.Door
}

func NewIngester(pool *pgxpool.Pool, src BillSource) *Ingester {
	return &Ingester{pool: pool, src: src,
		rej: rejects.New("funding_ingest", "clordid_missing")}
}

// Ingest 事件后拉取：首页→逐页向旧游标推进，遇已入库 billId 即止（增量切口）。
// 返回本次新记账账单数；失败上抛由调用方记数（不炸事件主径——见 Hook 包装）。
func (i *Ingester) Ingest(ctx context.Context) (int, error) {
	inserted := 0
	for _, it := range instTypesAll {
		n, err := i.ingestType(ctx, it)
		inserted += n
		if err != nil {
			return inserted, err
		}
	}
	return inserted, nil
}

// ingestType 单 instType 增量拉取（源行幂等切面——杂币过滤在 record 内分派）。
func (i *Ingester) ingestType(ctx context.Context, it string) (int, error) {
	after := ""
	inserted := 0
	for p := 0; p < maxPages; p++ {
		bills, err := i.src.Bills(ctx, it, after)
		if err != nil {
			return inserted, err
		}
		if len(bills) == 0 {
			return inserted, nil
		}
		oldest := bills[len(bills)-1].BillID
		for _, b := range bills {
			n, err := i.record(ctx, b)
			if err != nil {
				return inserted, err
			}
			inserted += n
		}
		if len(bills) < 100 { // 尾页——更旧已无
			return inserted, nil
		}
		var exists bool
		if err := i.pool.QueryRow(ctx,
			"SELECT EXISTS(SELECT 1 FROM fin_venue_bill WHERE bill_id=$1)", oldest,
		).Scan(&exists); err != nil || exists {
			return inserted, err
		}
		after = oldest
	}
	return inserted, nil
}

// record 单账单落源表（幂等切面：ON CONFLICT 零行=已记过，cashflow 不再写）
// →按子类型分派 funding_settle/fee 入账。
func (i *Ingester) record(ctx context.Context, b Bill) (int, error) {
	occurred := time.UnixMilli(b.TsMs).UTC()
	var srcID int64
	err := i.pool.QueryRow(ctx, `INSERT INTO fin_venue_bill
		(bill_id,ts,inst_id,inst_type,ccy,type,sub_type,bal_chg,fee,pnl,sz,px,raw)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		ON CONFLICT (bill_id) DO NOTHING RETURNING id`,
		b.BillID, occurred, b.InstID, b.InstType, b.Ccy, b.Type, b.SubType,
		b.BalChg, b.Fee, b.Pnl, b.Sz, b.Px, rawOrEmpty(b.Raw)).Scan(&srcID)
	if errors.Is(err, pgx.ErrNoRows) {
		// O-70850：幂等键已占≠已投影——黑洞伤重放径（审计#85597）：
		// 源行在册查子行，缺=事务重投影补写，有=真已记零写。
		return i.replayBill(ctx, b, occurred)
	}
	if err != nil {
		return 0, err // 上抛（写败≠已记过）
	}
	return i.projectBillTx(ctx, b, srcID, occurred, false)
}

// projectBill 账单→cashflow 投影分派（record 落源行后段抽出——O-70820
// 对账核销环重投影复用同一分派律：黑洞伤=源行已落 cashflow 未写，
// 重投影走同一函数保证口径零漂移）。ccy 闭集外弃记留源行语义不变。
func (i *Ingester) projectBill(ctx context.Context, q qer, b Bill, srcID int64, occurred time.Time) (int, error) {
	ccy := b.Ccy
	if ccy == "" {
		ccy = "USDT"
	}
	if !fundCcyOK(ccy) {
		return 0, nil
	}
	native := ccy != "USDT" && ccy != "USD" // 原生币域（非 USDT/USD 结算币）
	switch b.SubType {
	case subFundingPay, subFundingRcv:
		amt := b.BalChg
		if amt == 0 {
			amt = b.Pnl // 个性口径兜底：资金费行 balChg 空→pnl 查询总额口径（官方口径注）
		}
		return 1, i.post(ctx, q, "funding_settle", amt, b, ccy, srcID, occurred)
	case subEasyConvertIn:
		return 1, i.post(ctx, q, "dust_in", b.BalChg, b, ccy, srcID, occurred)
	case subEasyConvertOut:
		return 1, i.post(ctx, q, "dust_out", b.BalChg, b, ccy, srcID, occurred)
	case subEarnInterest, subEarnStaking, subEarnBonus:
		return 1, i.post(ctx, q, "supply_income", b.BalChg, b, ccy, srcID, occurred)
	case subBotAirdropIn, subBotAirdropOut, subAirdropReclIn, subAirdropReclOut,
		subTradingBonusIn, subBonusReclamOut:
		return 1, i.post(ctx, q, "airdrop", b.BalChg, b, ccy, srcID, occurred)
	default:
		// O-34287：SPOT/MARGIN 原生币腿=type2 成交双腿之基币侧——OKX 每币
		// 独立 bill 行（subType 1=credit/2=debit），balChg=sz+fee 净额
		// 实测定案；对称两腿各记各币。O-39310：计价币腿（USDT/USD）改走
		// spotQuote clOrdId 判别径——O 自执行单 legCash 已记跳过防双计，
		// venue 侧 bot/手动单落 bill 侧对称入账（原「quote 侧仍归 legCash
		// 径」假设只对 O 自执行单成立=守恒破口根修）。
		spotLike := b.InstType == "SPOT" || b.InstType == "MARGIN"
		if spotLike && (b.SubType == "1" || b.SubType == "2") {
			if native {
				return i.spotNative(ctx, q, b, ccy, srcID, occurred)
			}
			return i.spotQuote(ctx, q, b, ccy, srcID, occurred)
		}
		n := 0
		covered := 0.0
		if b.Fee != 0 && !spotLike { // 交易费/返佣（衍生品开平仓 taker 费入 fee kind）
			if err := i.post(ctx, q, "fee", b.Fee, b, ccy, srcID, occurred); err != nil {
				return n, err
			}
			covered += b.Fee
			n++
		}
		// 升件#10063①：合约域 trade bill 现金守恒——balChg=PnL+fee，
		// fee 单独入账后 Pnl 分量亦须落 cashflow（止 fin_venue_bill=
		// 每平一仓漏记实现盈亏→对账 phantom diff 源；trade_pnl 有册
		// 无产者即此洞）。SPOT/MARGIN 现货腿走 legCash 毛额对称径，
		// bill 补记=双计——本支只钉衍生品型谱。
		if b.Pnl != 0 && (b.InstType == "SWAP" || b.InstType == "FUTURES" || b.InstType == "OPTION") {
			if err := i.post(ctx, q, "trade_pnl", b.Pnl, b, ccy, srcID, occurred); err != nil {
				return n, err
			}
			covered += b.Pnl
			n++
		}
		// 升件#14671：现金守恒兜底——未映射子型 balChg 未被 fee/pnl 分量
		// 覆盖部分落 unmapped_bill（adjustment 待归因；静默零覆盖=对账
		// phantom diff 源）。衍生品行 covered=balChg 零残差不产行；
		// 划转双腿排外——funding↔trading 对腿由 /asset/bills
		// acctTransferPair 对家腿覆盖（O-70690），勿双源同簿。
		// O-100003 增补①：!spotLike 闸拆除——SPOT/MARGIN 域 subType∉{1,2}
		// 的 bill（type27 convert sub318/319 实证首案）曾落入静默黑洞：
		// spotLike 早退只收 1/2 子型，其余子型到本行被 !spotLike 整体
		// 阻断=永久投影缺席（kids=0 实证）。能走到本行的 spotLike 行
		// 必然 subType∉{1,2}（上方已早退），放行=unmapped_bill 待归因
		// 记账非静默丢账；type1 sub11/12 划转排外维持（对家腿在
		// /asset/bills acctTransferPair 双边已簿——单侧抑制正确，
		// O-100003 增补① type1 定谳）。
		if rem := b.BalChg - covered; b.SubType != subTransferIn && b.SubType != subTransferOut &&
			(rem > 1e-9 || rem < -1e-9) {
			if err := i.post(ctx, q, "unmapped_bill", rem, b, ccy, srcID, occurred); err != nil {
				return n, err
			}
			n++
		}
		return n, nil
	}
}

// post 入账（kind/闭集校验在 ledger.Post——此处只装配）。position_ref=按
// inst_id+时窗归仓（开仓≤结算时<平仓；无归仓=NULL 记账不丢）；O-34287：
// 原生币腿 position_ref=NULL——仓结算求和域=USDT/USD 报价币，基币量混入
// 会产单位错配（BTC 数加 USDT 数=假盈亏）。
func (i *Ingester) post(ctx context.Context, q qer, kind string, amt float64, b Bill, ccy string, srcID int64, occurred time.Time) error {
	var posRef *int64
	if ccy == "USDT" || ccy == "USD" {
		var pid int64
		err := q.QueryRow(ctx, `SELECT id FROM fin_position
			WHERE inst_id=$1 AND opened_at<=$2 AND (state<>'closed' OR closed_at>=$2)
			ORDER BY id DESC LIMIT 1`, b.InstID, occurred).Scan(&pid)
		if err == nil {
			posRef = &pid
		} // 归仓失败=无匹配仓（独立户流水等）——不拦入账
	}
	_, err := q.Exec(ctx, `INSERT INTO fin_cashflow
		(kind,venue,ccy,amount,position_ref,source_ref,source_table,occurred_at)
		VALUES($1,'okx',$2,$3,$4,$5,'fin_venue_bill',$6)`,
		kind, ccy, amt, posRef, srcID, occurred)
	return err
}

// Hook 事件驱动包装（私流余额帧触发）：失败=warn 记数不炸事件主径。
func (i *Ingester) Hook() func(context.Context) {
	return func(ctx context.Context) {
		if _, err := i.Ingest(ctx); err != nil {
			log.Printf("[funding] bills 记账拉取败（下帧重试）: %v", err)
		}
	}
}

func rawOrEmpty(r json.RawMessage) json.RawMessage {
	if len(r) == 0 {
		return json.RawMessage("{}")
	}
	return r
}

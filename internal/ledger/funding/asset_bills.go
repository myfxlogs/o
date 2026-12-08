// asset_bills.go —— funding 户 /asset/bills 采集件（O-46391）。
// 病灶：earn→funding→trading 阶梯赎回链的 funding 户腿+earn 产品流全在
// venue /asset/bills 而账簿记盲域——venue 读动账不动→fin_known_residual
// 逐段复生（#43408/#43423/#43428/#43433/#43579 证据链在案）。
// 铁律同 ingest.go：billId 幂等（fin_venue_bill 主键——ab- 前缀隔离
// /account/bills 命名空间，真户实证两序列零交集仍前缀防御）；事件驱动
// （余额帧钩子同帧拍，零新拍距）；禁推断记账——cashflow source_ref=源表行。
//
// type→kind 映射（2026-11-29 真户实拍 100 行枚举定案，notes 人读标禁作
// 机器判据只认 type）：
//   - 1=Deposit/2=Withdrawal → 显式跳过（deposit.go/withdraw.go 专属径
//     已簿外部注资/出金——bill 行留档防双计）；
//   - 75=Simple Earn subscription/76=Simple Earn redemption ↔ okx:earn、
//     130=Received from trading/131=Transferred to trading ↔ okx:trading：
//     acctTransferPair 双边同簿（O-70690——funding 户腿+对家户腿镜像反向；
//     earn_in/out net 排除面外不可用故对家腿仍走 acct_transfer counted）；
//   - 160-163=Dual Investment 产品腿 → bill 源行留档但零现金行
//     （工单#68901：申购/回款现金腿由 dcdrecon 按订单凭据显式归
//     okx:funding；本面若同写=同一现金移动双计）；
//   - 未识别 type → unmapped_bill 留档（残差守恒同律——不吞不猜；
//     对家方向不可推断故单边落 okx:legacy，禁进 funding/trading 任何
//     活跃户——O-70690「未载型禁进 funding」钉死）；
//   - earn 利息腿：/asset/bills 无独立 interest type 实测——earn 收益由
//     md_account_events 高水位径簿 kind='interest'（okx:earn 户），
//     redemption balChg 含息全额按 acct_transfer 守恒入 funding 户净额，
//     收入确认面不变=无双计无漏计。
package funding

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/rejects"
)

// AssetBill funding 户账单行（域自有型——装配层适配 okxexec.AssetBill）。
type AssetBill struct {
	BillID string
	Ccy    string
	TsMs   int64
	BalChg float64
	Type   string
	Raw    json.RawMessage
}

// AssetBillSource funding 户账单源（新→旧序单页拉取；afterBillID=分页
// 游标——空=最新页）。
type AssetBillSource interface {
	AssetBills(ctx context.Context, afterBillID string) ([]AssetBill, error)
}

// assetBillPrefix fin_venue_bill.bill_id 命名空间前缀——/asset/bills 与
// /account/bills billId 序列实测零交集（19 位雪花 vs 12 位），前缀防御
// 静默互误幂等覆盖（spec 钦定「冲突=前缀形」裁量落定）。
const assetBillPrefix = "ab-"

// acctTransferKind funding 户内部划转 counted kind（fin_0280 册载——
// class=transfer 守恒域；显式 account_id=okx:funding 直通归户，触发器
// CASE 不识本 kind 兜底 okx:trading 故必显式）。
const acctTransferKind = "acct_transfer"

// acctTransferPair /asset/bills 划转型→对家账户映射（O-70690 type 词典
// 对账定案——2026-12-08 prod 全量枚举+venue 双账单流 from/to 实证）：
//
//	75=Simple Earn subscription（funding→earn 扣款）/76=redemption
//	  （earn→funding 回款）→对家 okx:earn；
//	130=Received from trading（trading→funding）/131=Transferred to
//	  trading（funding→trading）→对家 okx:trading。
//
// 对家腿额=-bal_chg（funding 户腿镜像反向——venue 实读双边守恒）。
// 病灶：单边 funding 记账→对家户腿缺位→mirrorBucketTransfers 三桶
// 守恒闸拒（组和≠0——DCD 等桶外流已破守恒）→phantom diff 常驻
// （#83711 升件：earn +1192.95/trading +158.02 实测）。
// /account/bills type=1 sub11/12 对腿在 ingest 排外域（划转行禁记账
// 旧裁——方向不可推断前提已被 raw.from/to 实证推翻但本面径已覆盖，
// 双源同簿=双计禁；排外维持）。
var acctTransferPair = map[string]string{
	"75":  "okx:earn",
	"76":  "okx:earn",
	"130": "okx:trading",
	"131": "okx:trading",
}

// dcdBillTypes Dual Investment 产品腿源行留档集——现金入账归 dcdrecon
// 订单凭据径（本面同写即双计；venue 原始证据仍以 fin_venue_bill 保真）。
var dcdBillTypes = map[string]bool{
	"160": true, "161": true, "162": true, "163": true,
}

// AssetBillIngester funding 户账单记账执事。
type AssetBillIngester struct {
	pool *pgxpool.Pool
	src  AssetBillSource
	rej  *rejects.Door
}

func NewAssetBillIngester(pool *pgxpool.Pool, src AssetBillSource) *AssetBillIngester {
	return &AssetBillIngester{pool: pool, src: src,
		rej: rejects.New("asset_bills_ingest", "pre_baseline", "bad_asset_ccy", "write_err")}
}

// Ingest 增量拉取：首页→逐页向旧游标推进，遇已入库 billId 即止。
// 返回本次新记账 cashflow 行数；失败上抛由调用方记数（Hook 包装不炸主径）。
func (i *AssetBillIngester) Ingest(ctx context.Context) (int, error) {
	if i.src == nil {
		return 0, nil // 读件未挂（凭据缺席）——让位非误报（deposit/withdraw 同律）
	}
	// 账基线截止谓词（deposit.go T-0149 范式镜像）——账基线前 venue 史
	// 内部移动=非基金时代流量不入账不留 bill。O-47224：基线须再抬过
	// O-33206 业主令重锚锚行时点——重锚后旧账时代终结，锚前 venue 史腿
	// 已被 recon_adjust 锚差吸收，回补再逐腿簿=双计（okx:funding USDT
	// +1511.17757566 实证）。rebase_owner_decree 行=重锚簿记锚
	// （source_table 钉死，occurred_at=锚时点；无锚行=-infinity 不抬）。
	var baseline time.Time
	_ = i.pool.QueryRow(ctx, `SELECT GREATEST(
		COALESCE(min(occurred_at),now()),
		COALESCE((SELECT max(occurred_at) FROM fin_cashflow
			WHERE source_table='rebase_owner_decree'),'-infinity'::timestamptz))
		FROM fin_cashflow`).Scan(&baseline)
	after := ""
	inserted := 0
	for p := 0; p < maxPages; p++ {
		bills, err := i.src.AssetBills(ctx, after)
		if err != nil {
			return inserted, err
		}
		if len(bills) == 0 {
			return inserted, nil
		}
		pageNew := 0 // 本页新落源行数——0=已入库/全基线前老域，止翻页
		for _, b := range bills {
			n, fresh, err := i.record(ctx, b, baseline)
			if err != nil {
				return inserted, err
			}
			inserted += n
			if fresh {
				pageNew++
			}
		}
		if len(bills) < 100 || pageNew == 0 { // 尾页∨整页皆旧——更旧必同域
			return inserted, nil
		}
		after = bills[len(bills)-1].BillID
	}
	return inserted, nil
}

// record 单账单落源表（幂等切面：ON CONFLICT 零行=已记过，cashflow 不再写）
// →type 分派 acct_transfer/unmapped_bill/显式排除。
// 返回 (现金行数, 是否新落源行, err)——fresh=翻页止判信号（bill 源行插入
// 为覆盖信号非 cashflow——type1/2 排除腿源行亦计）。
func (i *AssetBillIngester) record(ctx context.Context, b AssetBill, baseline time.Time) (int, bool, error) {
	occurred := time.UnixMilli(b.TsMs).UTC()
	if !occurred.After(baseline) {
		i.rej.Inc("pre_baseline")
		return 0, false, nil // 账基线前史=非基金时代流量不入账不留 bill
	}
	ccy := b.Ccy
	if ccy == "" {
		ccy = "USDT"
	}
	var srcID int64
	err := i.pool.QueryRow(ctx, `INSERT INTO fin_venue_bill
		(bill_id,ts,inst_id,inst_type,ccy,type,sub_type,bal_chg,fee,pnl,sz,px,raw)
		VALUES($1,$2,'','ASSET',$3,$4,'',$5,0,0,0,0,$6)
		ON CONFLICT (bill_id) DO NOTHING RETURNING id`,
		assetBillPrefix+b.BillID, occurred, ccy, b.Type, b.BalChg,
		rawOrEmpty(b.Raw)).Scan(&srcID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil // 冲突零行=已记过（幂等切面）——cashflow 不再写
	}
	if err != nil {
		return 0, false, err // 上抛（写败≠已记过）
	}
	// O-34287 同律：ccy 闭集外弃记留源行（杂币不入账不碍幂等切面）。
	if !fundCcyOK(ccy) {
		i.rej.Inc("bad_asset_ccy")
		return 0, true, nil
	}
	if b.BalChg == 0 {
		return 0, true, nil // 零余额变动=无现金移动——源行留档不产现金行
	}
	switch {
	case b.Type == "1" || b.Type == "2":
		return 0, true, nil // deposit/withdraw 专属径已簿——bill 行留档防双计
	case acctTransferPair[b.Type] != "":
		return 2, true, i.postPair(ctx, b.BalChg, ccy, srcID, occurred,
			acctTransferPair[b.Type])
	case dcdBillTypes[b.Type]:
		return 0, true, nil // DCD 现金腿归 dcdrecon 订单凭据径——bill 源行留档防双计
	default:
		return 1, true, i.post(ctx, "unmapped_bill", b.BalChg, ccy, srcID, occurred, "")
	}
}

// postPair 划转双腿同事务入账（O-70690——funding 户腿 amount=bal_chg
// +对家户腿 amount=-bal_chg 镜像反向；同事务=单边落账不可达，守恒
// 闭合是硬约束非最佳努力；source_ref 同指源表行=双边镜像同一 venue
// 事件的两腿，账本复账口径成立）。
func (i *AssetBillIngester) postPair(ctx context.Context, balChg float64,
	ccy string, srcID int64, occurred time.Time, cpAcct string) error {
	tx, err := i.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for _, leg := range []struct {
		acct string
		amt  float64
	}{{"okx:funding", balChg}, {cpAcct, -balChg}} {
		if _, err := tx.Exec(ctx, `INSERT INTO fin_cashflow
			(kind,venue,ccy,amount,source_ref,source_table,occurred_at,account_id)
			VALUES($1,'okx',$2,$3,$4,'fin_venue_bill',$5,$6)`,
			acctTransferKind, ccy, leg.amt, srcID, occurred, leg.acct); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// post 入账（source_ref=源表行禁推断；acct="" →account_id NULL 交触发器
// 注册表归户——unmapped_bill→okx:legacy 同 ingest 径；acct_transfer 显式
// okx:funding 直通——触发器 CASE 不识本 kind 兜底 okx:trading 必须显式）。
func (i *AssetBillIngester) post(ctx context.Context, kind string, amt float64,
	ccy string, srcID int64, occurred time.Time, acct string) error {
	var acctArg any
	if acct != "" {
		acctArg = acct
	}
	_, err := i.pool.Exec(ctx, `INSERT INTO fin_cashflow
		(kind,venue,ccy,amount,source_ref,source_table,occurred_at,account_id)
		VALUES($1,'okx',$2,$3,$4,'fin_venue_bill',$5,$6)`,
		kind, ccy, amt, srcID, occurred, acctArg)
	return err
}

// Hook 事件驱动包装（私流余额帧触发——ledgerHook 同帧拍）：失败=warn
// 记数不炸事件主径。
func (i *AssetBillIngester) Hook() func(context.Context) {
	return func(ctx context.Context) {
		if _, err := i.Ingest(ctx); err != nil {
			log.Printf("[funding] asset bills 记账拉取败（下帧重试）: %v", err)
		}
	}
}

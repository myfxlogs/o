package ledger

// opening.go —— O-47356 新开账户开张余额立账：CFD/经纪商户（mt5-proto
// 逐户实读面）接入前的存量资金在 fin_cashflow 零簿记——首读 equity
// 落 kind=owner_in 一次性行，ledger_diff 开张幻影差根修。
// 幂等锚=账户零 fin_cashflow 行才落（有腿户的未释差仍归对账告警径
// 人工定性——本件只补「全新户」缺口，禁自动吞既有差）。

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// EnsureOpening 新开账户开张余额落账（幂等——账户已有任意簿记行
// 直接返回不重复落；equity=0/读败面不入）。source_ref=同落 ops_event
// 审计锚行 id（owner_out/recon_adjust 同径惯例——禁推断记账闸
// SourceRef>0+SourceTable 非空照走）。写败=err 上抛由调用侧记日志
// 不拖垮对账读面。
func EnsureOpening(ctx context.Context, pool *pgxpool.Pool, accountID string, balance float64) error {
	if accountID == "" || balance <= 0 {
		return nil
	}
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM fin_cashflow WHERE account_id=$1`, accountID).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	var evID int64
	note := fmt.Sprintf("venue开张余额立账：%s 首读balance=%.4f USD——账户零簿记行，owner_in 一次性开账（O-47356；工单#54944 现基化——锚=现金基balance非equity防浮盈双计）",
		accountID, balance)
	if err := pool.QueryRow(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,esc_scope)
		 VALUES('o-core','簿记','O-47356',$1,$2) RETURNING id`,
		note, accountID).Scan(&evID); err != nil {
		return err
	}
	_, err := Post(ctx, pool, Entry{Kind: "owner_in", Venue: VenueOf(accountID),
		Ccy: "USD", Amount: balance, SourceRef: evID, SourceTable: "ops_event",
		AccountID: accountID})
	return err
}

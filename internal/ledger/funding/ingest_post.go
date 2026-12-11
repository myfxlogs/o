// ingest_post.go —— O-100024 拆出（check-lines 棘轮）：bill→cashflow
// 落账件（post/postAcct 归仓+显式账户变体+Hook 包装）——ingest.go
// 投影分派面行数棘轮拆分，语义零改。
package funding

import (
	"context"
	"log"
	"time"
)

// post 入账（kind/闭集校验在 ledger.Post——此处只装配）。position_ref=按
// inst_id+时窗归仓（开仓≤结算时<平仓；无归仓=NULL 记账不丢）；O-34287：
// 原生币腿 position_ref=NULL——仓结算求和域=USDT/USD 报价币，基币量混入
// 会产单位错配（BTC 数加 USDT 数=假盈亏）。
func (i *Ingester) post(ctx context.Context, q qer, kind string, amt float64, b Bill, ccy string, srcID int64, occurred time.Time) error {
	return i.postAcct(ctx, q, kind, amt, b, ccy, srcID, occurred, "")
}

// postAcct post 带显式账户变体——acct="" 交触发器注册表归户（既有
// 全部调用点语义不变）；acct 非空=账源自带户籍直通（O-100024 convert
// 型 unmapped_bill→okx:trading）。
func (i *Ingester) postAcct(ctx context.Context, q qer, kind string, amt float64, b Bill, ccy string, srcID int64, occurred time.Time, acct string) error {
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
	var acctArg any
	if acct != "" {
		acctArg = acct
	}
	_, err := q.Exec(ctx, `INSERT INTO fin_cashflow
		(kind,venue,ccy,amount,position_ref,source_ref,source_table,occurred_at,account_id)
		VALUES($1,'okx',$2,$3,$4,$5,'fin_venue_bill',$6,$7)`,
		kind, ccy, amt, posRef, srcID, occurred, acctArg)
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

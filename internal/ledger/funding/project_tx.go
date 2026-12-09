// project_tx.go —— O-70850 bill→ledger 投影完整性件（审计#85597 根修）。
// 病灶：fin_venue_bill 源行先独立提交占幂等键，cashflow 投影后写且不在
// 同事务——投影写败后重放 ON CONFLICT 零行直返=venue 真实现金流永久
// 黑洞（deposit/withdraw T-0149 同事务范式未对齐的同类写径）。
// 修法：①投影腿组单源行事务化（半截投影不可达——有子行=投影完整）；
// ②幂等键冲突径不再直返——查子行，缺=黑洞伤走事务重投影；
// ③advisory lock(源行域)+锁内子行复检——ingest 冲突径与日扫
// ReprojectMissing 并发互斥不双计；④/account//asset 双径同构。
package funding

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// qer 投影写径执行面——*pgxpool.Pool 与 pgx.Tx 同形（单源行投影事务化
// 后分派/入账全走事务内执行器）。
type qer interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// hasCashflowKids 源行子行存在判据（投影完整性探针——有子行=该源行
// 投影已落；零子行含「合法空分派」与「黑洞伤」两态，由分派函数判）。
func hasCashflowKids(ctx context.Context, q qer, srcID int64) (bool, error) {
	var hit bool
	err := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM fin_cashflow
		WHERE source_table='fin_venue_bill' AND source_ref=$1)`, srcID).Scan(&hit)
	return hit, err
}

// projectBillTx acct bills 投影事务壳：分派全腿组原子落/全滚。
// recheck=true（重放/日扫径）加 advisory lock(源行域)+锁内子行复检——
// 并发投影同一源行时后到者锁内见子行=幂等零写不双计；recheck=false
// 仅新源行径（srcID 刚插入不可能有子行，省 EXISTS）。
func (i *Ingester) projectBillTx(ctx context.Context, b Bill, srcID int64,
	occurred time.Time, recheck bool) (int, error) {
	tx, err := i.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if recheck {
		if _, err := tx.Exec(ctx,
			`SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`,
			fmt.Sprintf("billproj:%d", srcID)); err != nil {
			return 0, err
		}
		kids, err := hasCashflowKids(ctx, tx, srcID)
		if err != nil {
			return 0, err
		}
		if kids {
			return 0, tx.Commit(ctx)
		}
	}
	n, err := i.projectBill(ctx, tx, b, srcID, occurred)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return n, nil
}

// replayBill acct bills 幂等键冲突重放径（O-70850）：ON CONFLICT 源行
// 已在册≠已投影——查子行，缺=黑洞伤走事务重投影（与 ReprojectMissing
// 日扫同分派律 projectBill 零口径漂移）；有=真已记零写。
// 原生币腿加 coveredElsewhere 他源覆盖闸（同日扫径——重放旧源行防
// legCash/手工/recon 径已记双计；计价币腿 spotQuote 内建 clOrdId
// 判别已覆盖不需外闸）。
func (i *Ingester) replayBill(ctx context.Context, b Bill, occurred time.Time) (int, error) {
	var srcID int64
	if err := i.pool.QueryRow(ctx,
		`SELECT id FROM fin_venue_bill WHERE bill_id=$1`, b.BillID).Scan(&srcID); err != nil {
		return 0, err
	}
	kids, err := hasCashflowKids(ctx, i.pool, srcID)
	if err != nil {
		return 0, err
	}
	if kids {
		return 0, nil
	}
	ccy := b.Ccy
	if ccy == "" {
		ccy = "USDT"
	}
	if ccy != "USDT" && ccy != "USD" {
		covered, err := i.coveredElsewhere(ctx, b, b.BalChg-b.Fee)
		if err != nil {
			return 0, err
		}
		if covered {
			return 0, nil
		}
	}
	return i.projectBillTx(ctx, b, srcID, occurred, true)
}

// projectAssetBill /asset/bills 分派（record 新鲜径/冲突重放/日扫三径
// 共用——O-70850 同事务化：守卫判定与腿写同函数防口径漂移）。
// 返回 (现金行数, err)；零写合法分派=显式排除/闭集外/零变动。
func (i *AssetBillIngester) projectAssetBill(ctx context.Context, q qer,
	b AssetBill, ccy string, srcID int64, occurred time.Time) (int, error) {
	if !fundCcyOK(ccy) {
		i.rej.Inc("bad_asset_ccy")
		return 0, nil
	}
	if b.BalChg == 0 {
		return 0, nil // 零余额变动=无现金移动——源行留档不产现金行
	}
	switch {
	case b.Type == "1" || b.Type == "2":
		return 0, nil // deposit/withdraw 专属径已簿——bill 行留档防双计
	case acctTransferPair[b.Type] != "":
		return 2, i.postPair(ctx, q, b.BalChg, ccy, srcID, occurred,
			acctTransferPair[b.Type])
	case dcdBillTypes[b.Type]:
		return 0, nil // DCD 现金腿归 dcdrecon 订单凭据径——bill 源行留档防双计
	default:
		return 1, i.post(ctx, q, "unmapped_bill", b.BalChg, ccy, srcID,
			occurred, "")
	}
}

// assetBillTx /asset/bills 投影事务壳（acct bills projectBillTx 同构——
// postPair 双腿+unmapped 单腿全腿组随事务原子落；recheck 语义同）。
func (i *AssetBillIngester) assetBillTx(ctx context.Context, b AssetBill,
	ccy string, srcID int64, occurred time.Time, recheck bool) (int, error) {
	tx, err := i.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if recheck {
		if _, err := tx.Exec(ctx,
			`SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`,
			fmt.Sprintf("billproj:%d", srcID)); err != nil {
			return 0, err
		}
		kids, err := hasCashflowKids(ctx, tx, srcID)
		if err != nil {
			return 0, err
		}
		if kids {
			return 0, tx.Commit(ctx)
		}
	}
	n, err := i.projectAssetBill(ctx, tx, b, ccy, srcID, occurred)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return n, nil
}

// replayAssetBill /asset/bills 幂等键冲突重放径（acct replayBill 同构）。
// 无 coveredElsewhere 外闸——acct_transfer/unmapped_bill 腿唯一账源=
// 本 bill 源行（对家腿镜像同事务生，不存在他源已记形）。
func (i *AssetBillIngester) replayAssetBill(ctx context.Context, b AssetBill,
	occurred time.Time) (int, error) {
	var srcID int64
	if err := i.pool.QueryRow(ctx,
		`SELECT id FROM fin_venue_bill WHERE bill_id=$1`,
		assetBillPrefix+b.BillID).Scan(&srcID); err != nil {
		return 0, err
	}
	kids, err := hasCashflowKids(ctx, i.pool, srcID)
	if err != nil {
		return 0, err
	}
	if kids {
		return 0, nil
	}
	ccy := b.Ccy
	if ccy == "" {
		ccy = "USDT"
	}
	return i.assetBillTx(ctx, b, ccy, srcID, occurred, true)
}

// ReprojectMissingAsset /asset/bills 域日扫重投影（acct bills
// ReprojectMissing 姊妹径——ab- 前缀源行无子行集按分派律补写；
// 合法空分派=type1/2/dcd 显式排除/闭集外/零变动如实计 Empty）。
func (i *AssetBillIngester) ReprojectMissingAsset(ctx context.Context,
	since time.Time) (ReprojectStats, error) {
	st := ReprojectStats{ByCcy: map[string]int{}}
	rows, err := i.pool.Query(ctx, `SELECT id,bill_id,ts,ccy,type,bal_chg,raw
		FROM fin_venue_bill
		WHERE ts >= $1 AND bill_id LIKE 'ab-%'
		  AND NOT EXISTS(SELECT 1 FROM fin_cashflow c
		    WHERE c.source_table='fin_venue_bill' AND c.source_ref=fin_venue_bill.id)
		ORDER BY ts`, since)
	if err != nil {
		return st, err
	}
	defer rows.Close()
	type arow struct {
		id     int64
		billID string
		ts     time.Time
		ccy    string
		typ    string
		balChg float64
		raw    []byte
	}
	var todo []arow
	for rows.Next() {
		var r arow
		if err := rows.Scan(&r.id, &r.billID, &r.ts, &r.ccy, &r.typ,
			&r.balChg, &r.raw); err != nil {
			return st, err
		}
		todo = append(todo, r)
	}
	for _, r := range todo {
		st.Scanned++
		b := AssetBill{BillID: strings.TrimPrefix(r.billID, assetBillPrefix),
			Ccy: r.ccy, TsMs: r.ts.UnixMilli(), BalChg: r.balChg,
			Type: r.typ, Raw: r.raw}
		ccy := b.Ccy
		if ccy == "" {
			ccy = "USDT"
		}
		n, perr := i.assetBillTx(ctx, b, ccy, r.id, r.ts, true)
		if perr != nil {
			st.Failed++
			continue
		}
		if n > 0 {
			st.Healed++
			st.ByCcy[ccy]++
		} else {
			st.Empty++
			st.ByCcy[ccy+":empty"]++
		}
	}
	return st, rows.Err()
}

// Package assetbook —— fin_asset_book 三分册机读消费面（O-100015，
// D-0050 资产处置章法v1 机制面(a)）。
//
// 解析序（spec裁「派生优先于登记」的反面读法=人工行 override 优先，
// 派生仅补位——fin_asset_book_effective view 同构）：
//
//	①人工行 (venue,account,asset) 精确命中
//	②人工行 (venue,'',asset) venue级通配命中
//	③派生策略腿 (venue,asset)（account=''——fin_order_leg 无账户列）
//	④资产在册宇宙内（book/派生/bill ccy 见过）→ 'disposal' 默认兜底
//	⑤宇宙外 → 'ambiguous' 歧义（章法第一条：来源/归属不明，超$1禁处置）
package assetbook

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Book 册别——'strategic'|'strategy'|'disposal'|'ambiguous'。
type Book string

const (
	Strategic Book = "strategic" // 业主钦定——永禁动+打理义务
	Strategy  Book = "strategy"  // live策略腿——生命周期系统全权
	Disposal  Book = "disposal"  // 处置册默认兜底
	Ambiguous Book = "ambiguous" // 未归类歧义——超$1禁处置待裁定
)

// Entry 单册行（src=manual|derived——derived 行 declared_by='derived'）。
type Entry struct {
	Venue, Account, Asset string
	Book                  Book
	DeclaredBy            string
	OwnerOrderRef         string
	Src                   string
}

// Index 册内存索引：人工行按 (venue,account,asset)/(venue,”,asset)
// 双键 + 派生行按 (venue,asset) + 资产宇宙集（bill ccy∪册∪派生）。
type Index struct {
	manual   map[[3]string]Entry // 精确键
	wildCard map[[2]string]Entry // (venue,asset) account='' 行
	derived  map[[2]string]Entry // (venue,asset)→strategy
	seen     map[string]bool     // 资产宇宙（全 venue 合集——歧义判用）
}

// Load 全量载册（读败=err 透传 fail-closed——闸/beat 不得静默按空放行）。
func Load(ctx context.Context, pool *pgxpool.Pool) (*Index, error) {
	idx := &Index{
		manual:   map[[3]string]Entry{},
		wildCard: map[[2]string]Entry{},
		derived:  map[[2]string]Entry{},
		seen:     map[string]bool{},
	}
	rows, err := pool.Query(ctx, `SELECT venue,account,asset,book,declared_by,
		owner_order_ref,src FROM fin_asset_book_effective`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var e Entry
		var book, src string
		if err := rows.Scan(&e.Venue, &e.Account, &e.Asset, &book,
			&e.DeclaredBy, &e.OwnerOrderRef, &src); err != nil {
			return nil, err
		}
		e.Book, e.Src = Book(book), src
		idx.seen[e.Asset] = true
		if src == "derived" {
			idx.derived[[2]string{e.Venue, e.Asset}] = e
			continue
		}
		if e.Account == "" {
			idx.wildCard[[2]string{e.Venue, e.Asset}] = e
		} else {
			idx.manual[[3]string{e.Venue, e.Account, e.Asset}] = e
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// 资产宇宙补 bill 面——venue_bill 无账户列故按 asset 名并集
	// （歧义判定是「这资产我们账上见过吗」粒度，账户级在册判归
	// Resolve 的 venue/account 键管）。
	brows, err := pool.Query(ctx,
		`SELECT DISTINCT ccy FROM fin_venue_bill WHERE ccy <> ''`)
	if err != nil {
		return nil, err
	}
	defer brows.Close()
	for brows.Next() {
		var ccy string
		if err := brows.Scan(&ccy); err != nil {
			return nil, err
		}
		idx.seen[ccy] = true
	}
	return idx, brows.Err()
}

// Resolve 册别解析——返回 (book, entry)。entry 仅在册内行命中时
// 非零（disposal 兜底/ambiguous 无 entry）。
func (x *Index) Resolve(venue, account, asset string) (Book, Entry) {
	if e, ok := x.manual[[3]string{venue, account, asset}]; ok {
		return e.Book, e
	}
	if e, ok := x.wildCard[[2]string{venue, asset}]; ok {
		return e.Book, e
	}
	if e, ok := x.derived[[2]string{venue, asset}]; ok {
		return e.Book, e
	}
	if x.seen[asset] {
		return Disposal, Entry{}
	}
	return Ambiguous, Entry{}
}

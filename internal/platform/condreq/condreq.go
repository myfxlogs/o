// condreq.go —— fin_condition_gap 请求盒件（T-0177/D-0014：各臂缺凭据/
// 权限/条件时写请求行非孤儿日志——pending 撞=刷新 requested_at+payload
// 非重行；Resolve=人工 UPDATE 口径本票留径）。
// O-46775：新 pending 行同事务落 Act 条件请求榜行（event='条件请求'——
// 榜只读该事件类，gap 不落榜=孤儿坑实证：请托离榜后无入口可点「已办」）；
// pending 刷新不重榜防刷屏。
package condreq

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Request 条件请求（pending 撞同键=刷新戳+payload——非重行；kind/venue/
// surface 键面钦定闭集）。新 pending 行同事务上 Act 条件请求榜。
func Request(ctx context.Context, pool *pgxpool.Pool, kind, venue, surface, payload string) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) // tolerate: 回滚尽力而为——提交成败已定，败=连接断合法径
	if err := requestTx(ctx, tx, kind, venue, surface, payload); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// RequestTx 事务内变体——调用方自带 tx（复役请托与「升件」行原子落，
// 榜行同享：dcd/volsell 连败自停面）。
func RequestTx(ctx context.Context, tx pgx.Tx, kind, venue, surface, payload string) error {
	return requestTx(ctx, tx, kind, venue, surface, payload)
}

func requestTx(ctx context.Context, tx pgx.Tx, kind, venue, surface, payload string) error {
	var id int64
	var isNew bool
	if err := tx.QueryRow(ctx, `INSERT INTO fin_condition_gap(kind,venue,surface,payload)
		VALUES($1,$2,$3,$4::jsonb)
		ON CONFLICT (venue,surface,kind) WHERE state='pending'
		DO UPDATE SET requested_at=now(),payload=EXCLUDED.payload
		RETURNING id,(xmax=0) AS is_new`,
		kind, venue, surface, payload).Scan(&id, &isNew); err != nil {
		return err
	}
	if !isNew {
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('condreq','条件请求','',$1)`, boardNote(id, kind, venue, surface, payload))
	return err
}

// boardNote 榜行 note——fin_condition_gap#<id> 引链头（Act open 谓词按链
// 查 gap.state 自闭；销词惯例=条件请求#<ops_event_id> 引证兜底旧行）。
func boardNote(id int64, kind, venue, surface, payload string) string {
	ask := ""
	var p struct {
		Ask string `json:"ask"`
	}
	if json.Unmarshal([]byte(payload), &p) == nil {
		ask = p.Ask
	}
	if ask == "" {
		switch kind {
		case "credential":
			ask = fmt.Sprintf("请供 venue=%s 凭据", venue)
		case "permission":
			ask = "请批权限/复venue裁决（详情见 payload）"
		default:
			ask = "请托（详情见 payload）"
		}
	}
	if len(ask) > 120 {
		ask = ask[:120]
	}
	return fmt.Sprintf("fin_condition_gap#%d %s venue=%s surface=%s——%s",
		id, kind, venue, surface, ask)
}

// Resolve 请求结案（state 翻 fulfilled/rejected/dismissed+resolve_note——
// 人工 UPDATE 口径本票留径；pending 才动防重复结案）。
func Resolve(ctx context.Context, pool *pgxpool.Pool, id int64, state, note string) error {
	_, err := pool.Exec(ctx, `UPDATE fin_condition_gap SET state=$2,resolved_at=now(),resolve_note=$3
		WHERE id=$1 AND state='pending'`, id, state, note)
	return err
}

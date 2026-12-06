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

// ExpansionPaused venue扩面暂停闸（O-70070——业主令2026-12-06扩面暂不扩）。
// 扩面类credential发点前必查:true=抑发零副作用(幂等——pending不增行)。
// 键缺/读败=false(fail-open——config面故障不冻结业务,与researcher.paused同律)。
func ExpansionPaused(ctx context.Context, pool *pgxpool.Pool) bool {
	var raw json.RawMessage
	if err := pool.QueryRow(ctx,
		"SELECT value FROM app_config WHERE key='venue.expansion.paused'").Scan(&raw); err != nil {
		return false // tolerate: 读败=fail-open,键缺同
	}
	var p bool
	return json.Unmarshal(raw, &p) == nil && p
}

// ExpansionCredentialSuppressed 扩面 credential 请托抑制判（O-70070 红线记忆）：
// ①全局红线键 venue.expansion.paused=true=全部新 venue 开户/KYC 类请托抑发；
// ②近拒记忆=该 venue 最新已结 credential gap 为 rejected 且 30d 内——
// Resolve 写 rejection 即反哺发端，同 venue 月级内不重催。反悔径：全局键
// 翻 false；单 venue 业主供凭据/履约后最新行翻 fulfilled，或 30d 窗尽重评。
// 读败/无行=false（fail-open——抑制层故障不冻结业务；抑制落账由
// NoteExpansionSuppression 另负审计责）。
func ExpansionCredentialSuppressed(ctx context.Context, pool *pgxpool.Pool, venue string) (bool, string) {
	if ExpansionPaused(ctx, pool) {
		return true, "venue.expansion.paused=true"
	}
	var id int64
	var state string
	var recent bool
	if err := pool.QueryRow(ctx, `SELECT id,state,(resolved_at > now() - interval '30 days')
		FROM fin_condition_gap
		WHERE kind='credential' AND venue=$1 AND resolved_at IS NOT NULL
		ORDER BY resolved_at DESC LIMIT 1`, venue).Scan(&id, &state, &recent); err != nil {
		return false, "" // tolerate: 无行/读败均 fail-open——请托面噪声风险小于扩面冻结
	}
	if state != "rejected" || !recent {
		return false, ""
	}
	return true, fmt.Sprintf("fin_condition_gap#%d rejected<30d", id)
}

// NoteExpansionSuppression 抑制说明行（24h 同 venue 至多一行）——抑制不是
// 静默无事：ops_event 留「为何不再等业主」的机读证，屏面不再出请托假账。
// event='条件抑制' 为说明类新事件词（非相位驱动词）；venue 精确前缀去重。
func NoteExpansionSuppression(ctx context.Context, pool *pgxpool.Pool, venue, source, reason string) error {
	note := fmt.Sprintf("venue=%s src=%s 抑制=credential扩面请托 因=%s——O-70070红线记忆;反悔=venue.expansion.paused翻false∨该venue请托fulfilled∨30d窗尽",
		venue, source, reason)
	_, err := pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		SELECT 'condreq','条件抑制','',$1
		WHERE NOT EXISTS (
			SELECT 1 FROM ops_event
			WHERE seat='condreq' AND event='条件抑制'
			  AND ts>now()-interval '24 hours'
			  AND strpos(note,'venue='||$2||' ')=1
		)`, note, venue)
	return err
}

// FilterExpansionCredentials 扩面 credential 候选过滤（双发点共用）：
// 返回可继续发起请托的 venue 集+被抑制数；被抑制者同场落 Note 说明行，
// Note 写败=上抛（抑制审计是票面要件，不允许无声吞）。
func FilterExpansionCredentials(ctx context.Context, pool *pgxpool.Pool, source string, venues []string) ([]string, int, error) {
	out := make([]string, 0, len(venues))
	suppressed := 0
	for _, v := range venues {
		sup, reason := ExpansionCredentialSuppressed(ctx, pool, v)
		if !sup {
			out = append(out, v)
			continue
		}
		suppressed++
		if err := NoteExpansionSuppression(ctx, pool, v, source, reason); err != nil {
			return nil, suppressed, fmt.Errorf("抑制说明行 venue=%s: %w", v, err)
		}
	}
	return out, suppressed, nil
}

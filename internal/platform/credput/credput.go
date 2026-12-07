// Package credput —— 秘件入仓共享核（O-60950：secput CLI 与前端
// /cred/ingest 端点同库逻辑单源——抽包禁复制粘贴）。
//
//	in() 全链：master key Seal → app_secrets upsert → 回读 Open 自验
//	（密文列写坏/截断/key 错配在此显形）→ ops_event 审计行
//	（只载键名+值指纹 fp[:8]+源形，永不载值）。
//
// 红线同 secput：明文只进内存/DB——零落 argv/stdout/log/文件；
// 审计面与日志面同纪律（fp=sha256(plain) 前 8 hex=对拍用非鉴别用，
// 跨轮换同值可对拍不泄值）。
package credput

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/cryptoutil"
)

// maxPlain 秘件体量上限 64KiB（stdin/file/HTTP 体同帽——单源常量）。
const maxPlain = 1 << 16

// MaxPlain 导出帽供调用面预检（HTTP body/表单层先拒超限件）。
const MaxPlain = maxPlain

// pgxRow/secStore——pgxpool/pgx.Tx 往可测缝的适配窄化（capalloc/secput
// 同构形）。
type pgxRow interface{ Scan(dest ...any) error }

// Store 入仓存储窄面（QueryRow+Exec 两法——pool 与 tx 适配器同形）。
type Store interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgxRow
	Exec(ctx context.Context, sql string, args ...any) (int64, error)
}

// PoolStore pgxpool 适配（secput CLI/单键径）。
type PoolStore struct{ P *pgxpool.Pool }

func (s PoolStore) QueryRow(ctx context.Context, sql string, args ...any) pgxRow {
	return s.P.QueryRow(ctx, sql, args...)
}

func (s PoolStore) Exec(ctx context.Context, sql string, args ...any) (int64, error) {
	tag, err := s.P.Exec(ctx, sql, args...)
	return tag.RowsAffected(), err
}

// TxStore pgx.Tx 适配（前端族写径——多字段单事务原子落，半族=形坏
// 凭据 fail-closed 病灶防）。
type TxStore struct{ T pgx.Tx }

func (s TxStore) QueryRow(ctx context.Context, sql string, args ...any) pgxRow {
	return s.T.QueryRow(ctx, sql, args...)
}

func (s TxStore) Exec(ctx context.Context, sql string, args ...any) (int64, error) {
	tag, err := s.T.Exec(ctx, sql, args...)
	return tag.RowsAffected(), err
}

// Spec 单件入仓输入（plain 只在内存——不进 argv/log/响应体）。
type Spec struct {
	Key    string // app_secrets 键名（必填——调用面负责命名空间推导）
	Plain  string // 明文值（必填非空，≤MaxPlain）
	Src    string // 源形记号（"stdin"|"file:<base>"|"http:<ip>"——审计载体）
	Seat   string // ops_event 审计行 seat
	Ticket string // ops_event 审计行 ticket（可空）
}

// Result 成功回执（审计同源三要素——键名+fp+行数；值永不回）。
type Result struct {
	Key  string
	FP   string
	Rows int64
}

// Ingest 密文入仓全链：Seal→upsert→回读 Open 自验→ops_event 审计。
// 任一环节败=error 上浮（upsert 幂等——重跑即覆写修复；tx 适配器下
// 族写径同事务原子——半族不留）。
func Ingest(ctx context.Context, st Store, mk []byte, spec Spec) (Result, error) {
	if spec.Key == "" {
		return Result{}, fmt.Errorf("key 空——秘件不入无名键")
	}
	if spec.Plain == "" {
		return Result{}, fmt.Errorf("plain 空——秘件不入空值")
	}
	if len(spec.Plain) > maxPlain {
		return Result{}, fmt.Errorf("plain 超 %dB 上限", maxPlain)
	}
	ct, err := cryptoutil.Seal(mk, spec.Plain)
	if err != nil {
		return Result{}, err
	}
	n, err := st.Exec(ctx, `INSERT INTO app_secrets(key,ciphertext) VALUES($1,$2)
		ON CONFLICT (key) DO UPDATE SET ciphertext=EXCLUDED.ciphertext`, spec.Key, ct)
	if err != nil {
		return Result{}, fmt.Errorf("upsert: %w", err)
	}

	// 回环自验——回读密文 Open 须==原文（密文列写坏/截断/key 错配
	// 在此显形，非下拍消费面才炸）。
	var back []byte
	if err := st.QueryRow(ctx, `SELECT ciphertext FROM app_secrets WHERE key=$1`,
		spec.Key).Scan(&back); err != nil {
		return Result{}, fmt.Errorf("回读: %w", err)
	}
	plain2, err := cryptoutil.Open(mk, back)
	if err != nil {
		return Result{}, fmt.Errorf("回环自验 Open: %w", err)
	}
	if plain2 != spec.Plain {
		return Result{}, fmt.Errorf("回环自验不符——库内密文与入参不一致（key=%s）", spec.Key)
	}

	// 审计行：只载键名+值指纹 fp[:8]+源形——永不载值（note 面=日志面
	// 同纪律；fp=sha256(plain) 前 8 hex=跨轮换同值可对拍不泄值）。
	fp := FP8(spec.Plain)
	note := fmt.Sprintf("key=%s fp=%s src=%s", spec.Key, fp, spec.Src)
	if _, err := st.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES($1,'凭据入仓',$2,$3)`, spec.Seat, spec.Ticket, note); err != nil {
		return Result{}, fmt.Errorf("审计行: %w", err)
	}
	return Result{Key: spec.Key, FP: fp, Rows: n}, nil
}

// FP8 值指纹——sha256(明文) 前 8 hex（32bit 指纹：对拍用非鉴别用）。
func FP8(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])[:8]
}

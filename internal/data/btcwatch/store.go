// btcwatch 证据面持久化——Store 域级口（ops_event SG 面；生产=roster
// 池适配 roster_rw INSERT+SELECT 在案实测，桩测=内存件）。已见集=
// ops_event 自身：event='链上入金' 行 note 内 txid= 记号即已报账——
// append-only 天然重启安全，零新表零游标面（半途败重拍经已见集
// 幂等续推不重报）。
package btcwatch

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Store 证据面三径：已见集读/入金证据行/断流信号行。
type Store interface {
	// SeenTxids 已报 txid 集（ops_event event='链上入金' note 解析）。
	SeenTxids(ctx context.Context) (map[string]struct{}, error)
	// ReportDeposit 落一笔确认入金证据行（note=spec 钉形 k=v 串）。
	ReportDeposit(ctx context.Context, note string) error
	// ReportFeedBreak 落探针自报断流信号行（esplora 5xx 连击达阈）。
	ReportFeedBreak(ctx context.Context, note string) error
}

// PGStore ops_event PG 适配（pool=SG 侧池——生产 o-collecto 走
// ROSTER_PG_DSN 隧道径 roster_rw）。
type PGStore struct{ pool *pgxpool.Pool }

// NewPGStore 装配（pool=nil 拒装——无落点池的证据面=空转件）。
func NewPGStore(pool *pgxpool.Pool) *PGStore {
	if pool == nil {
		return nil
	}
	return &PGStore{pool: pool}
}

// SeenTxids 读 event='链上入金' 全行 note→txid= 记号集（(event,id)
// 索引选择性——本事件行稀疏，seq 退化亦无虞）。note 为本件自写
// k=v 空格分隔形，txid= 记号唯一无歧义。
func (s *PGStore) SeenTxids(ctx context.Context) (map[string]struct{}, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT note FROM ops_event WHERE event='链上入金'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]struct{}{}
	for rows.Next() {
		var note string
		if err := rows.Scan(&note); err != nil {
			return nil, err
		}
		for _, f := range strings.Fields(note) {
			if txid, ok := strings.CutPrefix(f, "txid="); ok && txid != "" {
				seen[txid] = struct{}{}
			}
		}
	}
	return seen, rows.Err()
}

// ReportDeposit 落证据行（seat/event/ticket 钉死——note 由调用方
// 按 spec 形备好；链上入金 非 sem 矩阵事件宽容放行已实测）。
func (s *PGStore) ReportDeposit(ctx context.Context, note string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES($1,$2,$3,$4)`,
		seat, eventDeposit, ticket, note)
	return err
}

// ReportFeedBreak 落断流信号行（feed断更=既有喂断事件面——探测席
// feed断更 先例在产，本件源=BTC-CHAIN-WATCH 记号入 note 首段）。
func (s *PGStore) ReportFeedBreak(ctx context.Context, note string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES($1,$2,$3,$4)`,
		seat, eventFeedBrk, ticket, note)
	return err
}

// 保形断言——PGStore 必须实现 Store（编译期钉）。
var _ Store = (*PGStore)(nil)

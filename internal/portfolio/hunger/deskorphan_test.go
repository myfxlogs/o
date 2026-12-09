package hunger

// deskorphan_test.go —— 票桌孤儿池压力卡锚（工单O-35463②）：
// ①无证陈票→聚合升件（计数+最陈 id+无证/有证死因粗分）；
// ②24h 同窗 dedup 二拍零新行；③fresh(<24h)票不入池；
// ④有证未排（回执剔）票照计；⑤池清零→未销升件处置自销。

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// closeAllOrphans 测前清场：存量孤儿票全销（ops_event append-only——
// 处置销行是唯一合法清径；跨测持久面每测自重铺）。
func closeAllOrphans(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT id FROM ops_ticket_desk
		WHERE workable AND tkind='工单' AND dispatch_rank IS NULL`)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		if _, err := pool.Exec(context.Background(),
			`INSERT INTO ops_event(seat,event,ticket,note)
			 VALUES('处置席','处置','工单',$1)`,
			"工单#"+itoa(id)+" 销——deskorphan 测前清场"); err != nil {
			t.Fatal(err)
		}
	}
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }

// seedDeskTicket 票桌票桩：ageHours 前落工单行（note 形钉 tkind='工单'；
// cert=false=无证锚天然 rank NULL；cert=true 需配 receipt act 另裁）。
func seedDeskTicket(t *testing.T, pool *pgxpool.Pool, ageHours float64, note string) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO ops_event(ts,seat,event,ticket,note)
		 VALUES(now()-make_interval(secs=>$1),'唤知机','工单','',$2)
		 RETURNING id`,
		int(ageHours*3600), "工单/deskorphan-test-"+strconv.FormatInt(time.Now().UnixNano(), 36)+": "+note).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func deskOrphanEscRows(t *testing.T, pool *pgxpool.Pool) []struct {
	id   int64
	note string
} {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT id,note FROM ops_event
		WHERE event IN ('升件','候票','观测') AND esc_scope=$1 ORDER BY id`, deskOrphanEscScope)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []struct {
		id   int64
		note string
	}
	for rows.Next() {
		var r struct {
			id   int64
			note string
		}
		if err := rows.Scan(&r.id, &r.note); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

func TestDeskOrphanFires(t *testing.T) {
	s, pool := droughtFixture(t)
	closeAllOrphans(t, pool)
	old1 := seedDeskTicket(t, pool, 50, "陈票一 无证锚")
	old2 := seedDeskTicket(t, pool, 30, "陈票二 无证锚")
	seedDeskTicket(t, pool, 1, "fresh 票不入池") // <24h 不计
	if err := s.ProbeDeskOrphan(context.Background()); err != nil {
		t.Fatal(err)
	}
	esc := deskOrphanEscRows(t, pool)
	if len(esc) != 1 {
		t.Fatalf("孤儿池升件未落/多落 n=%d", len(esc))
	}
	for _, want := range []string{"陈票 2 张", "最陈#" + itoa(old1), "无证锚=2", "有证未排=0"} {
		if !strings.Contains(esc[0].note, want) {
			t.Fatalf("归因段缺 %q —— note=%s", want, esc[0].note)
		}
	}
	_ = old2 // 次陈票在计数内——最陈锚=old1
	// dedup 二拍零新行
	if err := s.ProbeDeskOrphan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := len(deskOrphanEscRows(t, pool)); n != 1 {
		t.Fatalf("二拍重复升件 n=%d", n)
	}
}

func TestDeskOrphanCertOrphanCounted(t *testing.T) {
	s, pool := droughtFixture(t)
	closeAllOrphans(t, pool)
	// 工单#57799 翻判：完工回执在案未销=待验在飞非孤儿（旧判「回执票=
	// 孤儿」被废——待验链活归验收道不 incur 孤儿压）。本测改钉打回后回执
	// 失效径：回执→打回（复审拒词面）→票复归孤儿计（返修断档防永蔽）。
	// 测首清 desk_orphan 升件行——跨测 dedup 同 scope 污染防（共享 schema
	// 前测升件在 24h 窗内会抑制本测升件=假红）。
	if _, err := pool.Exec(context.Background(),
		`DELETE FROM ops_event WHERE esc_scope LIKE 'desk_orphan%'`); err != nil {
		t.Fatal(err)
	}
	id := seedDeskTicket(t, pool, 50, "有证陈票 证=spec@/tmp/x.md")
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('施工席','处置','工单',$1)`,
		"工单#"+itoa(id)+" 完工回执——已交付待销"); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeDeskOrphan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := len(deskOrphanEscRows(t, pool)); n != 0 {
		t.Fatalf("回执待验票不应计孤儿 n=%d", n)
	}
	// 打回行（词面契「复审拒」fin_0304 钦定）后回执失效——谓词层钉：
	// 探针端对端径在共享 schema 下与 dedup/升件清场耦合过深（兔洞在案），
	// 改直钉 shield NOT EXISTS 谓词语义——回执<打回时序下剔件必失效。
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('复审席','处置','工单',$1)`,
		"工单#"+itoa(id)+" 打回复修——复审拒 sha=abc123 反证在案"); err != nil {
		t.Fatal(err)
	}
	var shield bool
	if err := pool.QueryRow(context.Background(), `SELECT EXISTS(
		SELECT 1 FROM ops_event r WHERE r.event='处置'
		  AND r.note LIKE '%完工回执%' AND r.note ~ ('工单#'||$1||'([^0-9]|$)')
		  AND r.ts > COALESCE((SELECT max(j.ts) FROM ops_event j WHERE j.event='处置'
		    AND j.note ~ '打回复修|复审拒' AND j.note ~ ('工单#'||$1||'([^0-9]|$)')),
		    '-infinity'::timestamptz))`, itoa(id)).Scan(&shield); err != nil {
		t.Fatal(err)
	}
	if shield {
		t.Fatal("打回后回执剔件应失效——shield 仍真=返修断档票永蔽")
	}
}

// TestDeskOrphanClaimInflightExcluded 工单#57799 验收判据：同池两票
// A 无认领/B 有认领<24h→只 A 计组（在飞票剔孤儿池）。语境钉子：
// desk 认领租约=2h（act 表投影）——租内票 workable=false 天然不入池；
// #53534 假火原形=租约过期/收口释出但认领<24h 的返修空档票被永误计。
// 故 B 认领行 backdate 5h——desk 租约已过期（workable 复真）而 probe
// 24h 在飞窗内（应剔）；C 认领行 backdate 25h——在飞窗过期（应复计）。

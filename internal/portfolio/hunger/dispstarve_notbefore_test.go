package hunger

// dispstarve_notbefore_test.go —— 时间锁票 not-before 语义锚（工单#52386/
// fin_0298）：
// ①自载 not-before=明日 证票超龄→dispatchable IS NOT TRUE+哨不计龄零升件；
// ②自载 not-before=昨日 证票超龄→dispatchable true+哨照升（到期即复派）；
// ③无键票+后续绑行补载 not-before=明日→锁生效（补载径——append-only
//   不改原文，rel 绑行最新键赢）；
// ④补载键覆盖自载键（时序即优先级——后写赢）；
// ⑤畸形合法形日期字典序不瘫面（2026-13-45 滞留 backlog 显形非全视图报错）。

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func seedNbTicket(t *testing.T, pool *pgxpool.Pool, noteTail string, ageHours float64) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('自我','工单','', $1, now()-make_interval(hours=>$2)) RETURNING id`,
		"工单/nb-anchor-"+strconv.FormatInt(time.Now().UnixNano(), 36)+": 级=P2 时间锁锚测——证=fixture-52386 "+noteTail, ageHours).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func nbDeskRow(t *testing.T, pool *pgxpool.Pool, id int64) (disp *bool, nb *string) {
	t.Helper()
	if err := pool.QueryRow(context.Background(),
		`SELECT dispatchable, not_before FROM ops_ticket_desk WHERE id=$1`, id).
		Scan(&disp, &nb); err != nil {
		t.Fatal(err)
	}
	return disp, nb
}

func nbEscMentions(t *testing.T, pool *pgxpool.Pool, id int64) bool {
	t.Helper()
	rows := dispEscRows(t, pool)
	token := "#" + strconv.FormatInt(id, 10)
	for _, n := range rows {
		if strings.Contains(n, token) {
			return true
		}
	}
	return false
}

func TestDeskNotBefore(t *testing.T) {
	s, pool, _ := dispstarveFixture(t)
	ctx := context.Background()
	tomorrow := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")

	// ① 自载明日键超龄票——锁：dispatchable IS NOT TRUE
	lockID := seedNbTicket(t, pool, "not-before="+tomorrow, 5)
	disp, nb := nbDeskRow(t, pool, lockID)
	if disp != nil && *disp {
		t.Fatalf("①时间锁票 dispatchable=true 应锁（nb=%v）", nb)
	}
	if nb == nil || *nb != tomorrow {
		t.Fatalf("①not_before 投影=%v 应为 %s", nb, tomorrow)
	}

	// ② 自载昨日键超龄票——到期：dispatchable true
	openID := seedNbTicket(t, pool, "not-before="+yesterday, 5)
	disp2, _ := nbDeskRow(t, pool, openID)
	if disp2 == nil || !*disp2 {
		t.Fatalf("②到期票 dispatchable=%v 应 true", disp2)
	}

	// ③ 无键票+绑行补载明日键——锁生效
	plainID := seedNbTicket(t, pool, "", 5)
	if d, _ := nbDeskRow(t, pool, plainID); d == nil || !*d {
		t.Fatalf("③补载前应为 dispatchable true")
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES('施工席','处置','',$1)`,
		"工单#"+strconv.FormatInt(plainID, 10)+" 时间锁补载 not-before="+tomorrow+"——待外部结算"); err != nil {
		t.Fatal(err)
	}
	if d, nb3 := nbDeskRow(t, pool, plainID); d != nil && *d {
		t.Fatalf("③补载后仍 dispatchable=true（nb=%v）", nb3)
	}

	// ④ 补载键覆盖自载键——自载昨日+补载明日=锁（后写赢）
	overID := seedNbTicket(t, pool, "not-before="+yesterday, 5)
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES('施工席','处置','',$1)`,
		"工单#"+strconv.FormatInt(overID, 10)+" 延期 not-before="+tomorrow); err != nil {
		t.Fatal(err)
	}
	if d, nb4 := nbDeskRow(t, pool, overID); d != nil && *d {
		t.Fatalf("④补载覆盖未生效 dispatchable=true（nb=%v）", nb4)
	} else if nb4 == nil || *nb4 != tomorrow {
		t.Fatalf("④生效键=%v 应为补载 %s（后写赢）", nb4, tomorrow)
	}

	// ⑤ 畸形合法形日期——字典序不瘫面：票滞留且全视图查询零报错
	badID := seedNbTicket(t, pool, "not-before=2026-13-45", 5)
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_ticket_desk`).Scan(&n); err != nil {
		t.Fatalf("⑤畸形键全视图查询报错（应字典序不瘫）: %v", err)
	}
	if d, _ := nbDeskRow(t, pool, badID); d != nil && *d {
		t.Fatalf("⑤畸形未来序键应滞留 dispatchable IS NOT TRUE")
	}

	// 哨面——①③④锁票不计龄零升件，②到期票照升
	if err := s.ProbeDispatchStarve(ctx); err != nil {
		t.Fatal(err)
	}
	if nbEscMentions(t, pool, lockID) {
		t.Fatalf("哨面对锁票 #%d 计龄误报", lockID)
	}
	if nbEscMentions(t, pool, plainID) || nbEscMentions(t, pool, overID) {
		t.Fatalf("哨面对补载锁票计龄误报")
	}
	if !nbEscMentions(t, pool, openID) {
		t.Fatalf("哨面对到期票 #%d 未计龄——应照升", openID)
	}
}

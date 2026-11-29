// econ.go —— T-0314 经济案 digest O 群推（日拍首版不 LISTEN——fin_econ_lesson
// pending 龄闸批推【播报】；龄闸=业主令 2026-11-29：遥测件龄超才响，免待办
// 误读——pending>0 即推会把机器自裁队列读成业主待办，最老 pending 超 48h
// 才响=决策席掉队真信号；发败=上抛不落锚不重推、关态=只 log；
// venue_req 同款 sender/chatID/on 装配）。
package notify

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// econAgeGate 龄闸阈 48h（业主令 2026-11-29 钉值——决判批拍正常节奏内
// 不扰业主；fin_0218 pending 积压 TTL48h 判词同阈在案）。
const econAgeGate = 48 * time.Hour

// Econ 经济案 digest 件（SG o-core 读本地 fin_econ_lesson——跨写零径只读+推）。
type Econ struct {
	pool   *pgxpool.Pool
	cli    Sender
	chatID func() string
	on     func() bool
	now    func() time.Time
}

func NewEcon(pool *pgxpool.Pool, cli Sender, chatID func() string, on func() bool) *Econ {
	return &Econ{pool: pool, cli: cli, chatID: chatID, on: on, now: time.Now}
}

// Scan 一拍（日拍 ticker 装配——龄闸：pending 最老 ts 超 48h 才推
// 【播报】队列深度行；零 pending/龄未超/关态零推）。
func (e *Econ) Scan(ctx context.Context) error {
	var total int
	var oldest *time.Time
	err := e.pool.QueryRow(ctx, `SELECT count(*),min(ts) FROM fin_econ_lesson
		WHERE status='pending'`).Scan(&total, &oldest)
	if err != nil {
		return err
	}
	if total == 0 || oldest == nil {
		return nil
	}
	age := e.now().Sub(*oldest)
	if age <= econAgeGate {
		return nil // 龄内=机器自裁队列正常节奏——遥测不穿待办衣裳
	}
	msg := fmt.Sprintf("【播报】经济案队列 %d 件·最老 %.1fh——机器自裁队列非待办（龄超时=决策席掉队）",
		total, age.Hours())
	if e.on == nil || !e.on() {
		return nil
	}
	_, err = e.cli.SendText(ctx, e.chatID(), msg)
	return err
}

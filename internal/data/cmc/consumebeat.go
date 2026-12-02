// consumebeat.go —— REST 消费腿龄心跳+超龄升件（O-54609 消费侧钦定端）。
// 「空仓=陈旧」观察面陷阱根修:fin_cmc_positions max(fetched_at) 在 venue
// 空仓态冻结（空仓幂等不重碑——末行 qty=0 墓碑即冻结点），审计拿表龄当
// 活度探针即误判断供（54609 实证：表龄 32d 而 prices/acct 秒级鲜活、
// upstream CLOSE_TRADE 在案=真空仓非断供）。心跳量表行每拍载三腿消费龄
// +仓表龄+ws 龄：消费龄鲜+表龄旧=真空仓可判；腿龄超 stale 升件（断流，
// 同窗 24h 至多一行不暴）。写径 ops_event append-only。
package cmc

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ConsumeStaleDef——腿龄超阈升件缺省（5min 拍×6 连续失=真实死非瞬断;
// ws_guard 10min 断流告警同族更宽一档）。
const ConsumeStaleDef = 30 * time.Minute

const (
	consumeBeatSeat   = "cmc"
	consumeBeatTicket = "cmc_consume_age"
	consumeEscScope   = "cmc REST 消费"
)

// consumeLegs——REST 采集腿册（Poll 成功=消费,返回行数无关——空仓空史=合法零行）。
var consumeLegs = []string{"prices", "account", "history"}

type ConsumeBeat struct {
	stale   time.Duration
	lastOK  map[string]time.Time
	now     func() time.Time // 测试注入时钟
	startAt time.Time
}

func NewConsumeBeat(stale time.Duration) *ConsumeBeat {
	if stale <= 0 {
		stale = ConsumeStaleDef
	}
	return &ConsumeBeat{stale: stale, lastOK: make(map[string]time.Time), now: time.Now, startAt: time.Now()}
}

// OK——腿 Poll 成功打点（败不打,龄自然攀至阈升件）。
func (b *ConsumeBeat) OK(leg string) { b.lastOK[leg] = b.now() }

// age——腿龄：未成功过=自检创建起计（起点即真龄上界,无凭据不虚造更短龄）。
func (b *ConsumeBeat) age(leg string, now time.Time) time.Duration {
	if t, ok := b.lastOK[leg]; ok {
		return now.Sub(t)
	}
	return now.Sub(b.startAt)
}

func durStr(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	return d.Round(time.Second).String()
}

// Beat——每轮 poll 尾拍:落量表行(活性线)+逐腿龄超阈升件。ws 可 nil
// （cmc.ws_disabled 面——龄段如实注 ws_off）。写败只 log 不暴（心跳自身
// 败情已由「行缺席」表达——结构性限度同 price_alert 自报静默退）。
func (b *ConsumeBeat) Beat(ctx context.Context, pool *pgxpool.Pool, ws *WsClient) {
	now := b.now()
	wsAge, wsHealth, wsQty := "ws_off", false, 0.0
	if ws != nil {
		wsHealth = ws.IsHealthy()
		wsAge = durStr(ws.LastType6Age())
		wsQty = ws.LiveState().Qty
	}
	// 仓表龄=观察面陷阱消解锚（审计同一行直读「消费龄鲜+表龄旧=空仓」判式）。
	var posMax *time.Time
	if err := pool.QueryRow(ctx, `SELECT max(fetched_at) FROM fin_cmc_positions`).Scan(&posMax); err != nil {
		log.Printf("[cmc-beat] 仓表龄读败: %v", err)
	}
	posAge := "never"
	if posMax != nil {
		posAge = durStr(now.Sub(*posMax))
	}
	note := fmt.Sprintf("消费龄 prices=%s account=%s history=%s ws_type6=%s healthy=%v 仓qty=%.2f 仓表龄=%s",
		durStr(b.age("prices", now)), durStr(b.age("account", now)), durStr(b.age("history", now)),
		wsAge, wsHealth, wsQty, posAge)
	if _, err := pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES($1,'量表',$2,$3)`, consumeBeatSeat, consumeBeatTicket, note); err != nil {
		log.Printf("[cmc-beat] 量表行写败: %v", err)
	}
	for _, leg := range consumeLegs {
		age := b.age(leg, now)
		if age <= b.stale {
			continue
		}
		prefix := fmt.Sprintf("cmc REST 消费腿 %s 龄超阈", leg)
		escNote := fmt.Sprintf("%s（龄 %s>阈 %s——prices/acct 鲜活则本腿独死）", prefix, durStr(age), b.stale)
		if _, err := pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note,esc_class,esc_scope)
			SELECT $1,'升件',$2,$3,'断流',$4
			WHERE NOT EXISTS (SELECT 1 FROM ops_event
				WHERE event='升件' AND ticket=$2 AND note LIKE $5 AND ts>now()-interval '24 hours')`,
			consumeBeatSeat, consumeBeatTicket, escNote, consumeEscScope, prefix+"%"); err != nil {
			log.Printf("[cmc-beat] 升件行写败（静默退——升件不能再升）: %v", err)
		}
	}
}

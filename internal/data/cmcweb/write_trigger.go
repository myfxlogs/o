// write_trigger.go —— WriteDesk 条件单面（O-54615）：triggerPrice/expiresAt
// 可选入参→state='armed' 台账行+内嵌监控拍触发执行同域化。
//
// 触发语义方向机读（设计 §0.5 实据#2——成交价方向钦定）：
//
//	mode=open(Sell)  → bid≥triggerPrice（空开吃 bid）
//	mode=close(Buy)  → ask≤triggerPrice（平空吃 ask）
//
// 触发价源=fin_cmc_prices 最新行（空腿兜底链:open=bid→mid→ask,
// close=ask→mid→bid）;价龄>5min=采集腿死 fail-closed 不触发记量表行。
// armed 期同向唯一（partial unique index direction+mode 物理闸）;
// 改价禁=cancel+重 armed（状态机纯洁）;armed→cancelled 仅人工 POST。
// 野生触发器禁再建——本件=野生 nohup 件（cmc-l3-debut 过渡件）墓志铭。
package cmcweb

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"
)

const (
	triggerEvery     = 45 * time.Second  // 监控拍缺省（cmc.write.trigger_interval_sec 可改 30~60s）
	triggerPriceMax  = 300 * time.Second // 价龄闸 fail-closed（采集腿死不触发）
	triggerBeatEvery = 10 * time.Minute  // armed 心跳/陈价量表节流（量表不暴刷）
	triggerArmTTL    = 24 * time.Hour    // expiresAt 缺省
)

// armedRow 监控扫表行。
type armedRow struct {
	IntentID, Direction, Mode, CloseOrderID string
	Quantity, TriggerPrice                  float64
	ExpiresAt                               time.Time
}

// pickPx 触发取价（空腿兜底链——方向语义钦定不猜）。
func pickPx(mode string, bid, mid, ask float64) (float64, bool) {
	legs := [3]float64{bid, mid, ask}
	if mode == "close" {
		legs = [3]float64{ask, mid, bid}
	}
	for _, p := range legs {
		if p > 0 {
			return p, true
		}
	}
	return 0, false
}

// triggerHit 触发判——open=bid 侧≥,close=ask 侧≤。
func triggerHit(mode string, px, trig float64) bool {
	if mode == "close" {
		return px <= trig
	}
	return px >= trig
}

// serveCancel POST /write/cancel {intentId}——armed→cancelled 人工径
// （幂等:已 cancelled 重报同状不炸;非 armed 态=拒动报现态）。
func (d *WriteDesk) serveCancel(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	var in struct {
		IntentID string `json:"intentId"`
	}
	dec := json.NewDecoder(req.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || in.IntentID == "" {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "rejected", "detail": "intentId 缺"})
		return
	}
	tag, err := d.pool.Exec(req.Context(), `UPDATE fin_cmc_write_intent
		SET state='cancelled',detail=COALESCE(detail,'')||';人工cancel',updated_at=now()
		WHERE intent_id=$1 AND state='armed'`, in.IntentID)
	if err != nil {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "error", "detail": err.Error()})
		return
	}
	if tag.RowsAffected() > 0 {
		d.noteWrite(req.Context(), fmt.Sprintf("intent=%s armed→cancelled（人工径）", in.IntentID))
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "cancelled"})
		return
	}
	var st string
	if err := d.pool.QueryRow(req.Context(),
		`SELECT state FROM fin_cmc_write_intent WHERE intent_id=$1`, in.IntentID).Scan(&st); err != nil {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "not_found"})
		return
	}
	if st == "cancelled" {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "cancelled", "detail": "幂等重报——已 cancelled"})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "not_armed", "detail": "现态=" + st})
}

// arm 条件单落账——基础机闸+同向唯一;expires 缺省+24h。
// close 模式 closeOrderId 必携（触发时 requestedOrderIdsToClose 归因字段）;
// 空仓净量校验延迟至触发拍（armed 期仓面可变,现在判无义）。
func (d *WriteDesk) arm(ctx context.Context, in WriteIntent) WriteResult {
	if in.TriggerPrice <= 0 {
		return WriteResult{Status: "rejected", Detail: "triggerPrice 须>0"}
	}
	exp := d.now().Add(triggerArmTTL)
	if in.ExpiresAt != "" {
		t, err := time.Parse(time.RFC3339, in.ExpiresAt)
		if err != nil {
			return WriteResult{Status: "rejected", Detail: "expiresAt RFC3339 解析: " + err.Error()}
		}
		exp = t
	}
	if err := validateArm(in, d.maxUnits); err != nil {
		return WriteResult{Status: "rejected", Detail: "参数机闸: " + err.Error()}
	}
	if _, err := d.pool.Exec(ctx, `INSERT INTO fin_cmc_write_intent
		(intent_id,direction,quantity,mode,close_order_id,state,trigger_price,expires_at)
		VALUES ($1,$2,$3,$4,$5,'armed',$6,$7)`,
		in.IntentID, in.Direction, in.Quantity, in.Mode,
		nullStr(in.CloseOrderID), in.TriggerPrice, exp); err != nil {
		return WriteResult{Status: "rejected", Detail: "armed 落账败（同向 armed 唯一∨intent_id 撞键）: " + err.Error()}
	}
	d.noteWrite(ctx, fmt.Sprintf("intent=%s armed mode=%s dir=%s qty=%.0f trigger=%.4f expires=%s",
		in.IntentID, in.Mode, in.Direction, in.Quantity, in.TriggerPrice, exp.UTC().Format(time.RFC3339)))
	return WriteResult{Status: "armed", Detail: fmt.Sprintf("trigger=%.4f expires=%s", in.TriggerPrice, exp.UTC().Format(time.RFC3339))}
}

// TriggerLoop 条件单监控拍（内嵌——野生触发器禁外置）：
// armed 集扫→过期翻 expired→价龄闸→逐条触发判→fireArmed 走现成执行链。
// 量表心跳 armed/stale 各 10min 节流——armed 态可观测不暴刷。
func (d *WriteDesk) TriggerLoop(ctx context.Context) {
	beat := map[string]time.Time{} // intentId|stale → 末次量表戳（节流面）
	tick := func() {
		d.tickArmed(ctx, beat)
	}
	tick()
	iv := triggerEvery
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(iv): // sched-exempt-ok：条件单监控拍=期界等待环（armed 触发判须定时重评,价源=PG 行非 WS 事件——paramIntakeLoop 慢拍同型豁免先例）
			if v := d.cfgFloat(ctx, "cmc.write.trigger_interval_sec"); v >= 30 && v <= 60 {
				iv = time.Duration(v) * time.Second
			}
			tick()
		}
	}
}

// cfgFloat app_config 读缝（WriteDesk 无 cfg.Client——pool 直读同 excell 径）。
func (d *WriteDesk) cfgFloat(ctx context.Context, key string) float64 {
	var v float64
	if err := d.pool.QueryRow(ctx,
		`SELECT (value#>>'{}')::float8 FROM app_config WHERE key=$1`, key).Scan(&v); err != nil {
		return 0
	}
	return v
}

// tickArmed 单拍：过期翻位→价源+龄闸→逐 armed 触发判。
func (d *WriteDesk) tickArmed(ctx context.Context, beat map[string]time.Time) {
	if n, err := d.pool.Exec(ctx, `UPDATE fin_cmc_write_intent
		SET state='expired',detail=COALESCE(detail,'')||';expires_at到点未触发',updated_at=now()
		WHERE state='armed' AND expires_at<now()`); err == nil && n.RowsAffected() > 0 {
		d.noteWrite(ctx, fmt.Sprintf("armed 过期翻位 %d 笔（不执行落账）", n.RowsAffected()))
	}
	rows, err := d.pool.Query(ctx, `SELECT intent_id,direction,quantity,mode,
		COALESCE(close_order_id,''),trigger_price,expires_at FROM fin_cmc_write_intent
		WHERE state='armed' ORDER BY created_at`)
	if err != nil {
		log.Printf("[cmcweb-trigger] armed 扫表败: %v", err)
		return
	}
	var arms []armedRow
	for rows.Next() {
		var a armedRow
		if err := rows.Scan(&a.IntentID, &a.Direction, &a.Quantity, &a.Mode,
			&a.CloseOrderID, &a.TriggerPrice, &a.ExpiresAt); err == nil {
			arms = append(arms, a)
		}
	}
	rows.Close()
	if len(arms) == 0 {
		return
	}
	var bid, mid, ask float64
	var fetchedAt time.Time
	if err := d.pool.QueryRow(ctx, `SELECT COALESCE(bid_price,0),COALESCE(mid_price,0),
		COALESCE(ask_price,0),fetched_at FROM fin_cmc_prices
		WHERE instrument_id=$1 ORDER BY fetched_at DESC LIMIT 1`,
		writeInstrument).Scan(&bid, &mid, &ask, &fetchedAt); err != nil {
		d.beatNote(ctx, beat, "stale", fmt.Sprintf("armed 价源读败 fail-closed 不触发: %v", err))
		return
	}
	if age := time.Since(fetchedAt); age > triggerPriceMax {
		d.beatNote(ctx, beat, "stale", fmt.Sprintf("armed 价龄 %.0fs>300s fail-closed 不触发（采集腿死疑）", age.Seconds()))
		return
	}
	for _, a := range arms {
		px, ok := pickPx(a.Mode, bid, mid, ask)
		if !ok {
			d.beatNote(ctx, beat, "stale", "armed 价腿全空 fail-closed 不触发")
			return
		}
		in := WriteIntent{IntentID: a.IntentID, Direction: a.Direction,
			Quantity: a.Quantity, Mode: a.Mode, CloseOrderID: a.CloseOrderID}
		if triggerHit(a.Mode, px, a.TriggerPrice) {
			d.noteWrite(ctx, fmt.Sprintf("intent=%s TRIGGER px=%.4f≥|≤%.4f（mode=%s）——走执行全链",
				a.IntentID, px, a.TriggerPrice, a.Mode))
			d.fireArmed(ctx, in)
			continue
		}
		d.beatNote(ctx, beat, a.IntentID, fmt.Sprintf(
			"armed_beat intent=%s mode=%s dir=%s qty=%.0f trigger=%.4f px=%.4f age_s=%.0f",
			a.IntentID, a.Mode, a.Direction, a.Quantity, a.TriggerPrice, px, time.Since(fetchedAt).Seconds()))
	}
}

// beatNote 节流量表（同 key 10min 内不重写;beat=nil 直写不节流）。
func (d *WriteDesk) beatNote(ctx context.Context, beat map[string]time.Time, key, note string) {
	if beat == nil {
		d.noteWrite(ctx, note)
		return
	}
	if d.now().Sub(beat[key]) < triggerBeatEvery {
		return
	}
	beat[key] = d.now()
	d.noteWrite(ctx, note)
}

// fireArmed 触发执行——CAS armed→submitted 认领（单飞防重）→闸序
// 全链（活性三闸/throttle→pre-snap→参数机闸→attempt/verdict/finish
// 现成尾链）;闸未过=留 armed 下拍重评（expires 界内）。
func (d *WriteDesk) fireArmed(ctx context.Context, in WriteIntent) {
	if locked, why := d.locked(ctx); locked {
		d.beatNote(ctx, nil, "", fmt.Sprintf("intent=%s 触发但全局闭锁（%s）——留 armed 待人工", in.IntentID, why))
		return
	}
	if err := d.livenessGates(); err != nil {
		d.noteWrite(ctx, fmt.Sprintf("intent=%s 触发但活性闸未过（%s）——留 armed 下拍重评", in.IntentID, err))
		return
	}
	if err := d.throttleCheck(ctx); err != nil {
		return // 节奏闸=瞬态——下拍自然重评,不记行
	}
	tag, err := d.pool.Exec(ctx, `UPDATE fin_cmc_write_intent
		SET state='submitted',updated_at=now() WHERE intent_id=$1 AND state='armed'`, in.IntentID)
	if err != nil || tag.RowsAffected() == 0 {
		return // 他径已认领/翻位——不重入
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	preRaw, shortNet, err := d.posFn(ctx)
	if err != nil {
		d.finish(ctx, in, WriteResult{Status: "failed", Detail: "触发时 pre-snap 败 fail-closed: " + err.Error()}, "")
		return
	}
	// 三面证据链对齐 execute 直单：触发时 pre-snap 必落 pre_snap 列——
	// armed INSERT 时仓面未定不能预写,触发拍 CAS 后补写（复审#57912④）。
	if _, err := d.pool.Exec(ctx, `UPDATE fin_cmc_write_intent SET pre_snap=$1
		WHERE intent_id=$2`, preRaw, in.IntentID); err != nil {
		d.finish(ctx, in, WriteResult{Status: "failed", Detail: "触发时 pre_snap 落账败 fail-closed: " + err.Error()}, "")
		return
	}
	if err := validateIntent(in, shortNet, d.maxUnits); err != nil {
		d.finish(ctx, in, WriteResult{Status: "failed", Detail: "触发时参数机闸: " + err.Error()}, "")
		return
	}
	res, post := d.attempt(ctx, in, preRaw)
	if res.Status == "retryable" {
		res, post = d.attempt(ctx, in, preRaw)
		res.Detail = "重试后: " + res.Detail
	}
	d.finish(ctx, in, res, post)
}

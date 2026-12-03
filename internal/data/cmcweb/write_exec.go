// write_exec.go —— 写面执行流+HTTP 端点（O-54612 拆件——行棘轮同业归位）：
// serveIntent/只读 serveProbe 路由 + execute 闸序链 + attempt/verdict 三段式
// 仲裁 + finish 终态落账——哑执行臂,零策略判断。
package cmcweb

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
)

// ServeHTTP /write/ 路由（intent 单端点+probe 自检端点）。
func (d *WriteDesk) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	switch req.URL.Path {
	case "/write/intent":
		d.serveIntent(w, req)
	case "/write/cancel":
		d.serveCancel(w, req)
	case "/write/probe":
		d.serveProbe(w, req)
	default:
		http.Error(w, "写面端点白名单外", http.StatusNotFound)
	}
}

// serveProbe POST /write/probe——纯只读活性探针（O-59182 钱径根修）。
//
// 历史翻案:本端点曾发 warmup:true 到 orders 并宣称「官方零成本探针」——
// 证伪:2026-12-02 12:04 同源 warmup 请求 O2-G7-C93CF8 真成交 Sell 2500
// 并留仓（ops_event#56117/#58987）;qty=1 未成交只是 LessThanMinimum 拒单
// 的偶然,拒单阈值不是安全边界。
//
// 现行契约:活性三闸+节奏闸照旧 fail-closed;唯一外呼=positions GET 只读
// 活性证据（不据此做任何交易动作）;任何路径零 orders POST——health 败
// 即拒,禁为「探活」降级到写径。
func (d *WriteDesk) serveProbe(w http.ResponseWriter, req *http.Request) {
	ctx := req.Context()
	w.Header().Set("Content-Type", "application/json")
	res := map[string]any{
		"status":   "probe",
		"readOnly": true,
		"wsAlive":  d.browser.WSAlive(),
		"jwtAgeS":  d.browser.AppJWTAge().Seconds(),
	}
	if err := d.livenessGates(); err != nil {
		res["status"], res["healthz"], res["detail"] = "rejected", "sick", err.Error()
		_ = json.NewEncoder(w).Encode(res)
		return
	}
	res["healthz"] = "ok"
	if err := d.throttleCheck(ctx); err != nil {
		res["status"], res["detail"] = "rejected", err.Error()
		_ = json.NewEncoder(w).Encode(res)
		return
	}
	raw, net, err := d.posFn(ctx)
	if err != nil {
		res["status"] = "probe_err"
		res["detail"] = "positions 只读活性读败 fail-closed: " + err.Error()
		_ = json.NewEncoder(w).Encode(res)
		return
	}
	res["positions"] = map[string]any{"net": net, "raw": raw}
	_ = json.NewEncoder(w).Encode(res)
	d.noteWrite(ctx, fmt.Sprintf("probe(只读) wsAlive=%v jwtAge=%.1fs positionsNet=%.0f",
		res["wsAlive"], res["jwtAgeS"], net))
}

// serveIntent POST /write/intent——写面主端点:闸序 fail-closed 全过→
// 台账行→pre-snap→POST→post-snap→diff 仲裁→终态落账;歧态势即全局闭锁。
func (d *WriteDesk) serveIntent(w http.ResponseWriter, req *http.Request) {
	ctx := req.Context()
	w.Header().Set("Content-Type", "application/json")
	var in WriteIntent
	dec := json.NewDecoder(req.Body)
	dec.DisallowUnknownFields() // 字段名漂移=静默吞退化执行（probe-1 误成交 canon——写面入参全字段机读拒未知键）
	if err := dec.Decode(&in); err != nil {
		_ = json.NewEncoder(w).Encode(WriteResult{Status: "rejected", Detail: "body 解析: " + err.Error()})
		return
	}
	// O-54615：条件单域=triggerPrice≠0∨expiresAt 非空——负 triggerPrice/裸
	// expiresAt=坏条件单 fail-closed 走 arm 拒,禁静默退化市价即成交（复审#57912②）。
	if in.TriggerPrice != 0 || in.ExpiresAt != "" {
		_ = json.NewEncoder(w).Encode(d.arm(ctx, in))
		return
	}
	res := d.execute(ctx, in)
	_ = json.NewEncoder(w).Encode(res)
}

// execute 写面主流程——闸序:闭锁→活性三闸→节奏闸→pre-snap(参数闸需空仓实量)
// →参数闸→台账行(intent_id 唯一=in-flight 跨重启锁)→POST→post-snap diff→终态。
func (d *WriteDesk) execute(ctx context.Context, in WriteIntent) WriteResult {
	if locked, why := d.locked(ctx); locked {
		return WriteResult{Status: "rejected", Detail: "全局闭锁: " + why}
	}
	if err := d.livenessGates(); err != nil {
		return WriteResult{Status: "rejected", Detail: err.Error()}
	}
	if err := d.throttleCheck(ctx); err != nil {
		return WriteResult{Status: "rejected", Detail: err.Error()}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	preRaw, shortNet, err := d.posFn(ctx)
	if err != nil {
		return WriteResult{Status: "rejected", Detail: "pre-snap 败 fail-closed: " + err.Error()}
	}
	if err := validateIntent(in, shortNet, d.maxUnits); err != nil {
		return WriteResult{Status: "rejected", Detail: "参数机闸: " + err.Error()}
	}
	// in-flight 跨重启锁:intent_id 唯一约束——同键重入物理拒;撞键=重复入禁执行。
	if _, err := d.pool.Exec(ctx, `INSERT INTO fin_cmc_write_intent
		(intent_id,direction,quantity,mode,close_order_id,state,pre_snap) VALUES ($1,$2,$3,$4,$5,'submitted',$6)`,
		in.IntentID, in.Direction, in.Quantity, in.Mode, nullStr(in.CloseOrderID), preRaw); err != nil {
		return WriteResult{Status: "rejected", Detail: "intent_id 撞键/台账写败（同键物理拒重入）: " + err.Error()}
	}
	res, post := d.attempt(ctx, in, preRaw)
	if res.Status == "retryable" {
		res, post = d.attempt(ctx, in, preRaw) // 同 intent_id 至多一次——再歧即 ambiguous
		res.Detail = "重试后: " + res.Detail
	}
	d.finish(ctx, in, res, post)
	return res
}

// attempt 单次 POST 投递+快照仲裁（返 verdict+postSnap 供台账落三面证据）。
func (d *WriteDesk) attempt(ctx context.Context, in WriteIntent, preRaw string) (WriteResult, string) {
	body := fmt.Sprintf(`{"transactionId":"%s","productType":"CFD","instrumentId":"%s",`+
		`"orderType":"Market","orderDirection":"%s","orderQuantity":"%s","quantityBase":"Units"`,
		newUUID(), writeInstrument, in.Direction, trimQty(in.Quantity))
	if in.Mode == "close" {
		body += fmt.Sprintf(`,"requestedOrderIdsToClose":["%s"]`, in.CloseOrderID)
	}
	body += "}"
	respBody, status, fetchErr := d.postFn(ctx,
		fmt.Sprintf("https://connectapi.cmcmarkets.com/v3/accounts/%d/orders", d.accountID),
		d.browser.AppJWT(), body)
	return d.verdict(ctx, in, preRaw, status, respBody, fetchErr)
}

// verdict §2.4 歧义处置表机械实现——响应×快照 diff 真值表,不猜。
func (d *WriteDesk) verdict(ctx context.Context, in WriteIntent, preRaw string,
	status int, respBody string, fetchErr error) (WriteResult, string) {
	expected := in.Quantity
	if in.Mode == "close" {
		expected = -in.Quantity
	}
	// post-snap:固定延迟后抓（WS type6 推送+REST 记账落地窗）。
	d.sleep(writeSnapSettle)
	postRaw, postNet, postErr := d.posFn(ctx)
	preNet := shortNetOf(preRaw)
	snapOK := postErr == nil
	diffOK := snapOK && posDiffMatch(preNet, postNet, expected)
	zeroDiff := snapOK && posDiffMatch(preNet, postNet, 0)

	var or orderResp
	respOK := json.Unmarshal([]byte(respBody), &or) == nil
	switch {
	case postErr != nil:
		return WriteResult{Status: "ambiguous", Detail: "post-snap 败: " + postErr.Error()}, postRaw
	case fetchErr == nil && status == 202 && respOK && or.Order.OrderStatus == "Filled" && diffOK:
		return WriteResult{Status: "confirmed", OrderID: or.Order.OrderID,
			FilledVWAP: parseFloat(or.Order.FilledVWAP)}, postRaw
	case fetchErr == nil && status == 202 && respOK && or.Order.OrderStatus == "Filled" && !diffOK:
		return WriteResult{Status: "ambiguous", OrderID: or.Order.OrderID,
			Detail: "响应 Filled 但仓面 diff 不符（响应↔快照矛盾——禁信任何一方）"}, postRaw
	case fetchErr == nil && status >= 400 && zeroDiff:
		return WriteResult{Status: "failed", Detail: fmt.Sprintf("业务拒 http=%d: %s", status, respBody)}, postRaw
	case fetchErr != nil && zeroDiff:
		return WriteResult{Status: "retryable", Detail: "传输败+仓面零变——同 intent_id 可重试一次"}, postRaw
	case fetchErr != nil && diffOK:
		return WriteResult{Status: "confirmed", OrderID: or.Order.OrderID,
			Detail: "传输败但仓面 diff 匹配（执行成功回执丢失）", FilledVWAP: parseFloat(or.Order.FilledVWAP)}, postRaw
	default:
		return WriteResult{Status: "ambiguous", Detail: fmt.Sprintf(
			"未列情形 http=%d fetchErr=%v diffOK=%v——歧义处置表外行即死锁", status, fetchErr, diffOK)}, postRaw
	}
}

// finish 终态落账+ambiguous 全局闭锁（歧态势唯一出路=人工对账解锁）。
func (d *WriteDesk) finish(ctx context.Context, in WriteIntent, res WriteResult, post string) {
	if _, err := d.pool.Exec(ctx, `UPDATE fin_cmc_write_intent SET state=$1,order_id=$2,
		filled_vwap=$3,post_snap=$4,detail=$5,updated_at=now() WHERE intent_id=$6`,
		res.Status, nullStr(res.OrderID), res.FilledVWAP, nullStr(post), res.Detail, in.IntentID); err != nil {
		log.Printf("[cmcweb-write] intent 终态落账败: %v", err)
	}
	_, _ = d.pool.Exec(ctx, `UPDATE fin_cmc_write_state SET last_write_at=now(),updated_at=now() WHERE id=1`)
	d.noteWrite(ctx, fmt.Sprintf("intent=%s mode=%s dir=%s qty=%.0f→%s order=%s vwap=%.4f %s",
		in.IntentID, in.Mode, in.Direction, in.Quantity, res.Status, res.OrderID, res.FilledVWAP, res.Detail))
	if res.Status == "ambiguous" {
		d.lockdown(ctx, fmt.Sprintf("intent=%s 歧态势（%s）——禁补单,人工对账后 UPDATE fin_cmc_write_state 解锁",
			in.IntentID, res.Detail))
	}
}

// noteWrite 台账可见行（ops_event 量表——写操作全痕,审计账非业绩账）。
func (d *WriteDesk) noteWrite(ctx context.Context, note string) {
	if _, err := d.pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('cmcweb','量表','cmc_write',$1)`, note); err != nil {
		log.Printf("[cmcweb-write] 量表行写败: %v", err)
	}
}

// newUUID transactionId（审计锚非幂等键——服务端记忆=零实据#3;crypto/rand v4）。
func newUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

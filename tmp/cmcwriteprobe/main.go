// cmcwriteprobe —— O-54612 L0/L1/L2 写面实证工具：CDP 附着运行中浏览器
// （DevToolsActivePort→remote allocator→既有 page target——单会话制不启
// 第二实例），与 WriteDesk 同协议形 POST /v3/orders+positions diff 三面
// 证据落 ops_event。临时实证件——生产写面=deployed /write/* 端点。
//
// O-59182 翻案：l1 的 warmup:true 曾被当零成本探针，实证会真成交并留仓
// （2026-12-02 O2-G7-C93CF8 Sell 2500；ops_event#56117/#58987）——本工具
// 已废 l1 写径；只读活性请用 positions。l0/open/close 是实弹写径，非探针。
//
// 用法（o-cmcweb 容器内）:
//
//	cmcwriteprobe -action jwtwait|positions|l0|open|close -qty 2500 -closeoid O2-..
//	PG_DSN=postgres://o:o@o-postgres:5432/o → ops_event 落账（ticket=o54612_l*）
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	action   = flag.String("action", "positions", "jwtwait|positions|l0|open|close（l1 已废——warmup 会真成交）")
	portFile = flag.String("portfile", "/var/lib/cmcweb/profile/DevToolsActivePort", "CDP 端口文件")
	acct     = flag.Int64("acct", 38941616, "accountId")
	qty      = flag.Float64("qty", 2500, "units")
	closeID  = flag.String("closeoid", "", "close 归因 orderId")
	intent   = flag.String("intent", "", "intent_id（台账锚）")
)

var (
	jwtTok string
	jwtCh  = make(chan string, 4)
)

func main() {
	flag.Parse()
	ctx := context.Background()
	// DevToolsActivePort 动态读（watchdog 重启换端口——禁硬钉）。
	pf, err := os.ReadFile(*portFile)
	if err != nil {
		log.Fatalf("DevToolsActivePort: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(pf)), "\n")
	browserWS := fmt.Sprintf("ws://127.0.0.1:%s%s", strings.TrimSpace(lines[0]), strings.TrimSpace(lines[1]))
	allocCtx, cancel := chromedp.NewRemoteAllocator(ctx, browserWS)
	defer cancel()

	// /json/list 取既有 platform page target——零新建 tab（单会话制全寄生）。
	var tlist []struct {
		ID                   string `json:"id"`
		Type                 string `json:"type"`
		URL                  string `json:"url"`
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%s/json/list", strings.TrimSpace(lines[0])))
	if err != nil {
		log.Fatalf("json/list: %v", err)
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(&tlist); err != nil {
		log.Fatalf("json/list parse: %v", err)
	}
	tid := ""
	for _, t := range tlist {
		log.Printf("[probe] target: %s %s", t.Type, t.URL)
		if t.Type == "page" && strings.Contains(t.URL, "platform.cmcmarkets.com") {
			tid = t.ID
		}
	}
	if tid == "" {
		log.Fatal("platform page target 缺席")
	}
	// 禁 defer cancel——chromedp v0.13 ctx cancel 对附着 target 发
	// CloseTarget（杀 app 页实证:本工具两次退出各触发一次页死+看门狗
	// 自愈）。进程退出即 ws 断线=服务端 detach,零关页副作用。
	pctx, _ := chromedp.NewContext(allocCtx, chromedp.WithTargetID(target.ID(tid)))

	// JWT 捕获:network.Enable 于本 session→旁录 app WS auth 帧+REST 请求头。
	chromedp.ListenTarget(pctx, func(ev any) {
		switch e := ev.(type) {
		case *network.EventWebSocketFrameSent:
			if i := strings.Index(e.Response.PayloadData, `"token":"eyJ`); i >= 0 {
				tok := e.Response.PayloadData[i+9:]
				if j := strings.Index(tok, `"`); j > 0 {
					select {
					case jwtCh <- tok[:j]:
					default:
					}
				}
			}
		case *network.EventRequestWillBeSent:
			if !strings.Contains(e.Request.URL, "connectapi.cmcmarkets.com") {
				return
			}
			for k, v := range e.Request.Headers {
				if strings.EqualFold(k, "authorization") {
					if s, ok := v.(string); ok && strings.HasPrefix(s, "Bearer eyJ") {
						select {
						case jwtCh <- s[7:]:
						default:
						}
					}
				}
			}
		}
	})
	if err := chromedp.Run(pctx, network.Enable()); err != nil {
		log.Fatalf("network.Enable: %v", err)
	}
	jwtTok = waitJWT(pctx, *action != "jwtwait")
	log.Printf("[probe] JWT 捕获 len=%d", len(jwtTok))

	var note string
	switch *action {
	case "jwtwait":
		note = "JWT 供给链自证(仅捕获)"
	case "positions":
		raw, net := positions(pctx)
		note = fmt.Sprintf("positions 快照 net=%.0f raw_head=%.160s", net, raw)
	case "l0":
		// schema 拒单实证:orderQuantity 发 number 非字符串（协议钦定字符串形）。
		bad := fmt.Sprintf(`{"transactionId":"%s","productType":"CFD","instrumentId":"X-AFQUL","orderType":"Market","orderDirection":"Sell","orderQuantity":1,"quantityBase":"Units"}`, uuid())
		body, st, err := post(pctx, "orders", bad)
		note = fmt.Sprintf("L0 schema 拒单 http=%d err=%v body=%.300s", st, err, body)
	case "l1":
		// O-59182：warmup:true 已证会真成交留仓（O2-G7-C93CF8 Sell 2500）,
		// 拒单阈值非安全边界——本 action 物理拒发,只读活性改用 positions。
		log.Fatal("l1 已废：warmup:true 会真成交并留仓（O-59182）；只读活性请用 -action positions")
	case "open":
		note = roundTrip(pctx, "Sell", *qty, "")
	case "close":
		note = roundTrip(pctx, "Buy", *qty, *closeID)
	default:
		log.Fatalf("未知 action %s", *action)
	}
	log.Printf("[probe] %s", note)

	if dsn := os.Getenv("PG_DSN"); dsn != "" {
		pool, err := pgxpool.New(ctx, dsn)
		if err != nil {
			log.Fatalf("PG: %v", err)
		}
		defer pool.Close()
		if _, err := pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
			VALUES('外席','量表',$1,$2)`, "o54612_"+*action, note); err != nil {
			log.Fatalf("ops_event: %v", err)
		}
		log.Printf("[probe] 量表行落 ticket=o54612_%s", *action)
	}
}

func waitJWT(ctx context.Context, required bool) string {
	deadline := time.After(6 * time.Minute)
	for {
		select {
		case t := <-jwtCh:
			return t
		case <-time.After(2 * time.Second):
			if !required {
				continue
			}
		case <-deadline:
			if required {
				log.Fatal("JWT 6min 未捕获——供给链死")
			}
			return ""
		}
	}
}

func pageFetch(ctx context.Context, method, path, jwt, body string) (string, int, error) {
	js := fmt.Sprintf(`fetch(%q, {method:%q, headers: {Authorization: 'Bearer %s','Content-Type':'application/json'}%s})
		.then(r => r.text().then(t => JSON.stringify({s: r.status, b: t})))
		.catch(e => JSON.stringify({s: 0, b: String(e)}))`,
		"https://connectapi.cmcmarkets.com"+path, method, jwt,
		map[bool]string{true: ", body: " + fmt.Sprintf("%q", body), false: ""}[body != ""])
	var res string
	fctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := chromedp.Run(fctx, chromedp.Evaluate(js, &res,
		func(p *runtime.EvaluateParams) *runtime.EvaluateParams { return p.WithAwaitPromise(true) })); err != nil {
		return "", 0, err
	}
	var out struct {
		S int    `json:"s"`
		B string `json:"b"`
	}
	if err := json.Unmarshal([]byte(res), &out); err != nil {
		return "", 0, err
	}
	if out.S == 0 {
		return out.B, 0, fmt.Errorf("fetch 网络败: %s", out.B)
	}
	return out.B, out.S, nil
}

func post(ctx context.Context, ep, body string) (string, int, error) {
	return pageFetch(ctx, "POST", fmt.Sprintf("/v3/accounts/%d/%s", *acct, ep), jwtTok, body)
}

func positions(ctx context.Context) (string, float64) {
	body, st, err := pageFetch(ctx, "GET", fmt.Sprintf("/v2/accounts/%d/positions", *acct), jwtTok, "")
	if err != nil || st != 200 {
		log.Fatalf("positions http=%d err=%v", st, err)
	}
	var p struct {
		Positions []struct {
			InstrumentID string `json:"instrumentId"`
			Direction    string `json:"direction"`
			Quantity     string `json:"quantity"`
		} `json:"positions"`
	}
	var net float64
	if json.Unmarshal([]byte(body), &p) == nil {
		for _, pos := range p.Positions {
			if pos.InstrumentID == "X-AFQUL" {
				var q float64
				fmt.Sscanf(pos.Quantity, "%f", &q)
				if pos.Direction == "Buy" {
					net -= q
				} else {
					net += q
				}
			}
		}
	}
	return body, net
}

// roundTrip 三段式实证——pre-snap→POST→6s 窗→post-snap+orders 史 diff 三面。
func roundTrip(ctx context.Context, dir string, qty float64, closeOID string) string {
	preRaw, preNet := positions(ctx)
	body := fmt.Sprintf(`{"transactionId":"%s","productType":"CFD","instrumentId":"X-AFQUL","orderType":"Market","orderDirection":"%s","orderQuantity":"%s","quantityBase":"Units"`,
		uuid(), dir, trimQ(qty))
	if closeOID != "" {
		body += fmt.Sprintf(`,"requestedOrderIdsToClose":["%s"]`, closeOID)
	}
	body += "}"
	resp, st, err := pageFetch(ctx, "POST", fmt.Sprintf("/v3/accounts/%d/orders", *acct), jwtTok, body)
	time.Sleep(6 * time.Second)
	postRaw, postNet := positions(ctx)
	want := qty
	if dir == "Buy" {
		want = -qty
	}
	diff := postNet - preNet
	match := diff == want || (diff-want > -1 && diff-want < 1)
	// 第三面:orders 史近行（拒单亦落 Closed——实据#5）。
	ordBody, ordSt, _ := pageFetch(ctx, "GET", fmt.Sprintf("/v2/accounts/%d/orders", *acct), jwtTok, "")
	return fmt.Sprintf("%s %.0f intent=%s|响应 http=%d err=%v head=%.200s|仓diff pre=%.0f→post=%.0f want=%+.0f match=%v|orders史 http=%d head=%.200s|pre=%.100s post=%.100s ord=%.100s",
		dir, qty, *intent, st, err, resp, preNet, postNet, want, match, ordSt, ordBody, preRaw, postRaw, ordBody)
}

func trimQ(q float64) string {
	s := fmt.Sprintf("%.8f", q)
	return strings.TrimRight(strings.TrimRight(s, "0"), ".")
}

func uuid() string {
	var b [16]byte
	f, _ := os.Open("/dev/urandom")
	_, _ = f.Read(b[:])
	f.Close()
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// mdprobe —— O-100006 T0 采集预算实测探针（临时件）：对 cohort 候选集订
// trades+books5 数分钟，按频道×标的实测帧/笔速率→外推行速/体积预算。
// 用法：go run ./tools/mdprobe -secs=300
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

var cohort = []string{
	"BTC-USDT", "ETH-USDT", // 现货钉定
	"BTC-USDT-SWAP", "ETH-USDT-SWAP", "SOXL-USDT-SWAP", "ZEC-USDT-SWAP",
	"SNDK-USDT-SWAP", "XAU-USDT-SWAP", "SOL-USDT-SWAP", "NVDA-USDT-SWAP",
	"MU-USDT-SWAP", "EDEN-USDT-SWAP", "XRP-USDT-SWAP", "SOXS-USDT-SWAP",
	"ANTHROPIC-USDT-SWAP", "DOGE-USDT-SWAP", "XAG-USDT-SWAP", "HYPE-USDT-SWAP",
	"SKHYNIX-USDT-SWAP", "SPCX-USDT-SWAP", "STRK-USDT-SWAP", "PEPE-USDT-SWAP",
}

type wsMsg struct {
	Event string `json:"event"`
	Arg   struct {
		Channel string `json:"channel"`
		InstID  string `json:"instId"`
	} `json:"arg"`
	Data []json.RawMessage `json:"data"`
}

type incoming struct {
	data []byte
	err  error
}

func main() {
	secs := flag.Int("secs", 300, "探测秒数")
	flag.Parse()
	var args []map[string]string
	for _, s := range cohort {
		args = append(args, map[string]string{"channel": "trades", "instId": s})
		args = append(args, map[string]string{"channel": "books5", "instId": s})
	}
	conn, _, err := websocket.DefaultDialer.Dial("wss://ws.okx.com:443/ws/v5/public", http.Header{})
	if err != nil {
		fmt.Fprintln(os.Stderr, "dial:", err)
		os.Exit(1)
	}
	defer conn.Close()
	for i := 0; i < len(args); i += 100 {
		payload, _ := json.Marshal(map[string]any{
			"op": "subscribe", "args": args[i:min(i+100, len(args))]})
		if err := conn.WriteMessage(websocket.TextMessage, payload); err != nil {
			fmt.Fprintln(os.Stderr, "sub:", err)
			os.Exit(1)
		}
	}

	in := make(chan incoming, 4096)
	go func() {
		defer close(in)
		for {
			_, data, err := conn.ReadMessage()
			in <- incoming{data, err}
			if err != nil {
				return
			}
		}
	}()
	// ack 静默窗——订阅回执不计业务帧
	time.Sleep(2 * time.Second) // sched-exempt-ok：订阅回执静默窗（探针一次性等待非轮询）

	var mu sync.Mutex
	trades := map[string]int64{}
	books := map[string]int64{}
	frames := map[string]int64{}
	var nFrames int64
	start := time.Now()
	timer := time.NewTimer(time.Duration(*secs) * time.Second)
	ping := time.NewTicker(20 * time.Second) // sched-exempt-ok：WS 协议保活 ping（探针连接期界）
	defer ping.Stop()
	var readErr error
LOOP:
	for {
		select {
		case <-timer.C:
			break LOOP
		case <-ping.C:
			_ = conn.WriteMessage(websocket.TextMessage, []byte("ping"))
		case m, ok := <-in:
			if !ok || m.err != nil {
				readErr = m.err
				break LOOP
			}
			if string(m.data) == "pong" {
				continue
			}
			var msg wsMsg
			if json.Unmarshal(m.data, &msg) != nil || msg.Event != "" {
				continue
			}
			mu.Lock()
			nFrames++
			frames[msg.Arg.Channel]++
			if msg.Arg.Channel == "trades" {
				trades[msg.Arg.InstID] += int64(len(msg.Data))
			} else if msg.Arg.Channel == "books5" {
				books[msg.Arg.InstID]++
			}
			mu.Unlock()
		}
	}
	el := time.Since(start).Seconds()
	mu.Lock()
	defer mu.Unlock()
	fmt.Printf("elapsed=%.0fs totalFrames=%d chanFrames=%v readErr=%v\n", el, nFrames, frames, readErr)
	var totT, totB int64
	for _, s := range cohort {
		t, b := trades[s], books[s]
		totT += t
		totB += b
		fmt.Printf("%-24s trades=%6d (%.2f/s → %10.0f/day)  books5=%5d (%.2f/s)\n",
			s, t, float64(t)/el, float64(t)/el*86400, b, float64(b)/el)
	}
	fmt.Printf("TOTAL trades=%d → %.0f/day; books5 snaps=%d → %.0f/day\n",
		totT, float64(totT)/el*86400, totB, float64(totB)/el*86400)
	type kv struct {
		k string
		v int64
	}
	var rank []kv
	for s, t := range trades {
		rank = append(rank, kv{s, t})
	}
	sort.Slice(rank, func(i, j int) bool { return rank[i].v > rank[j].v })
	fmt.Println("trades 速率榜:")
	for i, r := range rank {
		if i >= 12 {
			break
		}
		fmt.Printf("  %2d. %-24s %.2f/s\n", i+1, r.k, float64(r.v)/el)
	}
}

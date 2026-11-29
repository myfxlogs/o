package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	connect "connectrpc.com/connect/v2"
	connecthttp "connectrpc.com/connect/v2/connecthttp"
	"google.golang.org/protobuf/encoding/protojson"

	"o/internal/gen/dashboardv1"
	"o/internal/gen/dashboardv1/dashboardv1connect"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// 流推实测（锚 c/d ≤10s——fin_0092 ev_pipeline 触发器→LISTEN→一跳载荷帧，
// in-process connect 服务器全真径：无轮询无定时器——事件驱动律）。
func TestWatchPipelineFrame(t *testing.T) {
	pool := testutil.Pool(t)
	if err := pgstore.Migrate(context.Background(), pool, "fin"); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	svc := coreService{pool: pool}
	mux := http.NewServeMux()
	mountCore(mux, svc)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	cl := dashboardv1connect.NewCoreServiceClient(connect.NewClient(
		connecthttp.NewTransport(srv.Client(), srv.URL)))
	wctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	stream, err := cl.Watch(wctx, &dashboardv1.WatchRequest{})
	if err != nil {
		t.Fatal(err)
	}
	// watch_open 就绪帧（LISTEN 注册完标志——收到才算连上）。
	first, err := stream.Receive()
	if err != nil || first.Kind != "watch_open" {
		t.Fatalf("首帧应 watch_open: %v %+v", err, first)
	}
	// 锚 d：新票派发→新行入顶。NOTIFY→载荷帧时延 ≤10s（设计稿钉）。
	// 跨 schema 外部 ops_event 写者同库同频道 NOTIFY 串帧（o_test 共库
	// 并行包）——断言「帧流终到含 T-9601 态」非「下一帧即我触发的」：
	// 领单提交后每帧快照必含 T-9601（至部署提交前），drain 到谓词满足。
	t0 := time.Now()
	if _, err := pool.Exec(ctx, `INSERT INTO ops_event(ts,seat,event,ticket,note)
		VALUES(now(),'施工席','领单','T-9601','流推桩')`); err != nil {
		t.Fatal("事件桩:", err)
	}
	waitPipelineFrame(t, stream, func(f string) bool {
		return strings.Contains(f, "T-9601")
	})
	latency := time.Since(t0)
	if latency > 10*time.Second {
		t.Fatalf("锚 d 超时: %v", latency)
	}
	// 锚 c：部署完结→行退场。部署提交后每帧快照必无 T-9601——同 drain
	// 到谓词满足（外部帧快照先于部署提交=滞帧照吞不算终态）。
	t0 = time.Now()
	if _, err := pool.Exec(ctx, `INSERT INTO ops_event(ts,seat,event,ticket,note)
		VALUES(now(),'DEPLOY','部署','','deploy 桩')`); err != nil {
		t.Fatal("部署桩:", err)
	}
	waitPipelineFrame(t, stream, func(f string) bool {
		return !strings.Contains(f, "T-9601")
	})
	deployLatency := time.Since(t0)
	if deployLatency > 10*time.Second {
		t.Fatalf("锚 c 超时: %v", deployLatency)
	}
	t.Logf("流推时延: 领单帧 %v / 部署帧 %v", latency, deployLatency)
}

// waitPipelineFrame 收帧至首个 want 满足的 ev_pipeline（跳过心跳/他通道帧
// +外部 ops_event 写者串入的滞帧——o_test 共库下 NOTIFY 全局投递，帧序因果
// 单调故谓词判态不收单帧序；期界=测试 ctx 30s，超期流断 err 抛出=fail）。
func waitPipelineFrame(t *testing.T, stream dashboardv1connect.CoreServiceWatchClientStream,
	want func(string) bool) string {
	t.Helper()
	for {
		ev, err := stream.Receive()
		if err != nil {
			t.Fatalf("流断: %v", err)
		}
		if ev.Kind != "ev_pipeline" {
			continue
		}
		b, merr := protojson.Marshal(ev.Data)
		if merr != nil {
			t.Fatalf("载荷转败: %v", merr)
		}
		if s := truncStr(string(b)); want(s) {
			return s
		}
	}
}

func truncStr(s string) string {
	if len(s) > 400 {
		return s[:400] + "…"
	}
	return s
}

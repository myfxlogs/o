// probe_test.go —— O-59182 只读探针回归锚：/write/probe 全程零 orders POST，
// health/活性/读面败 fail-closed 不降级写径；mock+browser 双层计数。
package cmcweb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chromedp/cdproto/network"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// newProbeTestDesk 真实 WriteDesk 骨架+注入活性态（不起 Chrome——只测探针径）。
func newProbeTestDesk(t *testing.T) *WriteDesk {
	t.Helper()
	ctx := context.Background()
	pool := testutil.Pool(t)
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatalf("migrate fin: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`UPDATE fin_cmc_write_state SET last_write_at=NULL WHERE id=1`); err != nil {
		t.Fatalf("reset last_write_at: %v", err)
	}
	d := &WriteDesk{
		browser: &Browser{
			appWS:    map[network.RequestID]bool{"ws-probe": true},
			appJWT:   "eyJ-test",
			appJWTAt: time.Now(),
		},
		relay: &Relay{upAlive: true, bootAt: time.Now(), watchBeat: time.Now()},
		pool:  pool,
		now:   time.Now,
		sleep: func(time.Duration) {},
	}
	d.posFn = d.positions
	return d
}

func runProbe(t *testing.T, d *WriteDesk) map[string]any {
	t.Helper()
	rec := httptest.NewRecorder()
	d.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/write/probe", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("probe HTTP %d body=%s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("probe 回执解析: %v body=%s", err, rec.Body.String())
	}
	return out
}

// TestProbeMockLayerZeroOrdersPost mock 层：fetch/post 计数桩覆盖全路径——
// 任何分支 postCalls 恒 0；health 败必须 rejected 而非降级 orders POST。
func TestProbeMockLayerZeroOrdersPost(t *testing.T) {
	positionsBody := `{"positions":[{"instrumentId":"X-AFQUL","direction":"Sell","quantity":"5000"}]}`
	cases := []struct {
		name       string
		setup      func(*testing.T, *WriteDesk)
		fetch      func(context.Context, string, string) (string, int, error)
		wantStatus string
		wantDetail string
		wantFetch  int64
	}{
		{
			name: "happy 只读活性完整",
			fetch: func(context.Context, string, string) (string, int, error) {
				return positionsBody, 200, nil
			},
			wantStatus: "probe",
			wantFetch:  1,
		},
		{
			name: "positions 读败 fail-closed",
			fetch: func(context.Context, string, string) (string, int, error) {
				return "", 0, errors.New("fetch 网络败")
			},
			wantStatus: "probe_err",
			wantDetail: "fail-closed",
			wantFetch:  1,
		},
		{
			name: "health 败 fail-closed",
			setup: func(_ *testing.T, d *WriteDesk) {
				d.relay.upAlive = false
			},
			wantStatus: "rejected",
			wantDetail: "活性闸③",
		},
		{
			name: "app WS 死 fail-closed",
			setup: func(_ *testing.T, d *WriteDesk) {
				d.browser.appWS = map[network.RequestID]bool{}
			},
			wantStatus: "rejected",
			wantDetail: "活性闸①",
		},
		{
			name: "JWT 陈 fail-closed",
			setup: func(_ *testing.T, d *WriteDesk) {
				d.browser.appJWTAt = time.Now().Add(-2 * time.Minute)
			},
			wantStatus: "rejected",
			wantDetail: "活性闸②",
		},
		{
			name: "throttle 拒 fail-closed",
			setup: func(t *testing.T, d *WriteDesk) {
				if _, err := d.pool.Exec(context.Background(),
					`UPDATE fin_cmc_write_state SET last_write_at=now() WHERE id=1`); err != nil {
					t.Fatal(err)
				}
			},
			wantStatus: "rejected",
			wantDetail: "节奏闸",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := newProbeTestDesk(t)
			var fetchCalls, postCalls atomic.Int64
			d.fetchFn = func(ctx context.Context, url, jwt string) (string, int, error) {
				fetchCalls.Add(1)
				if !strings.Contains(url, "/positions") {
					t.Errorf("探针只读外呼应仅 positions GET: %s", url)
				}
				return c.fetch(ctx, url, jwt)
			}
			d.postFn = func(context.Context, string, string, string) (string, int, error) {
				postCalls.Add(1)
				return "", 0, errors.New("探针路径不得触达 orders 写径")
			}
			if c.setup != nil {
				c.setup(t, d)
			}
			out := runProbe(t, d)
			if got := fmt.Sprint(out["status"]); got != c.wantStatus {
				t.Fatalf("status=%s 应 %s（回执=%v）", got, c.wantStatus, out)
			}
			if c.wantDetail != "" && !strings.Contains(fmt.Sprint(out["detail"]), c.wantDetail) {
				t.Fatalf("detail=%v 应含 %q", out["detail"], c.wantDetail)
			}
			if out["readOnly"] != true {
				t.Fatalf("回执须自证 readOnly=true: %v", out)
			}
			if got := fetchCalls.Load(); got != c.wantFetch {
				t.Fatalf("只读 fetch 次数=%d 应 %d（闸败后不得再读 positions）", got, c.wantFetch)
			}
			if got := postCalls.Load(); got != 0 {
				t.Fatalf("探针全程 orders POST 次数=%d 应恒 0", got)
			}
			if c.wantStatus == "probe" {
				pos, ok := out["positions"].(map[string]any)
				if !ok || pos["net"].(float64) != 5000 || pos["raw"] != positionsBody {
					t.Fatalf("活性回执缺 positions 证据: %v", out)
				}
				if out["healthz"] != "ok" || out["wsAlive"] != true {
					t.Fatalf("活性三闸回执不完整: %v", out)
				}
			}
		})
	}
}

// TestProbeBrowserLayerZeroOrdersPost browser 层：真实 *Browser 方法绑定
// （PageFetch/PageFetchPost）——浏览器未起时 positions 读败必须 fail-closed，
// PageFetchPost 计数恒 0；不因探活失败降级写径。
func TestProbeBrowserLayerZeroOrdersPost(t *testing.T) {
	d := newProbeTestDesk(t)
	b := d.browser
	d.fetchFn = b.PageFetch
	d.postFn = b.PageFetchPost

	out := runProbe(t, d)
	if out["status"] != "probe_err" || !strings.Contains(fmt.Sprint(out["detail"]), "fail-closed") {
		t.Fatalf("浏览器未起应 probe_err fail-closed: %v", out)
	}
	if got := b.postAttempts.Load(); got != 0 {
		t.Fatalf("positions 败后 orders POST 次数=%d 应 0（禁降级写径）", got)
	}

	// health 败径同样零 POST（真实 Browser 绑定下）。
	b.appWS = map[network.RequestID]bool{}
	out = runProbe(t, d)
	if out["status"] != "rejected" {
		t.Fatalf("health 败应 rejected: %v", out)
	}
	if got := b.postAttempts.Load(); got != 0 {
		t.Fatalf("health 败后 orders POST 次数=%d 应 0", got)
	}

	// 计数锚自证：直调写径确会增——证明「恒 0」不是计数器失效。
	if _, _, err := b.PageFetchPost(context.Background(), "", "", ""); err == nil {
		t.Fatal("未起浏览器直调 PageFetchPost 应败")
	}
	if got := b.postAttempts.Load(); got != 1 {
		t.Fatalf("PageFetchPost 计数=%d 应 1（计数面自证）", got)
	}
}

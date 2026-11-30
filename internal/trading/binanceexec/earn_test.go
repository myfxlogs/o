// earn_test.go —— O-50409 锚：flexible position 信封解析——生产实测
// 响应形钉死（total/rows 信封、totalAmount string 双态、asset 过滤参）。
package binanceexec

import (
	"context"
	"net/http"
	"testing"
)

// 锚：生产实测响应逐字形（2026-11-30 sg 真拉——rows[] totalAmount
// string/asset/canRedeem/productId；利率字段不载不解析）。
func TestEarnFlexiblePositionsParse(t *testing.T) {
	var gotAsset string
	c, srv := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sapi/v1/simple-earn/flexible/position" {
			t.Errorf("path=%s", r.URL.Path)
		}
		gotAsset = r.URL.Query().Get("asset")
		w.Write([]byte(`{"total":2,"rows":[
			{"totalAmount":"0.0496061","tierAnnualPercentageRate":{"0-0.01BTC":"0.00250000"},
			 "latestAnnualPercentageRate":"0.00024211","asset":"BTC","canRedeem":true,
			 "collateralAmount":"0","productId":"BTC001","yesterdayRealTimeRewards":"0.00000004",
			 "cumulativeBonusRewards":"0.00001019","cumulativeRealTimeRewards":"0.00000217",
			 "cumulativeTotalRewards":"0.00001236","autoSubscribe":false},
			{"totalAmount":12.5,"asset":"ETH","canRedeem":true,"productId":"ETH001"}]}`))
	})
	defer srv.Close()
	rows, err := c.EarnFlexiblePosition(context.Background(), "BTC")
	if err != nil {
		t.Fatal(err)
	}
	if gotAsset != "BTC" {
		t.Fatalf("asset 过滤参=%q", gotAsset)
	}
	if len(rows) != 2 {
		t.Fatalf("行数=%d", len(rows))
	}
	if rows[0].Asset != "BTC" || rows[0].TotalAmount.Num() != 0.0496061 || !rows[0].CanRedeem || rows[0].ProductID != "BTC001" {
		t.Fatalf("BTC 行解析错: %+v", rows[0])
	}
	// 双态锚：number 形 totalAmount 同解（venue 方言宽收）。
	if rows[1].Asset != "ETH" || rows[1].TotalAmount.Num() != 12.5 {
		t.Fatalf("ETH number 形解析错: %+v", rows[1])
	}
}

// 锚：asset 空=全币种（params 不带 asset 键——生产实测 total=87 行
// 全量返回形）。
func TestEarnFlexiblePositionsAllAssets(t *testing.T) {
	c, srv := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if _, ok := r.URL.Query()["asset"]; ok {
			t.Errorf("asset 空应不带参: %s", r.URL.RawQuery)
		}
		w.Write([]byte(`{"total":1,"rows":[{"asset":"BTC","totalAmount":"0.01"}]}`))
	})
	defer srv.Close()
	rows, err := c.EarnFlexiblePosition(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].TotalAmount.Num() != 0.01 {
		t.Fatalf("全币种解析错: %+v", rows)
	}
}

// 锚：rows 缺席=零持仓非错（空信封合法形）。
func TestEarnFlexiblePositionsEmpty(t *testing.T) {
	c, srv := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"total":0,"rows":[]}`))
	})
	defer srv.Close()
	rows, err := c.EarnFlexiblePosition(context.Background(), "BTC")
	if err != nil || len(rows) != 0 {
		t.Fatalf("空持仓应零行 nil err: rows=%v err=%v", rows, err)
	}
}

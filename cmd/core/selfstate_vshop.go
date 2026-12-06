// selfstate_vshop.go —— 自态账验证车间段（O-70110 件⑤——
// check_all_run 量表行近24h聚合：利用率/排队龄/吞吐进 self_state
// 账页；利用率粗桶+排队旗入指纹逼近满槽屏面先红）。从
// selfstate_beat.go 拆出——棘轮基线 >300 行只许缩不许长。
package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// checkAllRunRow check_all_run 量表行解析件（note=k=v 空格分隔
// 键值面；top= 末段步耗时含空格——按 " top=" 截尾后逐字段；
// 秒值尾缀 s 剥离，mode= 字母值单列不入数件）。
type checkAllRunRow struct {
	mode                           string
	rc, wall, slotwait, hold, test int
}

func parseCheckAllRunNote(note string) checkAllRunRow {
	var r checkAllRunRow
	rest := note
	if i := strings.Index(rest, " top="); i >= 0 {
		rest = rest[:i]
	}
	for _, kv := range strings.Fields(rest) {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if k == "mode" {
			r.mode = v
			continue
		}
		n, err := strconv.Atoi(strings.TrimSuffix(v, "s"))
		if err != nil {
			continue
		}
		switch k {
		case "rc":
			r.rc = n
		case "wall":
			r.wall = n
		case "slotwait":
			r.slotwait = n
		case "hold":
			r.hold = n
		case "test":
			r.test = n
		}
	}
	return r
}

// verifyShopSeg 验证车间段（O-70110 件⑤）——近24h check_all_run
// 行聚合：利用率=Σhold/(N槽×86400s)（hold=槽持窗真值=车道占用；
// docs-only/script-light hold=0 天然不占车道账）、排队龄=slotwait
// 峰/末、吞吐=跑数。读败=?、零行=「24h:0跑」如实档。返段文+指纹
// 桶（u0..u3 利用率粗档 + W=队末>300s 排队旗——逼近满槽桶变即
// 重报，「屏面先红」钉）。
func (c coreService) verifyShopSeg(ctx context.Context) (string, string) {
	rows, err := c.pool.Query(ctx, `SELECT note FROM ops_event
		WHERE event='量表' AND ticket='check_all_run'
		AND ts>now()-interval '24 hours' ORDER BY id`)
	if err != nil {
		return "?", "u?"
	}
	defer rows.Close()
	runs, holdSum, waitMax, waitLast := 0, 0, 0, 0
	for rows.Next() {
		var note string
		if err := rows.Scan(&note); err != nil {
			return "?", "u?"
		}
		r := parseCheckAllRunNote(note)
		runs++
		holdSum += r.hold
		if r.slotwait > waitMax {
			waitMax = r.slotwait
		}
		waitLast = r.slotwait
	}
	if err := rows.Err(); err != nil {
		return "?", "u?"
	}
	if runs == 0 {
		return "24h:0跑", "u0"
	}
	util := holdSum * 100 / (c.verifyTestSlots(ctx) * 24 * 3600)
	ub := 0
	switch {
	case util >= 95:
		ub = 3
	case util >= 80:
		ub = 2
	case util >= 50:
		ub = 1
	}
	wflag := ""
	if waitLast > 300 {
		wflag = "W"
	}
	return fmt.Sprintf("24h:%d跑 利用:%d%% 队峰:%ds 队末:%ds", runs, util, waitMax, waitLast),
		fmt.Sprintf("u%d%s", ub, wflag)
}

// verifyTestSlots 车道数 SSOT 读——app_config verify.test_slots
// （O-70110 热键；env 应急档 O_CHECKTEST_SLOTS 不入账页——账面
// 只载常态配置）。读败/缺键/非数/越界=缺省2——与
// checktest_slot.sh 钳[1,5]同律，吞吐面非正确性面取保守缺省。
func (c coreService) verifyTestSlots(ctx context.Context) int {
	var v string
	if err := c.pool.QueryRow(ctx,
		`SELECT value#>>'{}' FROM app_config WHERE key='verify.test_slots'`).Scan(&v); err == nil {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 1 && n <= 5 {
			return n
		}
	}
	return 2
}

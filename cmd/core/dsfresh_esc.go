// dsfresh_esc.go —— 数据集鲜度普查细胞（O-60910 钉②③④⑤）：escLoop
// 同拍距逐注册表（dsfresh_registry.go）查 max 鲜度 vs TTL——超龄=
// 「数据断流」升件 esc_class=断流 scope=ds_<表>（表级幂等纹+
// escEdgeUV 复绿自消，对照 feed_esc 先例）。病根实证=md_dcd_product
// 覆盖止于 11-10 死一个月零感知/md_funding 股票永续零星——孤儿数据集
// 免疫层机械根修。
//
// 双层信号（钉③）：数据鲜度=地真；同步核产单元 roster 心跳——
// 心跳在而数据停=下游堵（方言/解析/写径坑）/心跳停=单元死，因分立
// 载 fp+note；单元死因另升 采集死/unit_<席>（同席多表只一件，
// 复绿=心跳回或支撑断流全消）。
//
// 自指陷阱防御（钉④，stuck_esc×77 前车之鉴）：本细胞自身心跳=
// gaugeDue 量表 ticket=ds_freshness（fp 入自态账可见）+expectDecls
// 断供登记独立径监督——禁自我升件循环（本册永不含自身，量表帧
// 观测件不占待决队列）。
//
// §5a 火力契约（钉⑤）：断流=升件要害级恒升；恢复=复绿信息档
// （recoverNote 引升件#id 自闭——销案≠事实消失语义同 feed_esc）。
package main

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

const (
	dsFreshTicket    = "ds_freshness"  // 量表心跳票（自指防御面）
	dsFreshBeatEvery = 6 * time.Hour   // 心跳拍距（gaugeDue 同纹抑）
	dsUnitBeatStale  = 5 * time.Minute // roster 心跳陈阈（30s 拍×~10 裕）
	dsFreshClass     = "断流"            // 数据断流升件类（feed_esc 同族判类）
	dsUnitDeadClass  = "单元死"           // 产单元心跳死因升件类（两因分立第二类）
)

// dsFreshnessCheck 数据集鲜度普查一拍（escLoop 60s 同拍距细胞——非
// resident unit）。逐 watch 注册表查鲜度→超龄双因分立升件/复绿自闭；
// 末尾量表心跳帧（fp=断流集签名——变即发同纹 6h 拍一）。
func (c coreService) dsFreshnessCheck(ctx context.Context, deadSince map[string]time.Time) {
	unitBeat := map[string]*time.Time{} // 席名→末次心跳（拍内缓存——多表同席不重查）
	beatOf := func(seat string) *time.Time {
		if b, ok := unitBeat[seat]; ok {
			return b
		}
		var b *time.Time
		if err := c.pool.QueryRow(ctx,
			`SELECT last_beat FROM fin_employee_registry WHERE name=$1`, seat).Scan(&b); err != nil {
			b = nil // 席缺/读败=心跳面缺（fail-open 不误判单元死）
		}
		unitBeat[seat] = b
		return b
	}
	seenUnits := map[string]bool{} // 本拍有断流支撑的 unit scope（采集死复绿判面）
	var fps []string
	staleN, watched := 0, 0
	for _, e := range dsFeeds {
		if !e.watch {
			continue
		}
		watched++
		var ts *time.Time
		if err := c.pool.QueryRow(ctx, e.query).Scan(&ts); err != nil {
			continue // 读件败本册让位（全谱同律——表缺/权限病不炸拍）
		}
		scope := "ds_" + e.name
		if ts != nil && time.Since(*ts) <= e.ttl {
			c.escEdgeUV(ctx, deadSince, dsFreshClass, scope, "", false,
				func() string { return "" }) // 复绿径——dead=false 恒调保 recoverNote 触发面
			continue
		}
		staleN++
		// 双因分立：核产单元心跳——全活=下游堵；任一死=单元死（点名）；
		// 席位缺/NULL 拍/读败=心跳不可考（hbm——不误升单元死，fail-safe
		// 方向=宁可分因不可得不假死）；无登记席=心跳面缺（nob）。
		var deadUnits, hbmUnits []string
		for _, u := range e.units {
			if b := beatOf(u); b == nil {
				hbmUnits = append(hbmUnits, u)
			} else if time.Since(*b) > dsUnitBeatStale {
				deadUnits = append(deadUnits, u)
			}
		}
		causeKey, causeTxt := "blk",
			"下游堵——产单元心跳在而数据停=方言/解析/写径坑面"
		fp := "blk"
		switch {
		case len(e.units) == 0:
			causeKey, fp = "nob", "nob"
			causeTxt = "心跳面缺——产单元未登记 roster 席位，分因不可得"
		case len(deadUnits) > 0:
			causeKey = "ud=" + strings.Join(deadUnits, "+")
			fp = causeKey
			causeTxt = "单元死——" + strings.Join(deadUnits, "、") + " 心跳陈"
		case len(hbmUnits) > 0:
			causeKey, fp = "hbm", "hbm"
			causeTxt = "心跳不可考——" + strings.Join(hbmUnits, "、") +
				" 席位缺/未跳/读败，分因不可得"
		}
		for _, u := range deadUnits {
			seenUnits["unit_"+u] = true
			u := u
			c.escEdgeUV(ctx, deadSince, dsUnitDeadClass, "unit_"+u, "", true,
				func() string {
					return fmt.Sprintf("产单元死 unit=%s——支撑数据集断流在案且心跳陈>%s——处置=核单元死活/复跳（repair 白名单径自愈候选）",
						u, dsUnitBeatStale)
				})
		}
		ageTxt := "零行史（从未产出——断供极端形）"
		if ts != nil {
			ageTxt = fmt.Sprintf("末鲜 %s（陈 %s）", ts.UTC().Format("01-02 15:04Z"),
				time.Since(*ts).Round(time.Second))
		}
		e := e
		c.escEdgeUV(ctx, deadSince, dsFreshClass, scope, fp, true, func() string {
			return fmt.Sprintf("数据断流 %s：%s TTL=%s 要害=%s 因=%s（%s）——数据集鲜度普查（O-60910）；复绿自闭，定性归唤知会话",
				e.name, ageTxt, e.ttl, e.crit, causeKey, causeTxt)
		})
		fps = append(fps, e.name+":"+fp)
	}
	// 采集死复绿：本拍无断流支撑的 unit scope=心跳回或断流消——复绿自闭。
	for k := range deadSince {
		if !strings.HasPrefix(k, dsUnitDeadClass+"/") {
			continue
		}
		scope := strings.TrimPrefix(k, dsUnitDeadClass+"/")
		if !seenUnits[scope] {
			c.escEdgeUV(ctx, deadSince, dsUnitDeadClass, scope, "", false,
				func() string { return "" })
		}
	}
	// 量表心跳帧（自指防御——fp=在探数+断流集签名；同纹 6h 拍一，
	// expectDecls 断供登记独立径监督兜底）。
	sort.Strings(fps)
	fp := fpHash(append([]string{fmt.Sprintf("n=%d", watched)}, fps...))
	var b strings.Builder
	fmt.Fprintf(&b, "v=%s 数据集鲜度普查 watched=%d stale=%d", fp, watched, staleN)
	if staleN > 0 {
		b.WriteString(" | " + strings.Join(fps, ","))
	}
	if gaugeDue(ctx, c, dsFreshTicket, fp, dsFreshBeatEvery) {
		if _, err := c.pool.Exec(ctx,
			`INSERT INTO ops_event(seat,event,ticket,note) VALUES('探测席','量表',$1,$2)`,
			dsFreshTicket, b.String()); err != nil {
			// 写败静默让位——expectDecls 断供面兜底（普查死了谁看）
		}
	}
}

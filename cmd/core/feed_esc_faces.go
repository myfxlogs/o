// feed_esc_faces.go —— 断流鲜度面升件判（feed_esc.go 行数棘轮拆分件
// O-46378 修三：同根面簇并逻辑随迁——判据语义零动）。
package main

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// escClusterMinFaces 同根面簇并阈（O-46378 修三）——簇内同死面数≥N
// 整簇并一升件。N=2 钉死判据：实证 flap 对=okxws WS 行情+买五档 depth5
// 同分钟齐死（同 o-collecto 公共 WS 单连接，11-26~11-28 每簇皆对），
// 同连接余面（ticks/funding 异频道）实测不陪葬——同死谱恒=2，N=3 则
// 簇判永不触发机制空转；N=2=实证对同死阈，单面死仍逐件径不误吞。
const escClusterMinFaces = 2

// feedEscCheck 鲜度面逐件判——面死转升件/复绿转自闭。
// O-46378 修三 同根面簇并：root 非空面=同连接同死域（OKX公共WS簇=
// o-collecto 公共 WS 单连接四面）——簇内同死面数≥escClusterMinFaces 时
// 整簇并一升件（scope=簇键，note 列同死面+末鲜），未达阈逐面原判。
// 簇沿每拍必评（簇死→活翻转复绿行不丢）；簇活期死面不逐面火（双报=
// 簇判失效），簇散后逐面径自然复岗——单面残死照升不误吞。
func (c coreService) feedEscCheck(ctx context.Context, deadSince map[string]time.Time) {
	comps := healthComps()
	type faceEval struct {
		b       compBeat
		dead    bool
		lastTxt string
		skip    bool // 读件败本拍让位——非死证据不误报
	}
	evals := make([]faceEval, 0, len(comps))
	for _, b := range comps {
		var ts *time.Time
		if err := c.pool.QueryRow(ctx, b.query).Scan(&ts); err != nil {
			evals = append(evals, faceEval{b: b, skip: true})
			continue
		}
		e := faceEval{b: b, lastTxt: "零行"}
		if ts == nil {
			e.dead = b.zeroNote == "" // 语义空态面（zeroNote 在案）零行非死
		} else {
			e.dead = time.Since(*ts) > b.dead
			e.lastTxt = fmt.Sprintf("末鲜 %s（陈 %s）", ts.UTC().Format("01-02 15:04Z"), time.Since(*ts).Round(time.Second))
		}
		evals = append(evals, e)
	}
	// 同根面分组（root 空=独立面逐件径；单成员簇同独立面语义）
	groups := map[string][]int{}
	for i, e := range evals {
		if e.b.root != "" {
			groups[e.b.root] = append(groups[e.b.root], i)
		}
	}
	clusterDead := map[int]bool{} // 簇活期被覆盖的死面 idx（不逐面火）
	for root, idxs := range groups {
		if len(idxs) < 2 {
			continue
		}
		deadN := 0
		var deadNames []string
		for _, i := range idxs {
			if evals[i].dead {
				deadN++
				deadNames = append(deadNames, evals[i].b.name+"("+evals[i].lastTxt+")")
			}
		}
		c.escEdgeUV(ctx, deadSince, "断流", root, "@", deadN >= escClusterMinFaces,
			func() string {
				return fmt.Sprintf("面断流簇 %s：同死面 %d/%d——%s——同根并件（同连接面齐死=一根因一升件，O-46378）",
					root, deadN, len(idxs), strings.Join(deadNames, "、"))
			})
		if deadN >= escClusterMinFaces {
			for _, i := range idxs {
				if evals[i].dead {
					clusterDead[i] = true
				}
			}
		}
	}
	for i, e := range evals {
		if e.skip || clusterDead[i] {
			continue
		}
		c.escEdgeUV(ctx, deadSince, "断流", e.b.name, "@", e.dead, func() string {
			return fmt.Sprintf("面断流 %s：%s——超 dead 阈 %s。%s", e.b.name, e.lastTxt, e.b.dead, e.b.fix)
		})
	}
}

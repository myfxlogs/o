// nervepulse.go —— O-69100 本体觉根修·件②脉象watchdog（死人开关
// 定律）：守者守缺席非守健康——比对登记册期望拍距×末搏实测
// (census 行已算好的 vital/silence),违量/超阈即响:
//
//	crit 坏死→escpost.Insert 升件 class='神经坏死' scope=
//	  'nerve_dead_crit/<id>'（惧值80即吃档——失血型急诊候选,
//	  件④ O-69090 反射弧枚举接口位=本 scope 前缀机读）;
//	noncrit→escpost.Observe 观测档（O-60830 火力纪律不挤待决,
//	  低频巡诊语义——同神经同态窗内 census 重复落行由
//	  Insert/Observe 调用方节流:crit 靠 UndamagedExists 去重,
//	  noncrit 靠「上拍同 vital 不重复」内存无关读账节流）。
//
// 自脉+互盯（定律二）：本探针自身末搏=fin_nerve_census 行
// （census 拍内先落账后判读——本表新鲜度=watchdog 活证,
// 第二微环=o-core roster 心跳+unit_watch 建制面在案）。
package hunger

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"o/internal/platform/escpost"
)

// ProbeNervePulse 脉象一拍（紧随 ProbeNerveCensus 同槽——读末拍
// census 行判读;无 census=普查未跑让位不误报,fail-open 旁路）。
func (s *Sensor) ProbeNervePulse(ctx context.Context) error {
	// 只判末拍 census_run——普查停摆则本拍无新行让位（census 自身
	// 败情归 ProbeNerveCensus 错误通道自报,不在此重复判）。
	rows, err := s.pool.Query(ctx, `SELECT nerve_id,kind,crit,vital,cause_class,
		silence_s,last_beat_at,beat_src,invariant
		FROM fin_nerve_census
		WHERE census_run=(SELECT MAX(census_run) FROM fin_nerve_census)`)
	if err != nil {
		return err
	}
	type dead struct {
		id, kind, vital, cause, src, inv string
		crit                             bool
		silence                          *float64
	}
	var critDead, noncritDead []dead
	for rows.Next() {
		var d dead
		var sil *float64
		var lb *time.Time
		if err := rows.Scan(&d.id, &d.kind, &d.crit, &d.vital, &d.cause,
			&sil, &lb, &d.src, &d.inv); err != nil {
			rows.Close()
			return err
		}
		d.silence = sil
		if d.vital != "stale" && d.vital != "nobeat" && d.vital != "dead" && d.vital != "fdead" {
			continue // alive/unreg/na 不响——unreg=普查账自载非急症;
			// fdead=O-69400 功能死（搏动在而行动/饥饿证据双断——crit 升件同径）
		}
		if d.crit {
			critDead = append(critDead, d)
		} else {
			noncritDead = append(noncritDead, d)
		}
	}
	rows.Close()
	// crit 升件（聚合一行/拍——scope 前缀=O-69090 反射弧接口位;
	// Insert 内建 UndamagedExists 同 scope+窗去重,持久坏死不刷屏）。
	if len(critDead) > 0 {
		var b strings.Builder
		for i, d := range critDead {
			if i > 0 {
				b.WriteString("; ")
			}
			fmt.Fprintf(&b, "%s(%s 死因%s %s)", d.id, d.vital, d.cause, silStr(d.silence))
		}
		if _, err := escpost.Insert(ctx, s.pool, "神经坏死",
			"nerve_dead_crit/"+time.Now().Format("20060102"),
			fmt.Sprintf("crit 神经坏死 %d 件——%s（反射弧接口位:scope 前缀 nerve_dead_crit O-69100 件④预留,O-69090 咬合）",
				len(critDead), b.String()), 6*time.Hour); err != nil {
			log.Printf("[hunger] nervepulse crit 升件写败: %v", err)
		}
	}
	// noncrit 观测（逐神经一行——观测档不挤待决;上拍同态不重复:
	// 读本神经近窗观测行含同 vital+silence 桶即跳）。
	for _, d := range noncritDead {
		var dup bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS(
			SELECT 1 FROM ops_event WHERE event='观测'
			  AND esc_scope=$1 AND note LIKE $2
			  AND ts > now() - interval '6 hours')`,
			"nerve_dead/"+d.id, "%"+d.vital+"%").Scan(&dup); err != nil {
			log.Printf("[hunger] nervepulse 节流读败(放行不静默): %v", err)
		}
		if dup {
			continue
		}
		if _, err := escpost.Observe(ctx, s.pool, "神经衰减",
			"nerve_dead/"+d.id,
			fmt.Sprintf("noncrit 神经 %s %s 死因%s %s src=%s——%s",
				d.id, d.vital, d.cause, silStr(d.silence), d.src, d.inv)); err != nil {
			log.Printf("[hunger] nervepulse 观测写败(%s): %v", d.id, err)
		}
	}
	if len(critDead)+len(noncritDead) > 0 {
		log.Printf("[hunger] nervepulse 判读: crit死%d noncrit死%d", len(critDead), len(noncritDead))
	}
	return nil
}

// silStr 静默龄显示（O-70210——nobeat 无末搏行 silence=NULL，旧 orF
// nil→-1 打印成「静默-1s」=病态数据误导裁定；改「无搏」明示+负值钳零）。
func silStr(f *float64) string {
	if f == nil {
		return "无搏"
	}
	v := *f
	if v < 0 {
		v = 0 // 旧 census 行负值龄钳零显示（新行 census 已钳）
	}
	return fmt.Sprintf("静默%.0fs", v)
}

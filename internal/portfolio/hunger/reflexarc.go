// reflexarc.go —— O-69090 第一层机器反射弧（spec 钦定生物反射弧模型：
// 失血型枚举表驱动零裁量停件——只停/冻/缩，永不能开/放/部署；无裁量面
// 故无滥用面）。枚举册=fin_reflex_arc（fin_0330 迁移——新增枚举=业主令
// 级变更）；本件=表驱动执行器非判据源——判据全在册行 trigger_sql（迁移
// 审查面），码面只做：求值→幂等停件→烙痕行三联动。复活=第二层会话判
// 复（烙痕行载 revive_path+停件前值锚），本件永不写反向值。
package hunger

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// reflexArc 反射弧册行（fin_reflex_arc——失血型/触发/停件/复活径四列钉死）
type reflexArc struct {
	bleed, triggerDesc, triggerSQL string
	stopKind, stopKey, stopValue   string
	revivePath                     string
	enabled                        bool
}

// ProbeReflexArc 反射弧一拍（hungerTick 同槽——spec②「同拍距同数据面」
// 钦定位）：每 enabled 弧求值 trigger_sql（标量布尔表达式——含分号=
// 词表外拒防注入面，册行虽迁移审查面仍双闸）；触发→config_bool 幂等停件
// （现值已=stop_value=已停跳过——反射单向不重复写不重复烙痕）→
// 「急诊反射」烙痕行（前值+复活径随行——dispatch.sh 急诊梯见烙痕即刻
// 唤醒压过一切节流；breakglass_lib 临时斧前提同认此行）。
// 表缺席（迁移未落窗）=静默让位；弧级败=并入返回错归 hungerTick 自报位。
func (s *Sensor) ProbeReflexArc(ctx context.Context) error {
	var present bool
	if err := s.pool.QueryRow(ctx,
		`SELECT to_regclass('fin_reflex_arc') IS NOT NULL`).Scan(&present); err != nil {
		return fmt.Errorf("反射弧表在册判读败: %w", err)
	}
	if !present {
		return nil // 迁移未落窗——探针静默让位不假红（部署序窗内合法态）
	}
	rows, err := s.pool.Query(ctx, `SELECT bleed,trigger_desc,trigger_sql,
		stop_kind,stop_key,stop_value,revive_path,enabled FROM fin_reflex_arc`)
	if err != nil {
		return fmt.Errorf("反射弧册读败: %w", err)
	}
	var arcs []reflexArc
	for rows.Next() {
		var a reflexArc
		if err := rows.Scan(&a.bleed, &a.triggerDesc, &a.triggerSQL, &a.stopKind,
			&a.stopKey, &a.stopValue, &a.revivePath, &a.enabled); err != nil {
			rows.Close()
			return fmt.Errorf("反射弧册行解败: %w", err)
		}
		arcs = append(arcs, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("反射弧册行流败: %w", err)
	}
	var errs []error
	for _, a := range arcs {
		if !a.enabled {
			continue
		}
		if err := s.reflexFire(ctx, a); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", a.bleed, err))
		}
	}
	return errors.Join(errs...)
}

// reflexFire 单弧一判：触发求值→幂等停件→烙痕行。触发读败=fail-closed
// 不发（不知失血否=不裸停；弧级错上抛归拍级自报非静默）。
func (s *Sensor) reflexFire(ctx context.Context, a reflexArc) error {
	if strings.Contains(a.triggerSQL, ";") {
		return fmt.Errorf("trigger_sql 含分号——词表外拒（册行=迁移审查面仍双闸）")
	}
	var fired bool
	if err := s.pool.QueryRow(ctx,
		`SELECT COALESCE((`+a.triggerSQL+`)::boolean,false)`).Scan(&fired); err != nil {
		return fmt.Errorf("触发判据读败: %w", err)
	}
	if !fired {
		return nil
	}
	// 停件键现值（缺席=<ABSENT>——反射向安全写不判缺席，缺席键补种
	// stop_value=仍只停不放）。
	var cur *string
	err := s.pool.QueryRow(ctx,
		`SELECT value#>>'{}' FROM app_config WHERE key=$1`, a.stopKey).Scan(&cur)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("停件键现值读败 key=%s: %w", a.stopKey, err)
	}
	curVal := "<ABSENT>"
	if cur != nil {
		curVal = *cur
	}
	if curVal == a.stopValue {
		return nil // 已停——幂等静默（反射单向：只写 stop_value 永不翻回）
	}
	// 停件写：updated_by=reflex-arc 审计列留痕（guard/ddline 直写先例
	// 同径——键/值对钉死在册行，本件无裁量面故不过 DMSet 域闸：
	// 域闸防「机器自裁参数」，反射是「机器保命停件」法理另册）。
	if _, err := s.pool.Exec(ctx,
		`INSERT INTO app_config(key,value,updated_by) VALUES($1,$2::jsonb,'reflex-arc')
		 ON CONFLICT (key) DO UPDATE SET value=$2::jsonb,updated_by='reflex-arc'`,
		a.stopKey, a.stopValue); err != nil {
		return fmt.Errorf("停件写败 key=%s: %w", a.stopKey, err)
	}
	// 烙痕行（event=急诊反射——dispatch.sh 急诊梯触发源+审计永久面；
	// 前值+复活径随行=反向复活径机器可读锚，spec①「每次反射自动带
	// 反向复活径」钉死件）。
	if _, err := s.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES($1,'急诊反射',$2,$3)`,
		hungerSeat, hungerTicket,
		fmt.Sprintf("反射=%s 判据=%s 停=%s:%s 前值=%s——复活=%s",
			a.bleed, a.triggerDesc, a.stopKind, a.stopKey, curVal, a.revivePath)); err != nil {
		return fmt.Errorf("烙痕行写败（停件已落——下拍补烙痕不重停）: %w", err)
	}
	return nil
}

package hunger

import (
	"context"
	"fmt"
	"strconv"
)

// deskMechColEscClass 机制票三栏契破口升件类（fin_0296 迁移固化——
// ops_esc_valence 惧值登记）。
const deskMechColEscClass = "mech_three_col"

// deskMechThreeCol ④机制票三栏契机检（工单#51607——runbook.md:455
// 「修法/机制类票票面必填 修法候选≥2/被否方案/取舍理由」立案径零机检
// 根修）：近7d未销机制票 note 四标记全缺（修法候选/∨/①/被否）→
// mech_three_col 升件一次（deskEscOnce 无窗去重=单次）。谓词与
// scripts/audit/asserts/mech-ticket-three-col.sh 同源——锚=全量普查，
// 本件=在办面行动（claimed/rulable/susp 不碰=desklife 硬条款同
// deskDecay；断言面只钉 NOT closed 全集，两面各司其职）。
func (s *Sensor) deskMechThreeCol(ctx context.Context) error {
	rows, err := s.pool.Query(ctx, `SELECT id, left(note,60) FROM ops_ticket_desk
		WHERE filed_ts > now() - interval '7 days'
		  AND tkind='工单' AND closed IS NOT TRUE
		  AND claimed IS NOT TRUE AND susp_until IS NULL AND rulable IS NOT TRUE
		  AND tier='desk'
		  AND (note LIKE '%修法%' OR note LIKE '%机制%')
		  AND note NOT LIKE '%修法候选%'
		  AND note NOT LIKE '%∨%'
		  AND note NOT LIKE '%①%'
		  AND note NOT LIKE '%被否%'`)
	if err != nil {
		return fmt.Errorf("机制票三栏面读败: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var note string
		if err := rows.Scan(&id, &note); err != nil {
			return fmt.Errorf("机制票三栏扫败: %w", err)
		}
		if err := s.deskEscOnce(ctx, deskMechColEscClass,
			strconv.FormatInt(id, 10),
			fmt.Sprintf("机制票三栏契破口：工单#%d——修法/机制票缺修法候选≥2/被否方案/取舍理由栏（runbook.md:455契）——%s——退件或补栏交裁（desklife mechcol 单次升件）",
				id, note), 0); err != nil {
			return err
		}
	}
	return rows.Err()
}

// nervecensus.go —— O-69100 本体觉根修·件①全神经普查账：
// 业主令「这么多接口/神经/臂什么时候断了无人知道」——病种五型
// (A数据陈腐/B心跳缺席/C状态机卡死/D结构盲区/E能力缺失)逐件可数。
// 定律三普查机生：登记册=app_config ops.nerve_registry（resident_
// units.txt 人读册机读孪生——期望拍距/crit/功能不变量三型模板
// 逐神经一句成功定义=本票核心价值列）；双向diff——登记而静默=
// 病(vital=stale/nobeat);搏动而未登记=黑户神经(vital=unreg,
// 兼治病种D结构盲区:扫描集外的臂自体现形)。
// 定律一不变量定律：不测「怎么死」测「什么叫活着」——invariant
// 列=登记册钦定成功定义,watchdog(件②)按它判读非按故障枚举。
package hunger

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"
)

// nerveReg 登记册单神经（ops.nerve_registry JSON 行）。
type nerveReg struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"` // unit|organ|producer|feed
	PeriodS    int    `json:"period_s"`
	Crit       bool   `json:"crit"`
	BeatSrc    string `json:"beat_src"`              // roster:X|ops_sig:S:E|ops_seat:S|table:T:C|none
	FuncTicket string `json:"func_ticket,omitempty"` // O-69400 件③：功能证据票——
	// 该神经的 ops_event 量表 digest ticket（经济器官族）；空=纯机械活性判读
	Invariant string `json:"invariant"`
	Desc      string `json:"desc"`
}

type nerveRegistryDoc struct {
	Nerves []nerveReg `json:"nerves"`
}

var identRe = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

// resolveBeat 末搏派生——beat_src 方言四型+none;返回 (末搏,可派生)。
// 不可派生/无行=零值,false——watchdog 侧按 nobeat 判不虚构活证。
func (s *Sensor) resolveBeat(ctx context.Context, src string) (time.Time, bool) {
	parts := strings.Split(src, ":")
	if len(parts) == 0 || src == "none" || src == "" {
		return time.Time{}, false
	}
	var q string
	var args []any
	switch parts[0] {
	case "roster":
		if len(parts) != 2 {
			return time.Time{}, false
		}
		q = `SELECT last_beat FROM fin_employee_registry WHERE name=$1`
		args = []any{parts[1]}
	case "ops_sig":
		if len(parts) != 3 {
			return time.Time{}, false
		}
		q = `SELECT max(ts) FROM ops_event WHERE seat=$1 AND event=$2`
		args = []any{parts[1], parts[2]}
	case "ops_seat":
		if len(parts) != 2 {
			return time.Time{}, false
		}
		q = `SELECT max(ts) FROM ops_event WHERE seat=$1`
		args = []any{parts[1]}
	case "table":
		if len(parts) != 3 || !identRe.MatchString(parts[1]) || !identRe.MatchString(parts[2]) {
			return time.Time{}, false // 表名/列名白名单——防注入面
		}
		q = fmt.Sprintf(`SELECT max(%s) FROM %s`, parts[2], parts[1])
	default:
		return time.Time{}, false
	}
	var t *time.Time
	if err := s.pool.QueryRow(ctx, q, args...).Scan(&t); err != nil || t == nil {
		return time.Time{}, false
	}
	return *t, true
}

// nerveVital 判读（定律一：测量现实与定义的距离——静默>3×期望=病）。
// period_s<=0=事件驱/常驻无拍距期望——24h 无搏才判 stale（活性底线）。
func nerveVital(periodS int, last time.Time, hasBeat bool, src string, now time.Time) (vital, cause string) {
	if !hasBeat {
		if src == "none" {
			if periodS <= 0 {
				return "na", "" // 事件驱无搏源——静默≠死（relay/镜像族;
				// 进程活性归 unit_watch 建制面在案,不重复计病）
			}
			return "nobeat", "E" // 能力缺失——应搏而无派生源（件③ retrofit 候选）
		}
		return "nobeat", "B" // 心跳缺席——有派生源但零行
	}
	limit := 3 * time.Duration(periodS) * time.Second
	if periodS <= 0 {
		limit = 24 * time.Hour
	}
	if now.Sub(last) > limit {
		if strings.HasPrefix(src, "table:") {
			return "stale", "A" // 数据陈腐——feed/表面断供
		}
		return "stale", "B" // 心跳缺席——单元/席位/器官静默
	}
	return "alive", ""
}

// ProbeNerveCensus 普查一拍（件①——全神经枚举落 fin_nerve_census；
// 动态面=登记册神经+roster 在册器官+ops_event 席位生产面,黑户 diff
// 在本函数尾段。6h hungerTick 同槽——普查是慢变量非快照密面）。
func (s *Sensor) ProbeNerveCensus(ctx context.Context) error {
	var raw []byte
	if err := s.pool.QueryRow(ctx,
		`SELECT value::text FROM app_config WHERE key='ops.nerve_registry'`).Scan(&raw); err != nil {
		return fmt.Errorf("nerve_registry 读败: %w", err)
	}
	var doc nerveRegistryDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("nerve_registry 解败: %w", err)
	}
	if len(doc.Nerves) == 0 {
		return fmt.Errorf("nerve_registry 空册——fail-closed 不普查")
	}
	var run int64
	if err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(MAX(census_run),0)+1 FROM fin_nerve_census`).Scan(&run); err != nil {
		return err
	}
	now := time.Now()
	type row struct {
		id, kind, desc, beatSrc, inv, vital, cause string
		period                                     int
		crit                                       bool
		last                                       *time.Time
	}
	var rows []row
	// ①登记册神经（期望×末搏×判读全字段）
	for _, n := range doc.Nerves {
		last, has := s.resolveBeat(ctx, n.BeatSrc)
		var lp *time.Time
		if has {
			lp = &last
		}
		vital, cause := nerveVital(n.PeriodS, last, has, n.BeatSrc, now)
		// O-69400 件③功能不变量机读化：func_ticket 在册且机械判活——
		// 叠加功能证据链判读（搏动在∧(行动在∨有据饥饿在)，两断=功能死
		// vital=fdead 死因F）。机械判死不叠加（死因已定不掩盖）。
		if n.FuncTicket != "" && vital == "alive" {
			if fv := s.funcVital(ctx, n.FuncTicket, now); fv != "" {
				vital, cause = "fdead", fv
			}
		}
		rows = append(rows, row{id: n.ID, kind: n.Kind, desc: n.Desc, beatSrc: n.BeatSrc,
			inv: n.Invariant, period: n.PeriodS, crit: n.Crit, last: lp,
			vital: vital, cause: cause})
	}
	// ②roster 在册器官动态并入（self-beat 面——登记册外的活器官
	// 也上普查账,黑户 diff 的对照基线）。
	oreg, err := s.pool.Query(ctx,
		`SELECT name,dept,last_beat FROM fin_employee_registry WHERE status='active'`)
	if err != nil {
		return err
	}
	regIDs := map[string]bool{}
	for _, n := range doc.Nerves {
		regIDs[n.ID] = true
	}
	for oreg.Next() {
		var name, dept string
		var beat *time.Time
		if err := oreg.Scan(&name, &dept, &beat); err != nil {
			oreg.Close()
			return err
		}
		if regIDs[name] {
			continue // 登记册已覆盖同名神经——不重复落
		}
		vital, cause := "nobeat", "B"
		if beat != nil {
			vital, cause = nerveVital(0, *beat, true, "roster:"+name, now)
		}
		rows = append(rows, row{id: "organ:" + name, kind: "organ",
			desc: dept, beatSrc: "roster:" + name, period: 0, crit: false,
			last: beat, vital: vital, cause: cause,
			inv: "时序因果型——器官心跳须按拍距刷新,静默=进程内环死"})
	}
	oreg.Close()
	// ③黑户神经 diff（病种D兼治——搏动而未登记的臂自体现形）:
	// ops_event 近 7d 活跃席位∖登记册 beat_src 覆盖=unreg 行。
	covered := map[string]bool{}
	for _, n := range doc.Nerves {
		if strings.HasPrefix(n.BeatSrc, "ops_seat:") {
			covered[strings.TrimPrefix(n.BeatSrc, "ops_seat:")] = true
		}
		if strings.HasPrefix(n.BeatSrc, "ops_sig:") {
			p := strings.Split(n.BeatSrc, ":")
			if len(p) == 3 {
				covered[p[1]] = true
			}
		}
	}
	srows, err := s.pool.Query(ctx,
		`SELECT seat, max(ts) FROM ops_event
		 WHERE ts > now() - interval '7 days' GROUP BY seat`)
	if err != nil {
		return err
	}
	for srows.Next() {
		var seat string
		var last time.Time
		if err := srows.Scan(&seat, &last); err != nil {
			srows.Close()
			return err
		}
		if covered[seat] || regIDs[seat] {
			continue
		}
		rows = append(rows, row{id: "unreg:seat:" + seat, kind: "unreg",
			desc: "黑户生产面——有搏动未登记", beatSrc: "ops_seat:" + seat,
			period: 0, crit: false, last: &last, vital: "unreg", cause: "D",
			inv: "结构盲区——扫描集外的臂须入册或声明豁免"})
	}
	srows.Close()
	// 落账（批内逐行——神经数~百级,6h 拍量可忽略）。
	for _, r := range rows {
		var silence any
		if r.last != nil {
			silence = now.Sub(*r.last).Seconds()
		}
		if _, err := s.pool.Exec(ctx, `INSERT INTO fin_nerve_census
			(census_run,nerve_id,kind,descr,expected_s,last_beat_at,silence_s,
			 vital,cause_class,crit,beat_src,invariant)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
			run, r.id, r.kind, r.desc, nullInt(r.period), r.last, silence,
			r.vital, r.cause, r.crit, r.beatSrc, r.inv); err != nil {
			return fmt.Errorf("census 落行 %s 败: %w", r.id, err)
		}
	}
	log.Printf("[hunger] nerve census #%d 落行 %d（登记%d+器官动态+黑户diff）",
		run, len(rows), len(doc.Nerves))
	return nil
}

func nullInt(v int) any {
	if v <= 0 {
		return nil
	}
	return v
}

// funcDigestStale 功能证据新鲜窗——digest 契约拍距 1h（earn 侧
// digestEvery），3h=允许连丢两拍再判功能死（重启/IO 抖动宽限）。
const funcDigestStale = 3 * time.Hour

// funcAliveVerdicts 功能活性判词集——digest verdict 机读契约
// （internal/earn/digest.go econDigest；形态一般化=任一经济器官
// 产出同构 JSON 帧即入判读，census 不 import organ 内部件）。
var funcAliveVerdicts = map[string]bool{
	"action": true, "action_fail": true, "warrant": true,
}

// funcVital 功能证据链判读（O-69400 件③——invariant 列从文本升级
// 为可求值判据：搏动在∧(行动在∨有据饥饿在)）。返死因类（"F"）
// 或空串=功能证据链不断。
// 断链三源全判 fdead：①digest 末行缺席（器官从未产出判词）②末行
// 陈旧>3h（产线断）③verdict=starved（有条件无行动=功能死）或
// note 解败（契约破=证据不可读按断链 fail-safe）。
func (s *Sensor) funcVital(ctx context.Context, ticket string, now time.Time) string {
	var ts time.Time
	var note *string
	if err := s.pool.QueryRow(ctx,
		`SELECT ts,note FROM ops_event WHERE event='量表' AND ticket=$1
		 ORDER BY id DESC LIMIT 1`, ticket).Scan(&ts, &note); err != nil {
		return "F" // 零行=功能证据链从未建立
	}
	if now.Sub(ts) > funcDigestStale {
		return "F" // digest 断供——器官判词面死
	}
	if note == nil {
		return "F"
	}
	var doc struct {
		Verdict string `json:"verdict"`
	}
	if err := json.Unmarshal([]byte(*note), &doc); err != nil {
		return "F" // 契约破——证据不可读按断链
	}
	if !funcAliveVerdicts[doc.Verdict] {
		return "F" // starved=有条件无行动=功能死；未知判词同断链
	}
	return ""
}

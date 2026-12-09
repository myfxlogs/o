// depblind.go —— 依赖对活性枚举探针（T-0394 自我迭代发现层封顶件：
// 「还有类似的问题，又由谁来发现呢？」——发现缺陷形状第④层=不变量
// 机械枚举，carry_diff 盲/现货腿盲/未见的同类全是本族成员）。
//
// 语义：枚举系统全部「产者↔消费者」依赖对→逐对活性对账——产者活着
// （新鲜写入）而消费者视角零行/缺席=失明即自报，不管该盲叫什么形状。
// 探针挂饥饿拍同槽（ProbeFamilies/ProbeLegCoverage 同位省协程），只报
// 不修（修归常票）；败=上抛归 hungerTick 自报位非静默。
//
// 枚举面（票面钦四类起，①②优先③④ deferred）：
//
//	①信号对：md_signal kind 写者↔research/策略消费臂——kind 面不硬
//	  编码，复用族沉默探针同款两链派生（假想卡 data_needs 注册表链+
//	  template 命名规约链）枚举 kind→template 对；消费册外 kind（两
//	  链皆不属）=「产而活消费缺席」对（orphan——消费者缺席形失明）。
//	②腿-行情对：策略/提案各腿所需行情键↔md_ticks——腿键集=
//	  legset.ActiveSetUnion 同源表达式（订阅集/镜像谓词同串，禁自造
//	  第二套归一链）∩订阅宇宙（okx.symbols+IsUSDTInst 闸——虚构键
//	  宇宙外不求供价不炸）。
//	③表读写对（T-0405 启用）：depTablePairs 钉定谱——产表窗内有写而
//	  消表窗内零行=表读写失明（首谱 paper→fill/ops_event→链/eval→
//	  proposal 三对）。
//	④配置对（T-0405 启用）：app_config 键域×depConfigReaders 读面册——
//	  册外域=产而活零读死键 orphan 升件；册内域=常对留账恒不盲。
//	面清单快照 diff（T-0405 同件）：每拍机器可列面落批+上拍 diff，
//	  新面=升件行（facesnap.go）。
//
// 枚举器自身 fail-closed：全谱扫零对=报错升件不静默（扫不到对=枚举
// 面病灶非「零失明」）。
//
// 界碑（票面钦写明）：0384 族沉默探针=template 聚合特例先登（驱动
// kind 对拍族评估），0392 腿覆盖探针=单键覆盖特例；本件=产者↔消费者
// 对粒度一般化面——重复报由签名去重吸收（同窗 24h 对签名+产者/消费
// 者自然键三键去重：特例探针已报同对象即吸收不重复升）。
package hunger

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	// depblindSignalDays 信号对窗（天）——族沉默探针同款 7d 口径（md_signal
	// 状态表同键最新赢，窗内行数=窗内鲜键数非流水量）。
	depblindSignalDays = 7
	// depblindLegFreshMin 腿行情新鲜窗（分钟）——腿覆盖同款 10min 口径：
	// 判单键覆盖非面死，低流动腿安静间隙免误报。
	depblindLegFreshMin = 10
	// depblindScanRecvFreshMin 粗扫活性新鲜窗（分钟）——recv_ts 口径 60min
	// 同消费者 quotes_face scanFreshSQL（cmd/core/quotes_face.go）实容忍；
	// 旧径计 ts（venue 行情戳）10min 窗——产者 REST 让位环 10-60min
	// 静默虚火而消费者实未盲（工单#49710/升件#49697 实证）。
	depblindScanRecvFreshMin = 60
	// depblindDedupHours 同窗去重——同对签名 24h 至多一报（esc_class+
	// esc_scope 等值键，结构性限度同族沉默探针先例）。
	depblindDedupHours = 24
	// depblindEscClass 升件类（判类册登记词——观测盲区类升件，同族先例）。
	depblindEscClass = "观测盲"
	// depblindTicket 探针归属票号（例行行携环票号同 T-0384 例）。
	depblindTicket = "T-0394"
	// depblindTableDays 表读写对窗（天）——③族产/消同窗口径（信号对同款
	// 7d：paper→fill/eval→proposal 链周节奏同窗；ops_event→链对写频高
	// 同窗足够显形链死）。
	depblindTableDays = 7
)

// depPair 依赖对（枚举器产物——产者↔消费者活性断言对象）。
type depPair struct {
	sig            string // 对签名（dep_blind key/esc_scope——逐对唯一）
	family         string // 枚举族（signal|leg|table|config）
	producer       string // 产者键（kind/inst/表键/键域）
	consumer       string // 消费者键（template/inst/表键/读者标签）
	consumerAbsent bool   // 消费册缺席形（orphan kind/死键域——产而活零读）
	prodSQL        string // ③族产者窗内行数 SQL（钉定谱常量——余族空）
	consSQL        string // ③族消费者窗内行数 SQL
}

// depBlindWhitelist 注册式豁免面——合法「产而未读」基线落位点：首跑全谱
// 人工过一次后，合法未读对在此登记。key=对签名（'…*' 尾=前缀通配——如
// 'signal:macro_*→∅' 一族）；value=理由键（每豁免附理由——注册式不静默：
// 豁免对同窗落「依赖对豁免」行留账，非暗吞）。
var depBlindWhitelist = map[string]string{
	// xvenue-carry 族=exec.xvenue_open 暗发闸关（fin_0142 默认 false，
	// 裁决#3630 钦定——钱径新径灰度铁律，彩排过前 eval 零产=闸后预期态
	// 非断供）：四对产者在产而消费者零视野属合法产而未读，注册豁免
	// （升件#8982/84/86/88 同根，处置证据=app_config 实测+族沉默销例#8846）。
	// O-99620：理由键绑动态前提——depExemptPremiseDead 每拍实读闸态，
	// 闸开=前提灭失豁免自动失效失明照报（静态豁免压真失明升件#97253-56
	// 在案实证：闸=true 已开而豁免行每拍照压）。
	"signal:carry_diff→xvenue-carry":    "xvenue_open_gate",
	"signal:xvenue_spread→xvenue-carry": "xvenue_open_gate",
	"signal:mt5_swap→xvenue-carry":      "xvenue_open_gate",
	"signal:depth5→xvenue-carry":        "xvenue_open_gate",
}

// depBlindExempt 豁免判定（精确签名优先，'*' 尾前缀通配次——理由键随行）。
func depBlindExempt(sig string) (string, bool) {
	if r, ok := depBlindWhitelist[sig]; ok {
		return r, true
	}
	for k, r := range depBlindWhitelist {
		if strings.HasSuffix(k, "*") && strings.HasPrefix(sig, k[:len(k)-1]) {
			return r, true
		}
	}
	return "", false
}

// ProbeDeps 依赖对活性枚举探针一拍：枚举全谱对→逐对活性对账→失明对落
// 「依赖对失明」行+观测盲升件。枚举空集=fail-closed 报错（上抛自报）。
func (s *Sensor) ProbeDeps(ctx context.Context) error {
	pairs, err := s.enumerateDeps(ctx)
	if err != nil {
		return err
	}
	if len(pairs) == 0 {
		return errors.New("依赖对枚举器空集——fail-closed（扫不到对=枚举面病灶非零失明）")
	}
	if err := s.depCensus(ctx, pairs); err != nil {
		return fmt.Errorf("依赖对清单行: %w", err)
	}
	// 工单#54473 腿族新入集键宽限册维护（coverage coverSeen 同构——键
	// 入集→订阅→采集→桥投影全链分钟级，键龄内判盲=结构性假阳）：
	// 每拍按当集重建——在集键保首见戳/新键落今戳/离集键除册复入重计。
	{
		now := s.now()
		seen := make(map[string]time.Time)
		for _, p := range pairs {
			if p.family != "leg" {
				continue
			}
			first, ok := s.depLegSeen[p.producer]
			if !ok {
				first = now
			}
			seen[p.producer] = first
		}
		s.depLegSeen = seen
	}
	var errs []error
	for _, p := range pairs {
		if err := s.probeDep(ctx, p); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", p.sig, err))
		}
	}
	// T-0405 面清单快照 diff 同拍（facesnap.go——「该建未建」类残余：
	// 每拍机器可列面落批+上拍 diff，新面=升件行；败情并入拍级错非静默）。
	if err := s.probeFaceDiff(ctx, pairs); err != nil {
		errs = append(errs, fmt.Errorf("面清单diff: %w", err))
	}
	return errors.Join(errs...)
}

// probeDep 单对活性对账：豁免面先判（注册式——豁免对同窗落「依赖对豁免」
// 行非暗吞）→产者/消费者窗内行数→失明判定→签名去重→失明行+升件。
func (s *Sensor) probeDep(ctx context.Context, p depPair) error {
	if reason, ok := depBlindExempt(p.sig); ok && !s.depExemptPremiseDead(reason) {
		return s.depExemptRow(ctx, p, reason)
	}
	// 腿对让位面：唯一需求源=晋级提名 open 行→subreq 对专管（同键超龄
	// 零产归晋级滞留径——提名周期<拾取拍先火=#13757/#10046 两发根修）。
	if p.family == "leg" {
		if only, err := s.legSubReqOnly(ctx, p.producer); err != nil {
			return fmt.Errorf("腿subreq独占读败: %w", err)
		} else if only {
			return nil
		}
	}
	prodN, consN, err := s.depCounts(ctx, p)
	if err != nil {
		return err
	}
	blind := prodN > 0 && (p.consumerAbsent || consN == 0)
	switch p.family {
	case "leg", "scan":
		blind = prodN == 0 // 产者死（行情行/粗扫行零新鲜）而需求在册=失明
	case "subreq":
		blind = prodN > 0 && consN == 0 // 请求超龄在册而同键 tick 零新鲜=晋级滞留
	}
	if !blind {
		return nil
	}
	// 工单#54473 腿族新入集键宽限：键龄<coverNewGraceMin（coverage 同源
	// 常数——订阅→采集→投影全链延迟上界同物理径）不判盲；册缺键=
	// 保守照判（册维护在 ProbeDeps 拍首——缺键=非本拍新入形不虚构宽限）。
	if p.family == "leg" {
		if first, ok := s.depLegSeen[p.producer]; ok &&
			s.now().Sub(first) < coverNewGraceMin*time.Minute {
			return nil
		}
	}
	// O-46378 修二：signal 对消费者族死活性闸——「族死≠眼瞎」（lesson#97
	// canon）：消费者 template_ref 族 fin_strategy 零活员（有退役行∧
	// NOT EXISTS 非退役=deadStrategyTemplates 单源谓词，同修一 premise_dead
	// 抽件复用禁两套判据）→eval 零产=族死正常态非失明，落「依赖对豁免」
	// 行留账免报（实证：signal:basis_ann→quarter_basis_long/perp_quarter_
	// spread 双族全退役各6/6 误报 #36198）。零 fin_strategy 行族不在死集
	// =照报（族死须退役实证非缺席推断——改判据先列全错路枚举 canon 同律；
	// 研究臂零仓模板失明照捕）。懒加载：仅 blind 在案对才查，逐对重查免。
	if p.family == "signal" && !p.consumerAbsent {
		dead, err := s.deadStrategyTemplates(ctx)
		if err != nil {
			return fmt.Errorf("消费者族活性读败: %w", err)
		}
		if dead[strings.ReplaceAll(p.consumer, "-", "_")] {
			return s.depExemptRow(ctx, p, "consumer_family_retired")
		}
	}
	var dup int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='升件' AND esc_scope=ANY($1)
		AND ts>now()-make_interval(hours=>$2)`,
		p.dedupScopes(), depblindDedupHours).Scan(&dup); err != nil {
		return fmt.Errorf("同窗去重读败: %w", err)
	}
	if dup > 0 {
		return nil // 本对/特例探针同窗已报同对象——签名去重吸收
	}
	cons := p.consumer
	consNStr := fmt.Sprintf("%d", consN)
	if p.consumerAbsent {
		cons = "∅（消费册缺席——两链派生零命中）"
		consNStr = "缺席"
	}
	win := fmt.Sprintf("%dd", depblindSignalDays)
	switch p.family {
	case "leg", "subreq":
		win = fmt.Sprintf("%dmin", depblindLegFreshMin)
	case "scan":
		win = fmt.Sprintf("%dmin", depblindScanRecvFreshMin)
	case "table":
		win = fmt.Sprintf("%dd", depblindTableDays)
	case "config":
		win = "在册"
	}
	note := fmt.Sprintf("kind=dep_blind key=%s family=%s 产者=%s 产者窗内行=%d 消费者=%s 消费者窗内行=%s 窗=%s",
		p.sig, p.family, p.producer, prodN, cons, consNStr, win)
	if _, err := s.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES($1,'依赖对失明',$2,$3)`,
		hungerSeat, depblindTicket, note); err != nil {
		return fmt.Errorf("依赖对失明行: %w", err)
	}
	if _, err := s.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,esc_class,esc_scope)
		VALUES($1,'升件',$2,$3,$4,$5)`,
		hungerSeat, depblindTicket,
		fmt.Sprintf("依赖对失明 %s：产者 %s 窗内行=%d 而消费者 %s 行=%s——产者活消费者零视野依赖对失明（探针只报不修，修归常票/饥饿响应）",
			p.sig, p.producer, prodN, cons, consNStr),
		depblindEscClass, p.sig); err != nil {
		return fmt.Errorf("升件行: %w", err)
	}
	return nil
}

// dedupScopes 签名去重吸收面：本对签名+产者键+消费者自然键三键——
// 0384（esc_scope=template）/0392（esc_scope=inst）特例探针同窗已报同
// 对象即吸收不重复升；缺席消费者对零消费者键不入集。
func (p depPair) dedupScopes() []string {
	out := []string{p.sig, p.producer}
	if p.consumer != "" && !p.consumerAbsent {
		out = append(out, p.consumer)
	}
	return out
}

// depCounts 对窗内行数对账见 depcount.go（O-46378 行数棘轮拆分随迁件）。

// depExemptRow 豁免对落账（注册式不静默——「依赖对豁免」行同窗 24h 至多
// 一行携理由键；豁免疫判本身不入升件面）。
func (s *Sensor) depExemptRow(ctx context.Context, p depPair, reason string) error {
	var dup int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='依赖对豁免' AND note LIKE $1
		AND ts>now()-make_interval(hours=>$2)`,
		"key="+p.sig+" %", depblindDedupHours).Scan(&dup); err != nil {
		return fmt.Errorf("豁免去重读败: %w", err)
	}
	if dup > 0 {
		return nil
	}
	_, err := s.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES($1,'依赖对豁免',$2,$3)`,
		hungerSeat, depblindTicket,
		fmt.Sprintf("key=%s 理由键=%s——依赖对豁免留账（注册册/族活性闸不静默）", p.sig, reason))
	return err
}

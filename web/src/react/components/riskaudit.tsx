// riskaudit.tsx —— 仓位风险审计卡（O-54618 B6）：风险单位化审计面——
// summary（NAV/保证金U/原子数/缺输入/超近帽数）+族聚合表（帽=族级
// 约束权威行）+原子表（五源敞口逐行）+质量标中文显（missing/proxy/
// stale 显式禁冒充）。后端判态全算定（GetRiskAudit 请求时现算），
// 前端零判据零计算只渲。
import { client } from "../api";
import { useLive } from "../hooks";
import { Card, ErrorState, Skeleton, UtcClock } from "./ui";
import { pbDate } from "./fmt";
import { cn, TEMPLATE_CN } from "./labels";
import type { RiskAuditAtom } from "../../gen/dashboardv1/core_pb";

// —— 质量词表中文册（canonical §四机读 flag——未列值 cn() 兜底不裸透）——
export const RA_QUALITY_CN: Record<string, string> = {
	ok: "正常",
	no_runit: "R单位缺",
	no_unit_notional: "单位名义缺",
	no_f_active: "f帽键缺",
	nav_missing_or_stale: "NAV缺/陈",
	margin_exact: "保证金实额",
	margin_proxy: "保证金估算",
	margin_missing: "保证金缺",
	margin_not_applicable: "保证金不适用",
	direction_unmeasured: "方向未测",
	unit_estimated: "单位估算",
	grid_upper_bound: "网格上界",
	stale_source: "源陈",
	not_applicable: "不适用",
	insufficient_input: "输入不足",
};

// —— 帽态中文册（判态全后端算定——前端零判据）——
export const RA_CAP_CN: Record<string, string> = {
	no_cap: "无帽",
	under_cap: "帽内",
	near_cap: "近帽",
	over_cap: "超帽",
	partial_cap: "部分可测",
};

// —— 原子类中文册（kind=五源原子键）——
export const RA_KIND_CN: Record<string, string> = {
	position: "持仓",
	bot: "网格",
	cmc_pos: "CMC",
	trx_liquid: "TRX活仓",
	trx_stake: "TRX质押",
	holding_reserve: "停泊",
	holding_earn_flexible: "Earn",
	holding_spot_dust: "现货",
};

const fmtUsd = (v?: number) =>
  v === undefined
    ? "—"
    : "$" + v.toLocaleString("zh-CN", { maximumFractionDigits: 0 });

const capCls = (s: string) =>
  s === "over_cap" ? "u-bad" : s === "near_cap" || s === "partial_cap" ? "u-amber" : "";

// raQuality 质量标渲染——逐 flag 中文翻译行（多标并列，缺=正常）。
function RaQuality({ a }: { a: RiskAuditAtom }) {
	const qs = a.qualityFlags.filter((q) => q !== "ok");
	if (qs.length === 0) return <span className="ink-3">—</span>;
	return (
		<span>
			{qs.map((q) => (
				<span key={q} className={"ra-flag " + capCls(q === "no_runit" ? "over_cap" : "")} title={q}>
					{cn(RA_QUALITY_CN, q)}
				</span>
			))}
		</span>
	);
}

// RiskAuditView 纯渲件（domtest 直渲面——数据件与渲件分离，同
// QuoteBoardView 范式）。props 件全 proto 形零转换。
export function RiskAuditView({ summary: s, rows, families: fams }: {
	summary: import("../../gen/dashboardv1/core_pb").RiskAuditSummary;
	rows: RiskAuditAtom[];
	families: import("../../gen/dashboardv1/core_pb").RiskAuditFamily[];
}) {
	return (
		<>
			<div className="ra-summary">
				<span title="NAV 单源——缺/陈时审计照常出示缺即显">
					NAV {s.navOk ? fmtUsd(s.navUsd) : <b className="u-amber">缺/陈</b>}
				</span>
				<span title="组合保证金占用率 Σused/Σequity">
					保证金U {s.marginU === undefined ? "—" : (s.marginU * 100).toFixed(1) + "%"}
				</span>
				<span>原子 {String(s.atoms)}</span>
				<span className={s.missingInputs > 0n ? "u-amber" : ""}>
					缺输入 {String(s.missingInputs)}
				</span>
				<span className={s.overCap > 0n ? "u-bad" : ""}>
					超帽 {String(s.overCap)}
				</span>
				<span className={s.nearCap > 0n ? "u-amber" : ""}>
					近帽 {String(s.nearCap)}
				</span>
				<span className="ink-3 mono">{pbDate(s.asOf)?.toISOString().slice(11, 16)}</span>
			</div>
			{s.navWarnings.length > 0 && (
				<div className="ink-3 ra-warns">
					{s.navWarnings.map((w) => (
						<span key={w} className="ra-flag" title={w}>
							{cn(RA_QUALITY_CN, w.replace(/^insufficient:/, "insufficient_input"), "读缺")}
						</span>
					))}
				</div>
			)}
			{fams.length > 0 && (
				<div className="table-scroll">
				<table className="rows sub">
					<thead>
						<tr>
							<th>族</th>
							<th className="num">原子</th>
							<th className="num">缺输入</th>
							<th className="num">单位数</th>
							<th className="num">最大可信亏</th>
							<th className="num">隐含f</th>
							<th className="num">R帽</th>
							<th className="num">利用率</th>
							<th>帽态</th>
						</tr>
					</thead>
					<tbody>
						{fams.map((f) => (
							<tr key={f.fam} className={capCls(f.capState)}>
								<td>{cn(TEMPLATE_CN, f.fam)}</td>
								<td className="num">{String(f.atoms)}</td>
								<td className={f.missingCount > 0n ? "num u-amber" : "num"}>{String(f.missingCount)}</td>
								<td className="num mono">{f.unitNTotal === undefined ? "—" : f.unitNTotal.toFixed(2)}</td>
								<td className="num mono">{fmtUsd(f.maxLossTotal)}</td>
								<td className="num mono">{f.impliedFTotal === undefined ? "—" : (f.impliedFTotal * 100).toFixed(2) + "%"}</td>
								<td className="num mono">{f.nCap === undefined ? "—" : f.nCap.toFixed(0)}</td>
								<td className="num mono">{f.capUtilization === undefined ? "—" : (f.capUtilization * 100).toFixed(0) + "%"}</td>
								<td className={capCls(f.capState)} title={f.capState || undefined}>{cn(RA_CAP_CN, f.capState)}</td>
							</tr>
						))}
					</tbody>
				</table>
				</div>
			)}
			{rows.length === 0 ? (
				<div className="ink-3">无敞口原子在案——各源空仓如实示</div>
			) : (
				<div className="table-scroll">
				<table className="rows">
					<thead>
						<tr>
							<th>原子</th>
							<th>族</th>
							<th>venue</th>
							<th>标的</th>
							<th>方向</th>
							<th className="num">名义</th>
							<th className="num">净额</th>
							<th className="num">保证金</th>
							<th className="num">单位名义</th>
							<th className="num">单位数</th>
							<th className="num">R单位</th>
							<th className="num">最大可信亏</th>
							<th className="num">隐含f</th>
							<th>帽态</th>
							<th>质量</th>
						</tr>
					</thead>
					<tbody>
						{rows.map((a) => (
							<tr key={a.atomKey}>
								<td title={a.atomKey}>{cn(RA_KIND_CN, a.kind)}{a.stale ? <span className="ink-3">·陈</span> : null}</td>
								<td title={a.fam || undefined}>{a.fam ? cn(TEMPLATE_CN, a.fam) : "—"}</td>
								<td>{a.venue || "—"}</td>
								<td>{a.inst || a.coin || "—"}</td>
								<td className="mono">{a.direction || "—"}</td>
								<td className="num mono">{fmtUsd(a.grossUsd)}</td>
								<td className="num mono">{fmtUsd(a.netUsd)}</td>
								<td className="num mono" title={a.marginQuality || undefined}>{fmtUsd(a.marginUsd)}</td>
								<td className="num mono">{fmtUsd(a.unitNotionalUsd)}</td>
								<td className="num mono">{a.unitN === undefined ? "—" : a.unitN.toFixed(2)}</td>
								<td className="num mono">{fmtUsd(a.rUnitUsd)}</td>
								<td className="num mono">{fmtUsd(a.maxLossUsd)}</td>
								<td className="num mono">{a.impliedF === undefined ? "—" : (a.impliedF * 100).toFixed(2) + "%"}</td>
								<td className={capCls(a.capState)} title={a.capState || undefined}>{cn(RA_CAP_CN, a.capState)}</td>
								<td><RaQuality a={a} /></td>
							</tr>
						))}
					</tbody>
				</table>
				</div>
			)}
		</>
	);
}

// RiskAuditCard 仓位风险审计卡——请求时现算读面（零轮询——
// ev_position/ev_account/ev_strategy 信号驱动重取）。
export function RiskAuditCard() {
	const lv = useLive(["ev_position", "ev_account", "ev_strategy"], () =>
		client.getRiskAudit({})
	);
	const s = lv.data?.summary;
	const rows = lv.data?.rows ?? [];
	const fams = lv.data?.families ?? [];
	return (
		<Card title="仓位风险审计" extra={<UtcClock />}>
			{lv.loading && !lv.data ? (
				<Skeleton rows={4} />
			) : lv.err && !lv.data ? (
				<ErrorState msg={lv.err} onRetry={lv.reload} />
			) : !s ? (
				<ErrorState msg="读面无件" onRetry={lv.reload} />
			) : (
				<RiskAuditView summary={s} rows={rows} families={fams} />
			)}
		</Card>
	);
}

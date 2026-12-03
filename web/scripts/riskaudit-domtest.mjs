// riskaudit-domtest.mjs —— O-54618 仓位风险审计卡 DOM 断言（范式同
// quoteboard-domtest.mjs：RiskAuditView 纯渲件+renderToStaticMarkup+
// esbuild 捆扎零新依赖）。断言锚：①summary 五读数面（NAV/保证金U/原子/
// 缺输入/超近帽+asof）+NAV 缺态显「缺/陈」不假零；②族聚合行帽态中文
// 册（超帽/近帽/帽内/无帽）+单位数/最大亏/R帽/利用率渲出；③原子表
// 五类 kind 中文册+族名册+spec 必需列（venue/方向/净额/保证金/单位名义/
// 帽态）+质量标中文（R单位缺/保证金实额/网格上界/方向未测/不适用——裸机词
// 禁入可见面）；④空仓原子=「无敞口原子在案」显缺；⑤NAV 警告行渲出
// （tron 链上本金口径警）。
// 运行：node scripts/riskaudit-domtest.mjs（web/ 下）。
import { build } from "esbuild";
import { mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, dirname } from "node:path";
import { pathToFileURL, fileURLToPath } from "node:url";

const webRoot = join(dirname(fileURLToPath(import.meta.url)), "..");
const comp = join(webRoot, "src", "react", "components", "riskaudit.tsx").replaceAll("\\", "/");

const entry = `
import { renderToStaticMarkup } from "react-dom/server";
import { createElement as h } from "react";
import { RiskAuditView } from "${comp}";
export { renderToStaticMarkup, h, RiskAuditView };
`;

const res = await build({
	stdin: { contents: entry, resolveDir: webRoot, loader: "ts", sourcefile: "riskaudit-domtest-entry.ts" },
	bundle: true, write: false, format: "esm", platform: "node",
	jsx: "automatic", logLevel: "silent",
	banner: { js: `import { createRequire } from "node:module"; const require = createRequire(import.meta.url); globalThis.window ??= { location: { origin: "http://domtest" } };` },
});
const tmp = mkdtempSync(join(tmpdir(), "radt-"));
const outFile = join(tmp, "entry.mjs");
writeFileSync(outFile, res.outputFiles[0].text);
const { renderToStaticMarkup, h, RiskAuditView } = await import(pathToFileURL(outFile).href);

const nowS = Math.floor(Date.now() / 1000);
const summary = (over = {}) => ({
	asOf: { seconds: BigInt(nowS), nanos: 0 }, navUsd: 120000, navOk: true,
	navWarnings: [], atoms: 7n, missingInputs: 2n, marginU: 0.027,
	overCap: 0n, nearCap: 0n, ...over,
});
const atom = (key, kind, over = {}) => ({
	atomKey: key, kind, refId: "1", fam: "", venue: "okx", inst: "BTC-USDT-SWAP",
	coin: "BTC", direction: "short_perp", state: "open", grossUsd: 50,
	netUsd: -50, cluster: "", stale: false, asof: { seconds: BigInt(nowS - 3600), nanos: 0 },
	marginQuality: "margin_proxy", capState: "no_cap", qualityFlags: ["ok"], ...over,
});
const fam = (name, over = {}) => ({
	fam: name, atoms: 2n, unitNTotal: 0.005, maxLossTotal: 7.6,
	impliedFTotal: 0.000063, fActive: 0.1, nCap: 7, capUtilization: 0.0007,
	capState: "under_cap", missingCount: 0n, ...over,
});

let fails = 0;
const ck = (name, html, segs, absent = []) => {
	for (const s of segs) {
		if (!html.includes(s)) { console.error(`✗ ${name} 缺段: ${s}`); fails++; }
	}
	for (const s of absent) {
		if (html.includes(s)) { console.error(`✗ ${name} 禁段: ${s}`); fails++; }
	}
	if (segs.every(s => html.includes(s)) && absent.every(s => !html.includes(s)))
		console.log(`✓ ${name}`);
};

// ① summary 全读数+asof
{
	const html = renderToStaticMarkup(h(RiskAuditView, {
		summary: summary(), rows: [], families: [],
	}));
	ck("①summary 面", html, ["NAV $120,000", "保证金U 2.7%", "原子 7", "缺输入 2", "超帽 0", "近帽 0", "无敞口原子在案"]);
}
// ② NAV 缺态+警告行
{
	const html = renderToStaticMarkup(h(RiskAuditView, {
		summary: summary({ navOk: false, navUsd: undefined, navWarnings: ["nav_missing_or_stale", "nav_scope:tron_offchain"] }),
		rows: [], families: [],
	}));
	ck("②NAV缺/陈+警告", html, ["缺/陈", "NAV缺/陈"], []);
}
// ③ 族聚合帽态中文册（含 partial_cap 部分可测欠判+缺输入列）
{
	const html = renderToStaticMarkup(h(RiskAuditView, {
		summary: summary({ overCap: 1n }),
		rows: [],
		families: [
			fam("dir_perp_mom"),
			fam("grid_spot", { capState: "over_cap", capUtilization: 1.05, nCap: 30, unitNTotal: 31.5 }),
			fam("mt5_dir_mom", { capState: "partial_cap", missingCount: 2n, capUtilization: 0.5, nCap: 10, unitNTotal: 5 }),
		],
	}));
	ck("③族帽态中文", html, ["方向动量·探针", "现货网格", "MT5方向动量", "帽内", "超帽", "部分可测", "缺输入", "隐含f", "R帽", "利用率"], [">dir_perp_mom<", ">grid_spot<", ">mt5_dir_mom<", ">under_cap<", ">over_cap<", ">partial_cap<"]);
}
// ④ 原子行质量标中文+kind 册
{
	const html = renderToStaticMarkup(h(RiskAuditView, {
		summary: summary(),
		rows: [
			atom("pos#1", "position", { fam: "dir_perp_mom", unitN: 0.005, rUnitUsd: 1520, maxLossUsd: 7.6, impliedF: 0.000063, unitNotionalUsd: 10000, marginUsd: 50, capState: "under_cap", qualityFlags: ["margin_proxy"] }),
			atom("bot#3", "bot", { fam: "grid_spot", inst: "BTC-USDT", direction: "", grossUsd: 10000, netUsd: undefined, unitN: 50, rUnitUsd: 200, unitNotionalUsd: 200, capState: "over_cap", qualityFlags: ["margin_not_applicable", "direction_unmeasured", "grid_upper_bound"], marginQuality: "margin_not_applicable" }),
			atom("cmc#7:XAUUSD:sell", "cmc_pos", { venue: "cmc", inst: "XAUUSD", coin: "XAUUSD", direction: "Sell", grossUsd: 10758, netUsd: -10758, qualityFlags: ["margin_exact", "no_runit"], marginQuality: "margin_exact", marginUsd: 2151 }),
			atom("trx#liquid", "trx_liquid", { coin: "TRX", inst: "", grossUsd: 42000, qualityFlags: ["margin_not_applicable", "not_applicable"] }),
			atom("hold#9", "holding_earn_flexible", { inst: "", coin: "USDT", grossUsd: 5000, qualityFlags: ["not_applicable"] }),
		],
		families: [],
	}));
	ck("④原子质量标中文", html, [
		"持仓", "网格", "CMC", "TRX活仓", "Earn",
		"保证金估算", "保证金不适用", "方向未测", "网格上界",
		"保证金实额", "R单位缺", "不适用",
		// spec 必需列头+行值（venue/方向/保证金/单位名义/帽态+净额）。
		"venue", "方向", "净额", "保证金", "单位名义", "帽态",
		"okx", "cmc", "short_perp", "Sell", "$2,151", "$10,000",
		"帽内", "超帽", "无帽",
		// 机词禁作可见文本节点（title= 悬停留原机读词是钦定形）。
	], [">margin_proxy<", ">margin_exact<", ">no_runit<", ">direction_unmeasured<", ">grid_upper_bound<", ">not_applicable<", ">under_cap<", ">over_cap<", ">no_cap<"]);
}
// ⑤ 缺输入计数+stale 陈标
{
	const html = renderToStaticMarkup(h(RiskAuditView, {
		summary: summary({ missingInputs: 3n, nearCap: 1n }),
		rows: [atom("bot#8", "bot", { stale: true, grossUsd: 9000 })],
		families: [fam("grid_spot", { capState: "near_cap", capUtilization: 0.85 })],
	}));
	ck("⑤缺输入+陈+近帽", html, ["缺输入 3", "近帽 1", "·陈", "近帽"], []);
}

console.log(fails === 0 ? "riskaudit domtest: 全绿" : `riskaudit domtest: ${fails} 红`);
process.exit(fails === 0 ? 0 : 1);

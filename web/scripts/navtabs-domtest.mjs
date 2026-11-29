// navtabs-domtest.mjs —— O-46130 手机底栏/桌面侧栏导航渲染断言（范式：
// renderToStaticMarkup+esbuild 捆扎，零新依赖）。
// 断言锚：①tabbar/侧栏 nav 同吃 ROUTES.filter(nav!==false)——6 tab 定案
// （机赚如何/账怎么走的/要我办啥/它怎样/TRX盘怎样/递东西）；②/onboard
// nav:false 出主导航但页留——侧栏底+顶栏 aux 小链各一；③TRX 钉死在册。
// 路由表单源=src/react/routes.tsx（main.tsx 与本测同吃——表外复制=假绿）。
// 运行：node scripts/navtabs-domtest.mjs（web/ 下）。
import { build } from "esbuild";
import { mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, dirname } from "node:path";
import { pathToFileURL } from "node:url";
import { fileURLToPath } from "node:url";

const webRoot = join(dirname(fileURLToPath(import.meta.url)), "..");
const reactRoot = join(webRoot, "src", "react").replaceAll("\\", "/");
const shell = join(reactRoot, "Shell.tsx").replaceAll("\\", "/");
const routes = join(reactRoot, "routes.tsx").replaceAll("\\", "/");

const entry = `
import { renderToStaticMarkup } from "react-dom/server";
import { createElement as h } from "react";
import { Shell } from "${shell}";
import { ROUTES } from "${routes}";
export { renderToStaticMarkup, h, Shell, ROUTES };
`;

const res = await build({
	stdin: { contents: entry, resolveDir: webRoot, loader: "ts", sourcefile: "navtabs-domtest-entry.ts" },
	bundle: true, write: false, format: "esm", platform: "node",
	jsx: "automatic", logLevel: "silent",
	// chart.tsx 顶链 import uPlot.min.css——SSR 断言不需要样式，css 落空件。
	loader: { ".css": "empty" },
	// Shell→api.ts 顶链 window.location.origin 建 transport；useState 初始化器
	// 读 window.location.pathname/documentElement.dataset/matchMedia——垫伪窗
	// 只为捆扎求值过（断言走 renderToStaticMarkup，effect 不跑）。
	banner: { js: `import { createRequire } from "node:module"; const require = createRequire(import.meta.url);
globalThis.window ??= { location: { origin: "http://domtest", pathname: "/" }, matchMedia: () => ({ matches: false }), addEventListener(){}, removeEventListener(){}, dispatchEvent(){}, history: { pushState(){} } };
globalThis.document ??= { documentElement: { dataset: {} }, addEventListener(){}, removeEventListener(){} };
globalThis.localStorage ??= { getItem: () => null, setItem(){} };
globalThis.devicePixelRatio ??= 1;
globalThis.matchMedia ??= () => ({ matches: false, media: "", addEventListener(){}, removeEventListener(){}, addListener(){}, removeListener(){}, dispatchEvent: () => true });
globalThis.CustomEvent ??= class CustomEvent { constructor(type, init) { this.type = type; Object.assign(this, init); } };` },
});
const tmp = mkdtempSync(join(tmpdir(), "navtabs-"));
const outFile = join(tmp, "entry.mjs");
writeFileSync(outFile, res.outputFiles[0].text);
const { renderToStaticMarkup, h, Shell, ROUTES } = await import(pathToFileURL(outFile).href);

let fail = 0, n = 0;
const check = (name, cond) => { n++; console.log(`${cond ? "PASS" : "FAIL"} ${name}`); if (!cond) fail++; };

const html = renderToStaticMarkup(h(Shell, { routes: ROUTES }, h("div", null, "page")));

// ①表本体：7 路由、恰 1 条 nav:false=/onboard
check("①路由表 7 条", ROUTES.length === 7);
check("①nav:false 恰 /onboard 一条", ROUTES.filter((r) => r.nav === false).length === 1
	&& ROUTES.find((r) => r.nav === false)?.path === "/onboard");
check("①主导航面=6", ROUTES.filter((r) => r.nav !== false).length === 6);

// ②tabbar（手机底栏）：恰 6 个 <a>、六签文案全中、/onboard 不在
const tabbar = html.match(/<nav class="tabbar">([\s\S]*?)<\/nav>/)?.[1] ?? "";
const tabLinks = tabbar.match(/<a /g) || [];
check("②tabbar 链接数=6", tabLinks.length === 6);
for (const label of ["机赚如何", "账怎么走的", "要我办啥", "它怎样", "TRX盘怎样", "递东西"]) {
	check(`②tabbar 签「${label}」`, tabbar.includes(`>${label}<`));
}
check("②tabbar 无 /onboard", !tabbar.includes('href="/onboard"'));

// ③桌面侧栏 nav 同面 6 条+aux 小链各一（侧栏底「怎么接进来」+顶栏「接入」）
const sideNav = html.match(/<aside class="side">([\s\S]*?)<\/aside>/)?.[1] ?? "";
const sideLinks = sideNav.match(/<nav>([\s\S]*?)<\/nav>/)?.[1] ?? "";
check("③侧栏 nav 链接数=6", (sideLinks.match(/<a /g) || []).length === 6);
check("③侧栏主 nav 无 /onboard", !sideLinks.includes('href="/onboard"'));
check("③侧栏底 aux 链=/onboard", /aux-link[^>]*href="\/onboard"/.test(sideNav));
check("③顶栏 aux 链=/onboard", /topbar[\s\S]*aux-link[^>]*href="\/onboard"/.test(html));

console.log(`—— ${n - fail}/${n} PASS`);
process.exit(fail ? 1 : 0);

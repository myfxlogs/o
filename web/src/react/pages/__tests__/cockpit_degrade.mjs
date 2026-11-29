// act_degrade 桩测（O-46130 改锚——原锚 Cockpit.tsx 已删，sec/SecBoundary
// 缺段降级语义随件迁 Act.tsx；money 缺段语义迁 Home.tsx overview.money
// 空集显缺。等价现有面——vitest 无基建，node 直跑）：sec 语义仿真+源件锚断言。
import { readFileSync } from 'fs';
const act = readFileSync(new URL('../Act.tsx', import.meta.url), 'utf8');
const home = readFileSync(new URL('../Home.tsx', import.meta.url), 'utf8');
let fails = 0;
const ck = (name, cond) => { if (!cond) { console.error('FAIL', name); fails = 1; } };
// ①sec 边界在册+缺失段显缺非掀页（Act.tsx——armed 段等）
ck('sec 定义', /const sec = \(name: string, el: ReactNode\)/.test(act));
ck('SecBoundary 类', /class SecBoundary extends Component/.test(act));
ck('缺注文', /该段数据缺/.test(act));
ck('missing 源=d.missing', /const miss = new Set\(d\.missing\)/.test(act));
// ②money 缺段不裸链——Home.tsx o.money 空集显缺注（venue 行缺席不冒零行）
ck('money 判据源', /\(o\.money \?\? \[\]\)\.length === 0/.test(home));
ck('money 缺显缺', /读件缺——venue 行缺席/.test(home));
ck('money 裸字段访问清', !/o\.money\??\.(netMonth|capital|exposure|daily|platforms|usd|label|note|section|venue)/.test(home));
ck('money 树守卫入参', /rows=\{o\.money \?\? \[\]\}/.test(home));
// ③build 链 typecheck 前置
const pj = JSON.parse(readFileSync(new URL('../../../../package.json', import.meta.url), 'utf8'));
ck('typecheck 入链', /typecheck/.test(pj.scripts.build));
// ④sec 语义仿真：missing 含名→显缺；不含→渲子件（Act.tsx 同构复刻）
const miss = new Set(['armed']);
const secSim = (name, el) => miss.has(name) ? '缺注' : el;
ck('missing 段显缺', secSim('armed', '<armed/>') === '缺注');
ck('存活段照渲', secSim('trail', '<trail/>') === '<trail/>');
if (!fails) console.log('PASS act_degrade 桩测全绿');
process.exit(fails);

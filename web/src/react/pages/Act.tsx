// Act.tsx —— 要我办啥（前端重构 v3 行动面：Cockpit+Decision 合一——待开仓批件
// +上报处理流+条件请求+行情提醒+工作流管道+教训矿，一页答「要我动什么/它怎么
// 想」；判态全服务端派生，前端零判据）。
import { useEffect, useState, Component, type ReactNode } from "react";
import { client } from "../api";
import { useLive } from "../hooks";
import { onLive } from "../stream";
import { applyPipeline, hydrate } from "../store";
import { EmptyState, Skeleton, StateDot } from "../components/ui";
import { PipelineTile } from "../components/pipeline";
import { QuoteBoard } from "../components/QuoteBoard";
import { AGE } from "../components/panel";
import { pbDate } from "../components/fmt";
import { PagerBar, usePager } from "../components/pager";
import { plainKind, plainText } from "../components/plain";
import { DIRECTION_CN, cn } from "../components/labels";
import type { GetCockpitResponse, CockpitArmed } from "../../gen/dashboardv1/core_pb";

const ts = (t?: { seconds: bigint }) =>
  t ? new Date(Number(t.seconds) * 1000).toLocaleString("zh-CN", { hour12: false }) : "—";

const ageTxt = (s: number) =>
  s < 7200 ? `${Math.floor(s / 60)}m` : s < 172800 ? `${(s / 3600).toFixed(1)}h` : `${(s / 86400).toFixed(1)}d`;

export function ActPage() {
  const [d, setD] = useState<GetCockpitResponse | null>(null);
  const t = useLive(["ev_pipeline"], () => client.getDecisionTrail({ limit: 100 }));
  const trailPager = usePager(t.data?.trail ?? [], 10);
  const reqPager = usePager(t.data?.condreqs ?? [], 10);

  useEffect(() => {
    hydrate("pipeline", () => client.getPipeline({}));
    let replayed = false;
    return onLive((v?: unknown) => {
      if (!replayed) { replayed = true; return; }
      if (v === true) client.getPipeline({}).then(applyPipeline).catch(() => {});
    });
  }, []);
  useEffect(() => {
    client.getCockpit({})
      .then((r) => {
        if (r.pipeline) applyPipeline(r.pipeline);
        setD(r);
      })
      .catch(() => setD(null));
  }, []);

  if (!d) return (
    <div className="page v2">
      <section className="v2-hero">
        <div className="v2-eyebrow">
          <span className="v2-livedot" />
          要我办啥 · LIVE
        </div>
        <h1 className="v2-title">—</h1>
      </section>
      <div className="v2-panel"><div className="v2-panel-head"><h2 className="v2-panel-title">待开仓</h2></div><Skeleton rows={3} /></div>
      <PipelineTile />
      <QuoteBoard />
    </div>
  );
  const miss = new Set(d.missing);
  const sec = (name: string, el: ReactNode) =>
    miss.has(name) ? <p className="dim">该段数据缺（查询败——不冒零）</p> :
      <SecBoundary>{el}</SecBoundary>;
  const armedMiss = miss.has("armed");
  const openN = (t.data?.trail ?? []).filter((r) => r.open).length;
  const reqN = (t.data?.condreqs ?? []).filter((r) => r.open).length;
  const m = t.data?.mine;

  return (
    <div className="page v2">
      <section className="v2-hero">
        <div className="v2-eyebrow">
          <span className="v2-livedot" />
          要我办啥 · LIVE
        </div>
        <h1 className="v2-title">
          {armedMiss ? "读件缺" : `${d.armed.length} 件待开仓 · ${openN} 条上报待办 · ${reqN} 条请求`}
        </h1>
        <p className="v2-lede">更新 {ts(d.asOf)} · 钱面见 <a href="/">机赚如何</a> · 席位见 <a href="/sys">它怎样</a></p>
      </section>

      {/* 待开仓——要我批的单（首段） */}
      <div className="v2-panel">
        <div className="v2-panel-head">
          <h2 className="v2-panel-title">待开仓</h2>
          <span className="ink-3">{armedMiss ? "—" : `${d.armed.length} 单`}</span>
        </div>
        {sec("armed",
          d.armed.length === 0 ? <EmptyState title="无待开仓" hint="待开仓队列为空——当前没有待处理事项" /> :
          <div className="tile-scroll"><table className="tile-table"><thead><tr><th>#</th><th>标的</th><th>方向</th><th>建时</th><th>TTL余(h)</th></tr></thead>
            <tbody>{d.armed.map((a: CockpitArmed) => <tr key={a.id}><td>{a.id}</td><td>{a.instId}</td>
              <td title={a.direction}>{cn(DIRECTION_CN, a.direction, "对冲方向未识别")}</td><td>{ts(a.created)}</td><td>{a.ttlHoursLeft.toFixed(1)}</td></tr>)}</tbody></table></div>)}
      </div>

      {/* 上报·处理记录——open 行灯黄，已销行灯绿 */}
      <div className="v2-panel">
        <div className="v2-panel-head">
          <h2 className="v2-panel-title">上报 · 处理记录</h2>
          <PagerBar {...trailPager} onPage={trailPager.setPage} />
        </div>
        {(t.data?.trail ?? []).length === 0 ? (
          <EmptyState title="暂无上报" hint="系统上报落账后在此显示" />
        ) : (
          <div className="v2-rows">
            {trailPager.slice.map((r) => (
              <div key={String(r.escId)} className="v2-row">
                <StateDot
                  state={r.open ? 1 : 0}
                  breathe={r.open}
                  title={r.open ? "待处理" : `已处理 #${r.dispId}`}
                />
                <div className="v2-row-main">
                  <span className="v2-row-title">
                    {plainKind(r.escClass, r.escScope, r.note)}
                    <span className="ink-3 v2-row-id">#{String(r.escId)}</span>
                  </span>
                  <span className="v2-row-note" title={r.note}>{plainText(r.note)}</span>
                  <span className="v2-row-sub ink-3" title={r.verdict}>
                    {r.escTs ? AGE(pbDate(r.escTs)!) : "—"} 上报
                    {r.open
                      ? ` · 已等 ${ageTxt(Number(r.ageS))}`
                      : ` · 等了 ${ageTxt(Number(r.ageS))}${r.dispTs ? `，${AGE(pbDate(r.dispTs)!)} 处理完` : ""} · ${plainText(r.verdict)}`}
                  </span>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {/* 条件请求榜——业主域请求开合态 */}
      <div className="v2-panel">
        <div className="v2-panel-head">
          <h2 className="v2-panel-title">条件请求</h2>
          <PagerBar {...reqPager} onPage={reqPager.setPage} />
        </div>
        {(t.data?.condreqs ?? []).length === 0 ? (
          <EmptyState title="暂无待办请求" hint="你设的条件请求会在此显示" />
        ) : (
          <div className="v2-rows">
            {reqPager.slice.map((r) => (
              <div key={String(r.id)} className="v2-row">
                <StateDot state={r.open ? 1 : 3} title={r.open ? "待处理" : "已完成"} />
                <div className="v2-row-main">
                  <span className="v2-row-title">
                    请求<span className="ink-3 v2-row-id">#{String(r.id)}</span>
                  </span>
                  <span className="v2-row-note">{r.note}</span>
                  <span className="v2-row-sub ink-3">
                    {r.ts ? AGE(pbDate(r.ts)!) : "—"} · {r.open ? "待处理" : "已完成"}
                  </span>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {/* 行情·价格提醒——观测面（单向告警非条件单） */}
      <QuoteBoard />

      {/* 工作流管道——机器在干什么/卡哪（1 票 1 行,流推 ≤10s） */}
      <PipelineTile />

      {/* 教训矿面——canon 入库数=产出主数 */}
      <div className="v2-panel">
        <div className="v2-panel-head">
          <h2 className="v2-panel-title">教训矿</h2>
          <span className="ink-3">踩过的坑 → 经验条目</span>
        </div>
        <div className="v2-funnel">
          <div className="v2-funnel-lv">
            <span className="v2-funnel-k ink-3">工程教训 · 已入库</span>
            <span className="v2-funnel-n num">{String(m?.engCanon ?? 0n)}</span>
            <span className="v2-funnel-note ink-3">
              已裁定 {String(m?.engVerdicted ?? 0n)} · 待审{" "}
              {String(m?.engPending ?? 0n)}
            </span>
          </div>
          <div className="v2-funnel-lv">
            <span className="v2-funnel-k ink-3">经济教训 · 已入库</span>
            <span className="v2-funnel-n num">{String(m?.econCanon ?? 0n)}</span>
            <span className="v2-funnel-note ink-3">
              已裁定 {String(m?.econVerdicted ?? 0n)} · 待审{" "}
              {String(m?.econPending ?? 0n)}
            </span>
          </div>
        </div>
      </div>
    </div>
  );
}

// SecBoundary 块级 error boundary（一块抛错不掀全页，显缺注占位）。
class SecBoundary extends Component<{ children: ReactNode }, { err: boolean }> {
  state = { err: false };
  static getDerivedStateFromError() { return { err: true }; }
  render() {
    return this.state.err ? <p className="dim">该段数据缺（渲染败）</p> : this.props.children;
  }
}

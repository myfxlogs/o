// Home.tsx —— 机赚如何（前端重构 v3 首屏：三钱页归一的状态面——NAV hero→待办
// /健康指路条→30d/年化/部署 KPI→在持→钱在哪→持仓盈亏→策略盈亏→链堵→最近
// 动作；审计面（曲线/报告/流水/平台账）归「账怎么走的」不复读）。
import { client } from "../api";
import { useLive } from "../hooks";
import { EmptyState, ErrorState, Skeleton, StateDot, UtcClock } from "../components/ui";
import { EarnToggle } from "../components/EarnToggle";
import { OpenPositionsCard } from "../components/openpositions";
import { RiskAuditCard } from "../components/riskaudit";
import { fmtUsd, pbDate } from "../components/fmt";
import { AGE } from "../components/panel";
import { PagerBar, usePager } from "../components/pager";
import { MoneyTree } from "../components/moneytree";
import { ProfitKpiStrip } from "../components/ProfitKpiStrip";
import { StrategyPnlCard } from "../components/StrategyPnlCard";
import { ErrorBoundary } from "../components/ErrorBoundary";

const money = (v: number) =>
  "$" +
  v.toLocaleString("zh-CN", { minimumFractionDigits: 2, maximumFractionDigits: 2 });

const signed = (v: number) => (v >= 0 ? "+" : "−") + money(Math.abs(v));

export function HomePage() {
  const ov = useLive(["ev_position", "ev_cashflow", "ev_account"], () =>
    client.overview({})
  );
  const health = useLive(["ev_account"], () => client.getSystemHealth({}));
  // 待办指路条——armed 待开仓+上报待办+条件请求待办合计（点进要我办啥）。
  const cock = useLive(["ev_pipeline"], () => client.getCockpit({}));
  const dec = useLive(["ev_pipeline"], () => client.getDecisionTrail({ limit: 100 }));
  const fn = useLive(["ev_pipeline", "ev_position"], () =>
    client.getFunnel({ windowDays: 30 })
  );
  const dudPager = usePager(fn.data?.duds ?? [], 8);

  if (ov.loading && !ov.data) return <Skeleton rows={6} />;
  if (ov.err && !ov.data)
    return <ErrorState msg={ov.err} onRetry={ov.reload} />;
  const o = ov.data!;
  const f = fn.data;

  const worst = Math.max(
    0,
    ...(health.data?.components ?? []).map((c) => c.state)
  );
  const doing = o.doing ?? [];
  const healthTxt =
    worst === 0 ? "系统全绿" : worst === 1 ? "有组件节拍偏慢" : "有组件断流";
  const pend =
    (cock.data?.armed?.length ?? 0) +
    (dec.data?.trail ?? []).filter((r) => r.open).length +
    (dec.data?.condreqs ?? []).filter((r) => r.open).length;

  return (
    <div className="page v2">
      {/* Hero——赚亏多少：判词大字=NAV,副注=今日/累计/健康 */}
      <section className="v2-hero">
        <div className="v2-eyebrow">
          <span className="v2-livedot" />
          机赚如何 · LIVE
        </div>
        <h1 className="v2-title num">{money(o.navTotal)}</h1>
        <p className="v2-lede num">
          今日 {signed(o.pnlToday)} · 累计 {signed(o.pnlCum)} · {healthTxt}
        </p>
      </section>

      {/* 要我办指路条——有待办才显形 */}
      {pend > 0 && (
        <a className="health-strip" href="/act">
          <StateDot state={1} breathe />
          <span>有 {pend} 件事等你办——点看明细</span>
          <span className="ink-3">›</span>
        </a>
      )}

      {/* 健康指路条——点进它怎样 */}
      <a className="health-strip" href="/sys">
        <StateDot state={worst} />
        <span>
          {worst === 0
            ? "系统全部组件正常"
            : worst === 1
              ? "系统有组件节拍偏慢——点看明细"
              : "系统有组件断流/缺席——点看明细"}
        </span>
        <span className="ink-3">›</span>
      </a>

      {/* KPI 条——30d净/年化率/部署率（NAV/今日归 hero 不复读） */}
      <ErrorBoundary label="核心指标">
        <ProfitKpiStrip />
      </ErrorBoundary>

      {/* 在持——exec 持仓结构表+腿明细+venue 直读+待命部署 */}
      {ov.err ? <ErrorState msg={ov.err} onRetry={ov.reload} /> : null}
      <OpenPositionsCard doing={doing} />

      {/* 仓位风险审计——五源原子+族帽+质量标（O-54618 B6 读面） */}
      <ErrorBoundary label="仓位风险审计">
        <RiskAuditCard />
      </ErrorBoundary>

      {/* 策略盈亏榜——族级实现盈亏 */}
      <ErrorBoundary label="策略盈亏榜">
        <StrategyPnlCard />
      </ErrorBoundary>

      {/* 链在哪堵——评估漏斗+哑弹榜 */}
      {f ? (
        <div className="v2-cols">
          <div className="v2-panel">
            <div className="v2-panel-head">
              <h2 className="v2-panel-title">链在哪堵 · 评估漏斗</h2>
              <span className="ink-3">{f.windowDays}d 窗</span>
            </div>
            <div className="v2-funnel">
              {(f.levels ?? []).map((l) => (
                <div key={l.key} className="v2-funnel-lv">
                  <span className="v2-funnel-k ink-3">{l.label}</span>
                  <span className={"v2-funnel-n num" + (l.n < 0n ? " ink-3" : "")}>
                    {l.n < 0n ? "缺" : Number(l.n).toLocaleString("zh-CN")}
                  </span>
                  <span className="v2-funnel-note ink-3">{l.note}</span>
                </div>
              ))}
            </div>
            {(f.rejects ?? []).length > 0 && (
              <div className="v2-funnel-rej ink-3">
                拒因：{(f.rejects ?? []).map((r) => `${r.reason}·${r.n}`).join("　")}
              </div>
            )}
          </div>

          <div className="v2-panel">
            <div className="v2-panel-head">
              <h2 className="v2-panel-title">哑弹榜</h2>
              <PagerBar {...dudPager} onPage={dudPager.setPage} />
            </div>
            {(f.duds ?? []).length === 0 ? (
              <EmptyState title="无哑弹" hint="live 超 7 天零仓策略在此显形" />
            ) : (
              <div className="v2-rows">
                {dudPager.slice.map((d) => (
                  <div key={String(d.id)} className="v2-row">
                    <div className="v2-row-main">
                      <span className="v2-row-title">
                        #{String(d.id)} {d.instId}
                      </span>
                      <span className="v2-row-sub ink-3">
                        {d.templateRef || "—"} · 名义 {fmtUsd(d.notionalUsd)} · 入场{" "}
                        {pbDate(d.enteredAt) ? AGE(pbDate(d.enteredAt)!) : "—"}
                      </span>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      ) : null}

      {/* 最近动作+钱在哪 1行两列 */}
      <div className="v2-cols">
        <div className="v2-panel">
          <div className="v2-panel-head">
            <h2 className="v2-panel-title">最近动作</h2>
            <UtcClock />
          </div>
          {(o.recent ?? []).length === 0 ? (
            <EmptyState title="账面平静" hint="现金流落地后在此亮行" />
          ) : (
            <div className="feed">
              {(o.recent ?? []).map((s, i) => (
                <div key={i} className="feed-row mono">
                  {s}
                </div>
              ))}
            </div>
          )}
        </div>

        <div className="v2-panel">
          <div className="v2-panel-head">
            <h2 className="v2-panel-title">钱在哪</h2>
            <span className="ink-3">{fmtUsd(o.navTotal)}</span>
          </div>
          {(o.money ?? []).length === 0 ? (
            <EmptyState title="读件缺——venue 行缺席" hint="账户面恢复后这里列出每一块钱" />
          ) : (
            <MoneyTree rows={o.money ?? []} />
          )}
          <EarnToggle />
        </div>
      </div>
    </div>
  );
}

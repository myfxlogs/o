// openpositions.tsx —— 在持订单卡（O-41385 棘轮拆件：flows.tsx 行数棘轮）。
// open 持仓表+腿明细展开行（DCD 类零腿=「产品仓无订单腿」如实注）+live
// 待命部署折行（无仓非僵尸）+mark/upl/fees/funding/net 盈亏列与合计行。
// ev_position/ev_strategy 信号驱动重取零轮询。
import { Fragment, useState } from "react";
import type { Timestamp } from "@bufbuild/protobuf/wkt";
import { client } from "../api";
import { useLive } from "../hooks";
import { Card, EmptyState, ErrorState, Skeleton, UtcClock } from "./ui";
import { pbDate } from "./fmt";
import { cn, DIRECTION_CN, TEMPLATE_CN } from "./labels";
import type { DoingItem } from "../../gen/dashboardv1/core_pb";

// OpenPositionsCard 在持订单卡（业主令「持仓订单+详细内容」）：open 持仓
// 表+腿明细展开行（DCD 类零腿=「产品仓无订单腿」如实注）+live 待命部署
// 折行（无仓非僵尸）。ev_position/ev_strategy 信号驱动重取零轮询。
export function OpenPositionsCard({ doing }: { doing?: DoingItem[] }) {
  const lv = useLive(["ev_position", "ev_strategy"], () =>
    client.listOpenPositions({})
  );
  const [open, setOpen] = useState<Record<number, boolean>>({});
  const [armedOpen, setArmedOpen] = useState(false);
  const ps = lv.data?.positions ?? [];
  const armed = lv.data?.armed ?? [];
  // 补充在持行：venue 直读面（DCD 产品仓/残仓/缺口件）——exec 行已归结构表，
  // 与持仓行同 product id 的 venue 行滤掉防一仓双显（业主令两瓦片合一）。
  const extra = (doing ?? []).filter(
    (d) => !ps.some((p) => p.instId && d.text.includes(p.instId))
  );
  const fmtTs = (t?: Timestamp) =>
    pbDate(t)?.toISOString().slice(5, 16).replace("T", " ") ?? "—";
  const held = (t?: Timestamp) => {
    const d = pbDate(t);
    if (!d) return "—";
    const m = Math.max(0, Math.floor((Date.now() - d.getTime()) / 60000));
    return m < 60 ? `${m}m` : m < 1440 ? `${Math.floor(m / 60)}h${m % 60}m` : `${Math.floor(m / 1440)}d${Math.floor((m % 1440) / 60)}h`;
  };
  // O-41385 盈亏列：markPx=0=价缺/陈如实「价陈」不猜数；upl%/upl$ 仅
  // mark 在才显（0 mark 时后端 upl 恒 0——显「—」不冒充平）。
  const fmtUsd = (v: number) =>
    (v > 0 ? "+" : v < 0 ? "-" : "") +
    "$" +
    Math.abs(v).toLocaleString("zh-CN", { maximumFractionDigits: 2 });
  const pnlCls = (v: number) => (v > 0 ? "u-good" : v < 0 ? "u-bad" : "");
  const feeSum = ps.reduce((s, p) => s + p.feesUsd, 0);
  const fundSum = ps.reduce((s, p) => s + p.fundingUsd, 0);
  return (
    <Card title="在持订单" extra={<UtcClock />}>
      {lv.loading && !lv.data ? (
        <Skeleton rows={4} />
      ) : lv.err && !lv.data ? (
        <ErrorState msg={lv.err} onRetry={lv.reload} />
      ) : (
        <>
          {ps.length === 0 && extra.length === 0 ? (
            <EmptyState title="静持——无开仓在案" hint="系统在等下一个入场信号，来了这里会亮行" />
          ) : (
            <>
              {ps.length > 0 && (
            <div className="table-scroll">
            <table className="rows">
              <thead>
                <tr>
                  <th>合约</th>
                  <th>策略</th>
                  <th>方向</th>
                  <th className="num">名义</th>
                  <th>开仓·已持</th>
                  <th className="num">现价</th>
                  <th className="num">浮盈</th>
                  <th className="num">费用</th>
                  <th className="num">净</th>
                </tr>
              </thead>
              <tbody>
                {ps.map((p) => (
                  <Fragment key={p.id}>
                    <tr
                      className="rowlink"
                      onClick={() => setOpen((o) => ({ ...o, [Number(p.id)]: !o[Number(p.id)] }))}
                    >
                      <td>
                        {p.instId}
                        {p.legs.length > 0 && (
                          <span className="ink-3"> {open[Number(p.id)] ? "▾" : "▸"}{p.legs.length}</span>
                        )}
                      </td>
                      <td title={p.template || undefined}>{cn(TEMPLATE_CN, p.template)}</td>
                      <td title={p.direction || undefined}>{cn(DIRECTION_CN, p.direction)}</td>
                      <td className="num mono">
                        ${p.notionalUsd.toLocaleString("zh-CN", { maximumFractionDigits: 2 })}
                      </td>
                      <td className="mono">
                        {p.openedAt ? `${fmtTs(p.openedAt)} · 持${held(p.openedAt)}` : "—"}
                      </td>
                      <td className="num mono">
                        {p.markPx > 0 ? (
                          p.markPx.toLocaleString("zh-CN", { maximumFractionDigits: 6 })
                        ) : p.legs.length > 0 ? (
                          <span className="ink-3" title="mark 缺/陈——不猜数">价陈</span>
                        ) : (
                          "—"
                        )}
                      </td>
                      <td className="num mono">
                        {p.markPx > 0 ? (
                          <>
                            <div className={pnlCls(p.uplUsd)}>{fmtUsd(p.uplUsd)}</div>
                            <div className={"ink-3 " + pnlCls(p.uplFrac)}>
                              {p.uplFrac >= 0 ? "+" : ""}{(p.uplFrac * 100).toFixed(2)}%
                            </div>
                          </>
                        ) : (
                          "—"
                        )}
                      </td>
                      <td className="num mono" title="上行=手续费 下行=资金费">
                        <div className={pnlCls(p.feesUsd)}>{fmtUsd(p.feesUsd)}</div>
                        <div className={pnlCls(p.fundingUsd)}>{fmtUsd(p.fundingUsd)}</div>
                      </td>
                      <td className={`num mono ${pnlCls(p.netPnlUsd)}`}>{fmtUsd(p.netPnlUsd)}</td>
                    </tr>
                    {open[Number(p.id)] &&
                      (p.legs.length === 0 ? (
                        <tr key={String(p.id) + ":e"}>
                          <td colSpan={9} className="ink-3">
                            产品仓无订单腿（DCD/结构仓——订阅明细走 venue 产品面）
                          </td>
                        </tr>
                      ) : (
                        <tr key={String(p.id) + ":l"}>
                          <td colSpan={9}>
                            <table className="rows sub">
                              <thead>
                                <tr>
                                  <th>腿向</th>
                                  <th>合约</th>
                                  <th className="num">量</th>
                                  <th className="num">价</th>
                                  <th>态</th>
                                  <th>venue 单号</th>
                                  <th>时</th>
                                </tr>
                              </thead>
                              <tbody>
                                {p.legs.map((l, i) => (
                                  <tr key={i}>
                                    <td>{l.side}</td>
                                    <td>{l.instId}</td>
                                    <td className="num mono">{l.sz}</td>
                                    <td className="num mono">{l.px === 0 ? "—" : l.px}</td>
                                    <td className="ink-3">{l.state}</td>
                                    <td className="mono">{l.venueTicket === 0n ? "—" : String(l.venueTicket)}</td>
                                    <td className="mono">{fmtTs(l.ts)}</td>
                                  </tr>
                                ))}
                              </tbody>
                            </table>
                          </td>
                        </tr>
                      ))}
                  </Fragment>
                ))}
              </tbody>
              <tfoot>
                <tr>
                  <td colSpan={6} className="ink-3">
                    合计（{ps.length} 仓）
                  </td>
                  <td className={`num mono ${pnlCls(lv.data?.totalUplUsd ?? 0)}`}>
                    {fmtUsd(lv.data?.totalUplUsd ?? 0)}
                  </td>
                  <td className="num mono" title="上行=手续费合 下行=资金费合">
                    <div className={pnlCls(feeSum)}>{fmtUsd(feeSum)}</div>
                    <div className={pnlCls(fundSum)}>{fmtUsd(fundSum)}</div>
                  </td>
                  <td className={`num mono ${pnlCls(lv.data?.totalNetUsd ?? 0)}`}>
                    {fmtUsd(lv.data?.totalNetUsd ?? 0)}
                  </td>
                </tr>
              </tfoot>
            </table>
            </div>
              )}
              {extra.length > 0 && (
                <div className="feed">
                  {extra.map((d, i) => (
                    <div key={i} className="feed-row">
                      <span>{d.text}</span>
                    </div>
                  ))}
                </div>
              )}
            </>
          )}
          {armed.length > 0 && (
            <div className="armed">
              <button
                className="btn tree-head"
                onClick={() => setArmedOpen((v) => !v)}
                aria-expanded={armedOpen}
              >
                <span className={"caret" + (armedOpen ? " open" : "")}>▸</span>
                待命部署 {armed.length} 件（live 待信号——非僵尸）
              </button>
              {armedOpen && (
                <div className="table-scroll">
                <table className="rows sub">
                  <thead>
                    <tr>
                      <th>族</th>
                      <th>合约</th>
                      <th className="num">名义</th>
                      <th>入场</th>
                    </tr>
                  </thead>
                  <tbody>
                    {armed.map((a) => (
                      <tr key={a.id}>
                        <td>{a.template}</td>
                        <td>{a.instId}</td>
                        <td className="num mono">
                          ${a.notionalUsd.toLocaleString("zh-CN", { maximumFractionDigits: 2 })}
                        </td>
                        <td className="mono">{fmtTs(a.enteredAt)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
                </div>
              )}
            </div>
          )}
        </>
      )}
    </Card>
  );
}

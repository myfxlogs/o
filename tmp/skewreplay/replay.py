#!/usr/bin/env python3
# skewreplay —— O-54605 inventory skew 反事实回放（蓝本 docs/research/oss-batch4-inventory-skew.md §4.3）。
# 输入：/tmp/skewreplay/snaps.csv（fin_bot_equity_snap 全量导出，fin_ro --sg 只读径）。
# 模型口径（预钉）：
#   float = base×(mark−vwap_entry)——vwap_entry 用 venue 隐含值 vwap_t=px_t−fp_t/base_t
#           逐快照反解（OKX 口径：往返盈亏全归 grid_profit，float 基线=原始入仓成本，
#           实证锚：fp/base 反解 vwap≈入仓 px 带）；反事实 float_cf=base_cf×(px−vwap_obs)
#           ——一阶近似「skew 改量不改价」（§4.3⑤）；保守向：cf 少低吸→真实 cf vwap
#           更高→低估浮亏改善（方向性判词不翻）。
#   skew 形=HB v2 缩放阻尼：累积侧成交率×s=1−(1−min_skew)×clip(|dev|,0,1)（线性
#           lerp），回归侧率=1.0；s 用上一拍反事实 dev_cf（路径依赖）。
#   网格利折减：Δgp 按该拍流占比分账阻尼侧（damped_flow/total_flow×(1−s)）；
#   Δfees：v2 纯阻尼形无回归侧放量→Δfees=0，同时计阻尼省费 saved_fee 如实列。
# EV = float_avoided − grid_forgone + fee_saved（证伪线=反事实 total_pnl vs 实盘）。
import csv
from datetime import datetime

def f(x):
    try: return float(x)
    except: return 0.0

rows = {}
for r in csv.DictReader(open('/tmp/skewreplay/snaps.csv')):
    rows.setdefault(int(r['bot_id']), []).append(r)

def parse(bot):
    out = []
    for r in sorted(bot, key=lambda r: r['ts']):
        out.append(dict(ts=datetime.fromisoformat(r['ts']),
            inv=f(r['investment']), gp=f(r['grid_profit']), fp=f(r['float_profit']),
            tp=f(r['total_pnl']), px=f(r['run_px']), fee=f(r['fee']),
            cb=f(r['cb']), cq=f(r['cq'])))
    return out

def replay(sn, target, msk):
    T = sn[0]['inv'] * target
    cf_base = sn[0]['cb']
    devcf = (cf_base*sn[0]['px']-T)/T if T > 0 else 0.0
    devs_cf=[]; devs_ob=[]; forg=0.0; fee_sv=0.0; s_sum=0.0; s_n=0
    conv_ts = None  # |dev_cf|<0.05 首次收敛时刻
    for i in range(1, len(sn)):
        o, p = sn[i], sn[i-1]
        s = 1.0-(1.0-msk)*min(abs(devcf),1.0); s_sum+=s; s_n+=1
        dB = o['cb']-p['cb']
        fb, fs = max(0.0,dB), max(0.0,-dB); flow = fb+fs
        damped = fb if devcf>0 else (fs if devcf<0 else 0.0)
        dBcf = fb*(s if devcf>0 else 1.0) - fs*(s if devcf<0 else 1.0)
        cf_base += dBcf
        dgp = o['gp']-p['gp']; dfee = o['fee']-p['fee']
        frac = damped/flow if flow>0 else 0.0
        forg += dgp*frac*(1-s); fee_sv += dfee*frac*(1-s)
        devcf = (cf_base*o['px']-T)/T if T>0 else 0.0
        devs_cf.append(abs(devcf))
        devs_ob.append(abs((o['cb']*o['px']-T)/T))
        if conv_ts is None and abs(devcf)<0.05:
            conv_ts = o['ts']
    e = sn[-1]
    # float_cf = base_cf×(px−vwap_obs_end)，vwap_obs=px−fp/base
    vwap = e['px'] - (e['fp']/e['cb'] if e['cb']>0 else 0.0)
    cf_fp = cf_base*(e['px']-vwap)
    obs_dev = devs_ob; cf_dev = devs_cf
    conv_d = (conv_ts-sn[0]['ts']).total_seconds()/86400 if conv_ts else None
    return dict(obs_tp=e['tp'], obs_fp=e['fp'], obs_gp=e['gp'],
        cf_tp=cf_fp+(e['gp']-forg), forgone=forg, fee_saved=fee_sv,
        float_av=cf_fp-e['fp'],
        dev_ob=sum(obs_dev)/len(obs_dev), dev_cf=sum(cf_dev)/len(cf_dev),
        dev_end=cf_dev[-1], s_avg=s_sum/s_n, conv_d=conv_d,
        ev=cf_fp-e['fp']-forg+fee_sv, cf_fp=cf_fp)

TARGETS=[0.4,0.5,0.6]; MSKS=[0.2,0.5,0.8]
for bid, rs in sorted(rows.items()):
    sn = parse(rs)
    e = sn[-1]
    vwap = e['px']-e['fp']/e['cb'] if e['cb']>0 else 0
    print(f"\n===== bot{bid}  {sn[0]['ts']:%m-%d %H:%M}~{e['ts']:%m-%d %H:%M}  n={len(sn)}  span={(e['ts']-sn[0]['ts']).days}d  inv={e['inv']:.0f} =====")
    print(f"venue隐含vwap末拍={vwap:.0f}  末拍px={e['px']:.0f}  base_end={e['cb']:.6f}  报表gp={e['gp']:+.3f} fp={e['fp']:+.3f} tp={e['tp']:+.3f}")
    print(f"{'target':>6} {'msk':>4} {'obs_tp':>8} {'cf_tp':>8} {'EV':>8} {'float避':>8} {'利损':>7} {'省费':>7} {'|dev|ob':>8} {'|dev|cf':>8} {'end_cf':>7} {'收敛d':>6} {'s均':>5}")
    for t in TARGETS:
        for m in MSKS:
            r = replay(sn,t,m)
            cd = f"{r['conv_d']:.1f}" if r['conv_d'] is not None else "—"
            print(f"{t:>6.1f} {m:>4.1f} {r['obs_tp']:>8.3f} {r['cf_tp']:>8.3f} {r['ev']:>8.3f} "
                  f"{r['float_av']:>8.3f} {r['forgone']:>7.3f} {r['fee_saved']:>7.4f} "
                  f"{r['dev_ob']:>8.3f} {r['dev_cf']:>8.3f} {r['dev_end']:>7.3f} {cd:>6} {r['s_avg']:>5.2f}")

import csv, datetime, math

def load(fn):
    rows=list(csv.DictReader(open(fn)))
    return [(datetime.datetime.fromtimestamp(int(r['ts'])/1000,datetime.timezone.utc).date(),float(r['c'])) for r in rows]

def prem_apr(regime, asset, d):
    # quoted APR (decimal) for 4-7d bucket from ev_final.csv
    for r in csv.DictReader(open('ev_final.csv')):
        if r['regime']==regime and r['asset']==asset and r['term_bucket']=='4-7d' and abs(float(r['distance'])-d)<1e-9:
            return float(r['quoted_apr_pct'])/100, float(r['term_d'])
    return None, None

def sim(data, d, apr, start, end, cap, hold, earn=0.035):
    dates=[x[0] for x in data]; closes=[x[1] for x in data]
    idx=next(i for i,dt in enumerate(dates) if dt>=start)
    cash=1.0; btc=0.0; assigns=0; prem_tot=0.0; loss_tot=0.0; peak=1.0; mdd=0.0
    while idx+7 < len(dates) and dates[idx]<=end:
        S=closes[idx]; K=S*(1-d); alloc=cash*cap; rest=cash-alloc
        rest=rest*(1+earn*7/365)
        S7=closes[idx+7]
        prem_amt=alloc*apr*7/365
        prem_tot+=prem_amt
        if S7 < K:
            assigns+=1
            qty=(alloc+prem_amt)/K
            loss=(alloc+prem_amt)-qty*S7
            loss_tot+=loss
            if hold:
                btc+=qty; cash=rest
                # mark and stop
                eq=cash+btc*S7; peak=max(peak,eq); mdd=min(mdd,eq/peak-1)
                break
            else:
                cash=rest+qty*S7
        else:
            cash=rest+alloc+prem_amt
        eq=cash+btc*S7
        peak=max(peak,eq); mdd=min(mdd,eq/peak-1)
        idx+=7
    final=cash+(btc*closes[-1] if btc else 0.0)
    return dict(final=final,assigns=assigns,prem=prem_tot,loss=loss_tot,btc=btc,mdd=mdd)

periods={'2022_bear':(datetime.date(2022,1,1),datetime.date(2022,12,31)),
         '2026_crash':(datetime.date(2026,9,1),datetime.date(2026,12,3)),
         '5y':(datetime.date(2022,1,1),datetime.date(2026,12,3))}
out=[]
print('=== chain stress: realistic quoted premiums (4-7d bucket) ===')
for asset,fn in [('BTC','BTC_USDT_1D.csv'),('ETH','ETH_USDT_1D.csv')]:
    data=load(fn)
    for pname,(a,b) in periods.items():
        for d in [0.10,0.15,0.20,0.25]:
            for qregime in ['pre','post']:
                apr,term=prem_apr(qregime,asset,d)
                if apr is None: continue
                for cap in [0.10,0.20,0.50]:
                    for hold in [False,True]:
                        r=sim(data,d,apr,a,b,cap,hold)
                        out.append(dict(asset=asset,period=pname,d=d,quote_regime=qregime,apr=apr,cap=cap,hold=hold,
                                        final=r['final'],assigns=r['assigns'],prem=r['prem'],loss=r['loss'],mdd=r['mdd']))
print(f'{"asset":4s} {"period":10s} {"d":>4s} {"prem":5s} {"quoteAPR":>8s} {"cap":>4s} {"pol":5s} {"final":>6s} {"asg":>3s} {"prem%":>7s} {"loss%":>7s} {"mdd":>7s}')
for r in out:
    print(f'{r["asset"]:4s} {r["period"]:10s} {r["d"]:.0%} {r["quote_regime"]:5s} {r["apr"]*100:7.1f}% {r["cap"]:.0%} {"HOLD" if r["hold"] else "RESET":5s} {r["final"]:6.3f} {r["assigns"]:3d} {r["prem"]*100:7.1f} {r["loss"]*100:7.1f} {r["mdd"]:7.1%}')

with open('stress_chain.csv','w',newline='') as f:
    w=csv.writer(f); w.writerow(['asset','period','distance','quote_regime','quoted_apr','cap','policy','final_nav','assignments','premium_total_pct','intrinsic_loss_pct','max_dd'])
    for r in out:
        w.writerow([r['asset'],r['period'],f"{r['d']:.2f}",r['quote_regime'],f"{r['apr']:.4f}",r['cap'],
                    'hold' if r['hold'] else 'reset',f"{r['final']:.4f}",r['assigns'],
                    f"{r['prem']*100:.3f}",f"{r['loss']*100:.3f}",f"{r['mdd']:.4f}"])

# premium coverage ratio at pre-crash quotes, 2022
print('\n=== premium vs intrinsic loss, 2022 bear, cap=20%, reset ===')
for r in out:
    if r['period']=='2022_bear' and r['cap']==0.2 and not r['hold'] and r['quote_regime']=='pre':
        cover = r['prem']/r['loss'] if r['loss']>0 else float('inf')
        print(f"{r['asset']} d={r['d']:.0%} prem={r['prem']*100:6.2f}% loss={r['loss']*100:6.2f}% coverage={cover:5.2f}x final={r['final']:.3f}")

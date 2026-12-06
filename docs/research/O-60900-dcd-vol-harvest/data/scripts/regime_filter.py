import csv, datetime

def load(fn):
    rows=list(csv.DictReader(open(fn)))
    return [(datetime.datetime.fromtimestamp(int(r['ts'])/1000,datetime.timezone.utc).date(),float(r['c'])) for r in rows]

def ma(xs,i,n):
    return sum(xs[i-n:i])/n if i>=n else None

def sim(data,d,apr,start,end,cap,filter_on,earn=0.035):
    dates=[x[0] for x in data]; closes=[x[1] for x in data]
    idx=next(i for i,dt in enumerate(dates) if dt>=start)
    cash=1.0; assigns=0; prem=0.0; loss=0.0; skipped=0; sold=0
    while idx+7 < len(dates) and dates[idx]<=end:
        S=closes[idx]
        blocked=False
        if filter_on:
            m=ma(closes,idx,200)
            r30=closes[idx]/closes[idx-30]-1 if idx>=30 else 0
            if (m and S<m) or r30<=-0.10: blocked=True
        if blocked:
            skipped+=1; cash*= (1+earn*7/365); idx+=7; continue
        K=S*(1-d); alloc=cash*cap; rest=cash-alloc
        rest*= (1+earn*7/365)
        S7=closes[idx+7]
        p=alloc*apr*7/365; prem+=p
        if S7<K:
            assigns+=1
            qty=(alloc+p)/K
            loss+=(alloc+p)-qty*S7
            cash=rest+qty*S7
        else:
            cash=rest+alloc+p
        sold+=1; idx+=7
    return dict(final=cash,assigns=assigns,prem=prem,loss=loss,skipped=skipped,sold=sold)

rowsout=[]
print('=== regime filter effect (7d puts, cap 20%, reset) ===')
for asset,fn in [('BTC','BTC_USDT_1D.csv'),('ETH','ETH_USDT_1D.csv')]:
    data=load(fn)
    for period,(a,b) in {'2022_bear':(datetime.date(2022,1,1),datetime.date(2022,12,31)),
                         '2026_crash':(datetime.date(2026,9,1),datetime.date(2026,12,3)),
                         '5y':(datetime.date(2022,1,1),datetime.date(2026,12,3))}.items():
        for d in [0.10,0.20]:
            for q in ['pre','post']:
                apr=None
                for r in csv.DictReader(open('ev_final.csv')):
                    if r['regime']==q and r['asset']==asset and r['term_bucket']=='4-7d' and abs(float(r['distance'])-d)<1e-9:
                        apr=float(r['quoted_apr_pct'])/100
                if apr is None: continue
                off=sim(data,d,apr,a,b,0.2,False)
                on=sim(data,d,apr,a,b,0.2,True)
                print(f"{asset} {period:9s} d={d:.0%} {q:4s} APR={apr*100:5.1f}% | nofilter final={off['final']:.3f} asg={off['assigns']:2d} sold={off['sold']:2d} | filter final={on['final']:.3f} asg={on['assigns']:2d} sold={on['sold']:2d} skip={on['skipped']:2d}")
                rowsout.append([asset,period,f'{d:.2f}',q,f'{apr:.4f}',
                                f"{off['final']:.4f}",off['assigns'],off['sold'],
                                f"{on['final']:.4f}",on['assigns'],on['sold'],on['skipped']])

with open('regime_filter.csv','w',newline='') as f:
    w=csv.writer(f); w.writerow(['asset','period','distance','quote_regime','quoted_apr','nofilter_final_nav','nofilter_assignments','nofilter_sold','filter_final_nav','filter_assignments','filter_sold','filter_skipped'])
    w.writerows(rowsout)

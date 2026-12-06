import csv, datetime, statistics, math

def load_closes(fn):
    rows=list(csv.DictReader(open(fn)))
    return [(datetime.datetime.fromtimestamp(int(r['ts'])/1000,datetime.timezone.utc).date(),float(r['c'])) for r in rows]

def call_stats(closes,h,d):
    n=len(closes); cnt=0; loss=0.0
    for i in range(0,n-h):
        R=closes[i+h]/closes[i]
        K=1+d
        l=max(0.0, 1.0-K/R)   # relative to strike notional
        loss+=l
        if R>K: cnt+=1
    w=n-h
    return cnt/w, loss/w, loss/w*365/h

for asset,fn in [('BTC','BTC_USDT_1D.csv'),('ETH','ETH_USDT_1D.csv')]:
    closes=[c for _,c in load_closes(fn)]
    for h in [7,30]:
        for d in [0.10,0.15,0.20,0.25]:
            p,es,esa=call_stats(closes,h,d)
            print(f'{asset} {h}d {d:.0%} p={p:.4f} ES={es*100:.3f}% ESann={esa*100:.1f}%')

# current call surface reps
now=datetime.datetime(2026,12,4,8,50,tzinfo=datetime.timezone.utc)
rows=[]
for r in csv.DictReader(open('call_quotes.csv')):
    pid=r['product_id']
    if not pid.startswith(('BTC-USDT-','ETH-USDT-')): continue
    ts=datetime.datetime.fromisoformat(r['ts'])
    if ts<now-datetime.timedelta(days=1): continue
    exp=datetime.datetime.fromisoformat(r['expiry']); term=(exp-now).total_seconds()/86400
    if term<=0: continue
    spot=float(r['spot']); strike=float(r['strike']); apr=float(r['annualized_yield'])
    rows.append(dict(asset=pid.split('-')[0],term=term,d=(strike-spot)/spot,apr=apr,spot=spot,strike=strike))
rowsout=[]
print('\n=== current call surface (post-crash) ===')
for asset in ['BTC','ETH']:
    for lo,hi,tb,h in [(3.5,7.5,'4-7d',7),(14.5,30.5,'15-30d',30)]:
        for tgt in [0.10,0.15,0.20,0.25]:
            xs=[x for x in rows if x['asset']==asset and lo<x['term']<=hi and abs(x['d']-tgt)<=0.03]
            if not xs: continue
            apr=statistics.median(x['apr'] for x in xs); term=statistics.median(x['term'] for x in xs)
            p,es,esa=call_stats([c for _,c in load_closes(asset+'_USDT_1D.csv')],h,round(tgt*100)/100)
            prem=apr*term/365*100
            print(f'{asset} {tb:6s} d={tgt:.0%} n={len(xs):2d} APR={apr*100:5.1f}% prem={prem:5.2f}% | p={p:.3f} ES={es*100:5.2f}% BE={esa*100:5.1f}% edge={apr*100-esa*100:+6.1f}pp EVterm={prem-es*term/h*100:+5.2f}%')
            rowsout.append([asset,tb,f'{tgt:.2f}',len(xs),f'{term:.1f}',f'{apr*100:.2f}',f'{prem:.3f}',f'{p:.4f}',f'{es*100:.3f}',f'{esa*100:.1f}',f'{apr*100-esa*100:+.1f}',f'{prem-es*term/h*100:+.3f}'])

with open('call_surface.csv','w',newline='') as f:
    w=csv.writer(f); w.writerow(['asset','term_bucket','distance','n_quotes','term_d','quoted_apr_pct','premium_pct','p_exercise','es_pct','breakeven_apr_pct','edge_pp','ev_term_pct'])
    w.writerows(rowsout)

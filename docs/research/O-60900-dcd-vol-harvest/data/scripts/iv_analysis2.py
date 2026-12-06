import csv, math, datetime, statistics, collections

def norm_cdf(x): return 0.5*(1+math.erf(x/math.sqrt(2)))
def bs_put(S,K,T,sig):
    if T<=0 or sig<=0: return max(0,K-S)
    d1=(math.log(S/K)+0.5*sig*sig*T)/(sig*math.sqrt(T)); d2=d1-sig*math.sqrt(T)
    return K*norm_cdf(-d2)-S*norm_cdf(-d1)
def iv_put(price,S,K,T):
    lo,hi=1e-4,8.0
    if price<=0: return 0.0
    for _ in range(200):
        mid=(lo+hi)/2
        if bs_put(S,K,T,mid)>price: hi=mid
        else: lo=mid
    return (lo+hi)/2

def load(fn):
    rows=[]
    for r in csv.DictReader(open(fn)):
        ts=datetime.datetime.fromisoformat(r['ts']); exp=datetime.datetime.fromisoformat(r['expiry'])
        term=(exp-ts).total_seconds()/86400
        spot=float(r['spot']); strike=float(r['strike']); apr=float(r['annualized_yield'])
        if term<=0 or spot<=0: continue
        rows.append(dict(asset='BTC' if r['uly']=='BTC-USD' else 'ETH', ts=ts, term=term,
                         d=(spot-strike)/spot, apr=apr, spot=spot, strike=strike, pid=r['product_id']))
    return rows

def closes(fn):
    rows=list(csv.DictReader(open(fn)))
    return [(datetime.datetime.fromtimestamp(int(r['ts'])/1000,datetime.timezone.utc).date(), float(r['c'])) for r in rows]
def rv(fn, asof, w=30):
    data=closes(fn); xs=[c for d,c in data if d<=asof]
    if len(xs)<w+1: return None
    rets=[math.log(xs[i]/xs[i-1]) for i in range(len(xs)-w,len(xs))]
    return statistics.pstdev(rets)*math.sqrt(365)

def bucket_iv(rows,label):
    out=[]
    for asset,fn in [('BTC','BTC_USDT_1D.csv'),('ETH','ETH_USDT_1D.csv')]:
        for tgt in [0.10,0.15,0.20,0.25]:
            xs=[x for x in rows if x['asset']==asset and 14.5<x['term']<=30.5 and abs(x['d']-tgt)<=0.03]
            if not xs: continue
            apr=statistics.median(x['apr'] for x in xs)
            term=statistics.median(x['term'] for x in xs)
            spot=statistics.median(x['spot'] for x in xs)
            K=spot*(1-tgt)
            prem=apr*term/365
            price=prem*spot
            iv=iv_put(price,spot,K,term/365)
            T=term/365
            d2=(math.log(spot/K)+(-0.5*iv*iv)*T)/(iv*math.sqrt(T)) if iv>0 else 0
            asof=sorted(x['ts'] for x in xs)[len(xs)//2].date()
            r=rv(fn,asof)
            out.append(dict(regime=label,asset=asset,distance=tgt,n=len(xs),term=term,apr=apr,prem=prem,
                            iv=iv,rv=r,iv_rv=iv/r if r else None,rn_p=norm_cdf(-d2),asof=asof,spot=spot))
    return out

pre=load('precrash_puts.csv'); post=load('postcrash_puts.csv')
rows=bucket_iv(pre,'pre')+bucket_iv(post,'post')
print('regime asset d n term APR prem IV RV IV/RV RN_p hist_p')
hp={}
for r in csv.DictReader(open('exercise_stats.csv')):
    if r['regime']=='all' and r['horizon_d']=='30':
        hp[(r['asset'],int(float(r['distance'])*100))]=float(r['p_exercise'])
for x in rows:
    h=hp.get((x['asset'],int(round(x['distance']*100))),float('nan'))
    print(f"{x['regime']:4s} {x['asset']} {x['distance']:.0%} n={x['n']:3d} term={x['term']:5.1f} APR={x['apr']*100:7.1f}% prem={x['prem']*100:5.2f}% IV={x['iv']*100:6.1f}% RV={x['rv']*100 if x['rv'] else 0:5.1f}% IV/RV={x['iv_rv'] if x['iv_rv'] else 0:4.2f} RN_p={x['rn_p']*100:5.1f}% hist_p={h*100:5.1f}%")

# 66k case corrected
S=74298.5; K=66000.0; T=23.8/365; apr=0.078; prem=apr*T; price=prem*S
iv=iv_put(price,S,K,T)
d2=(math.log(S/K)+(-0.5*iv*iv)*T)/(iv*math.sqrt(T))
rv30=rv('BTC_USDT_1D.csv',datetime.date(2026,11,10))
print(f"\n66k: prem={prem*100:.3f}% price=${price:.2f} IV={iv*100:.1f}% RV30={rv30*100:.1f}% IV/RV={iv/rv30:.2f} RN_p={norm_cdf(-d2)*100:.2f}% hist_p_30d_10%={hp[('BTC',10)]*100:.1f}%")

with open('iv_table.csv','w',newline='') as f:
    w=csv.writer(f); w.writerow(['regime','asset','distance','n','term_d','apr','premium_pct','iv','rv30','iv_rv','rn_p','hist_p_30d'])
    for x in rows:
        h=hp.get((x['asset'],int(round(x['distance']*100))),'')
        w.writerow([x['regime'],x['asset'],f"{x['distance']:.2f}",x['n'],f"{x['term']:.1f}",f"{x['apr']:.4f}",f"{x['prem']*100:.4f}",f"{x['iv']:.4f}",f"{x['rv']:.4f}",f"{x['iv_rv']:.3f}",f"{x['rn_p']:.4f}",f"{h:.6f}" if h!='' else ''])

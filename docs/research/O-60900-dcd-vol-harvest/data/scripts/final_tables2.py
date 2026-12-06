import csv, math, datetime, statistics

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

# term-matched historical stats: h = 7 or 30
hist={}
for r in csv.DictReader(open('exercise_stats.csv')):
    if r['regime']!='all': continue
    h=int(r['horizon_d']); d=round(float(r['distance'])*100)
    hist[(r['asset'],h,d)]=(float(r['p_exercise']), float(r['loss_given_pct']), float(r['expected_loss_pct']),
                            float(r['expected_loss_apr_pct']))

def surface(rows, asset, lo, hi, tgt):
    xs=[x for x in rows if x['asset']==asset and lo<x['term']<=hi and abs(x['d']-tgt)<=0.03]
    if not xs: return None
    apr=statistics.median(x['apr'] for x in xs)
    term=statistics.median(x['term'] for x in xs)
    spot=statistics.median(x['spot'] for x in xs)
    asof=sorted(x['ts'] for x in xs)[len(xs)//2].date()
    return dict(n=len(xs),apr=apr,term=term,spot=spot,asof=asof)

pre=load('precrash_puts.csv'); post=load('postcrash_puts.csv')
out=[]
for regime,rows in [('pre',pre),('post',post)]:
    for asset,fn in [('BTC','BTC_USDT_1D.csv'),('ETH','ETH_USDT_1D.csv')]:
        for lo,hi,tb,h in [(3.5,7.5,'4-7d',7),(14.5,30.5,'15-30d',30)]:
            for tgt in [0.10,0.15,0.20,0.25]:
                s=surface(rows,asset,lo,hi,tgt)
                if not s: continue
                p,lg,es_pct,es_ann=hist.get((asset,h,round(tgt*100)),(None,None,None,None))
                if p is None: continue
                T=s['term']/365
                prem_pct=s['apr']*T*100
                es_term=es_pct*s['term']/h            # scale ES to actual term
                ev_term=prem_pct-es_term
                ev_apr=ev_term/s['term']*365
                K=s['spot']*(1-tgt)
                iv=iv_put(prem_pct/100*s['spot'],s['spot'],K,T)
                r=rv(fn,s['asof'])
                d2=(math.log(s['spot']/K)+(-0.5*iv*iv)*T)/(iv*math.sqrt(T)) if iv>0 else 0
                out.append(dict(regime=regime,asset=asset,term_bucket=tb,h=h,distance=tgt,
                    n=s['n'],term=s['term'],asof=s['asof'],apr=s['apr']*100,premium=prem_pct,
                    p=p,lg=lg,es_pct=es_pct,es_term=es_term,es_ann=es_ann,
                    breakeven=es_ann,edge=s['apr']*100-es_ann,
                    ev_term=ev_term,ev_apr=ev_apr,
                    iv=iv*100,rv=(r*100 if r else None),iv_rv=(iv/r if r else None),
                    rn_p=norm_cdf(-d2)*100,rn_ev=prem_pct-norm_cdf(-d2)*lg))
with open('ev_final.csv','w',newline='') as f:
    w=csv.writer(f); w.writerow(['regime','asset','term_bucket','hist_horizon_d','distance','n_quotes','term_d','asof','quoted_apr_pct','premium_pct','p_hist','loss_given_pct','es_term_pct','breakeven_apr_pct','edge_apr_pp','ev_term_pct','ev_apr_pct','iv_pct','rv30_pct','iv_rv','rn_p_pct','rn_ev_pct'])
    for x in out:
        w.writerow([x['regime'],x['asset'],x['term_bucket'],x['h'],f"{x['distance']:.2f}",x['n'],f"{x['term']:.1f}",x['asof'],
                    f"{x['apr']:.2f}",f"{x['premium']:.3f}",f"{x['p']:.4f}",f"{x['lg']:.2f}",f"{x['es_term']:.3f}",f"{x['breakeven']:.1f}",
                    f"{x['edge']:+.1f}",f"{x['ev_term']:+.3f}",f"{x['ev_apr']:+.1f}",
                    f"{x['iv']:.1f}",f"{x['rv']:.1f}" if x['rv'] else '',f"{x['iv_rv']:.2f}" if x['iv_rv'] else '',f"{x['rn_p']:.1f}",f"{x['rn_ev']:+.3f}"])

print('regime asset term  d   n term  APR%  prem%  p_hist lg%  ESterm%  BE_APR  edge  EVterm  EVAPR  IV%  RV% IV/RV RN_p%')
for x in out:
    print(f"{x['regime']:4s} {x['asset']} {x['term_bucket']:6s} {x['distance']:.0%} {x['n']:3d} {x['term']:4.1f} {x['apr']:6.1f} {x['premium']:5.2f} {x['p']:5.3f} {x['lg']:4.1f} {x['es_term']:6.2f} {x['breakeven']:7.1f} {x['edge']:+6.1f} {x['ev_term']:+6.2f} {x['ev_apr']:+6.1f} {x['iv']:5.1f} {x['rv']:4.1f} {x['iv_rv']:4.2f} {x['rn_p']:5.1f}")

print('\n=== summary ===')
for regime in ['pre','post']:
    xs=[x for x in out if x['regime']==regime]
    neg=sum(1 for x in xs if x['ev_term']<0)
    print(f"{regime}: cells={len(xs)} negative_EV={neg} positive_EV={len(xs)-neg} median_edge={statistics.median(x['edge'] for x in xs):+.1f}pp median_EVAPR={statistics.median(x['ev_apr'] for x in xs):+.1f}%")

# 66k case term-matched
S=74298.5; K=66000.0; T=23.8/365; apr=0.078; prem=apr*T*100
# interpolate 30d stats at 11.2% OTM between 10% and 15%
p10,lg10,es10,ann10=hist[('BTC',30,10)]
p15,lg15,es15,ann15=hist[('BTC',30,15)]
w=(11.18-10)/(15-10)
p=p10+(p15-p10)*w; lg=lg10+(lg15-lg10)*w; es=es10+(es15-es10)*w; ann=ann10+(ann15-ann10)*w
es_term=es*23.8/30
print(f"\n66k: S={S} K={K} d={1-K/S:.2%} T=23.8d APR={apr*100:.2f}% prem={prem:.3f}% | p30={p:.4f} lg={lg:.2f}% ES30={es:.3f}% ESterm={es_term:.3f}% BE_APR={ann:.1f}% EVterm={prem-es_term:+.3f}% EVAPR={(prem-es_term)/23.8*365:+.1f}%")

# realized
notional=50; settle=50946.8944; principal_btc=notional/66000; interest_btc=0.00000491
total_btc=principal_btc+interest_btc
val=total_btc*settle
intrinsic=notional-principal_btc*settle
print(f"realized: principal_btc={principal_btc:.8f} interest_btc={interest_btc:.8f} total={total_btc:.8f} val={val:.3f} pnl={val-notional:+.3f} ({(val/notional-1)*100:+.2f}%) intrinsic_loss={intrinsic:.3f} interest_usd={interest_btc*settle:.3f} coverage={interest_btc*settle/intrinsic*100:.2f}%")

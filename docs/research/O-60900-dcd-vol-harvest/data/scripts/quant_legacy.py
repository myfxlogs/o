import csv, math, statistics, json, datetime, collections

ASSETS = {
 'BTC': ('BTC_USDT_1D.csv', 50190.2),
 'ETH': ('ETH_USDT_1D.csv', 1537.83),
}

def load_closes(fn):
    rows=list(csv.DictReader(open(fn)))
    out=[]
    for r in rows:
        d=datetime.datetime.fromtimestamp(int(r['ts'])/1000, datetime.timezone.utc).date()
        out.append((d,float(r['c'])))
    return out

def wilson(k,n,z=1.96):
    if n==0: return (0.0,0.0)
    p=k/n; den=1+z*z/n
    c=(p+z*z/(2*n))/den
    h=z*math.sqrt(p*(1-p)/n+z*z/(4*n*n))/den
    return (max(0,c-h),min(1,c+h))

def window_stats(closes, h, d, regime=None, stride=1):
    n=len(closes); cnt=0; loss_sum=0.0; loss_ex_sum=0.0; w=0
    for i in range(0,n-h,stride):
        if regime:
            if i<30: continue
            tr=closes[i]/closes[i-30]-1
            if regime=='down' and tr>0: continue
            if regime=='up' and tr<=0: continue
            if regime=='crash' and tr>=-0.15: continue
            if regime=='below200':
                if i<200: continue
                if closes[i]>=sum(closes[i-200:i])/200: continue
            if regime=='above200':
                if i<200: continue
                if closes[i]<sum(closes[i-200:i])/200: continue
        R=closes[i+h]/closes[i]
        loss=max(0.0, 1.0 - R/(1.0-d))
        loss_sum+=loss; w+=1
        if R < 1.0-d:
            cnt+=1; loss_ex_sum+=loss
    if w==0: return None
    p=cnt/w
    return dict(n=w, k=cnt, p=p, ci=wilson(cnt,w), es=loss_sum/w,
                es_ann=loss_sum/w*365/h,
                loss_given=(loss_ex_sum/cnt if cnt else 0.0),
                loss_given_ann=(loss_ex_sum/cnt*365/h if cnt else 0.0))

# ---------- premium surface ----------
def load_quotes(fn, now):
    rows=[]
    for r in csv.DictReader(open(fn)):
        pid=r['product_id']
        if not (pid.startswith('BTC-USDT-') or pid.startswith('ETH-USDT-')): continue
        ts=datetime.datetime.fromisoformat(r['ts'])
        if ts < now-datetime.timedelta(days=1): continue
        exp=datetime.datetime.fromisoformat(r['expiry'])
        term=(exp-now).total_seconds()/86400
        if term<=0: continue
        spot=float(r['spot']); strike=float(r['strike']); apr=float(r['annualized_yield'])
        if spot<=0: continue
        asset='BTC' if pid.startswith('BTC') else 'ETH'
        rows.append(dict(asset=asset, pid=pid, term=term, spot=spot, strike=strike, apr=apr,
                         d=(spot-strike)/spot, exp=exp.date(), ts=ts))
    return rows

def tbucket(t):
    if t<=1.5: return '1d'
    if t<=3.5: return '2-3d'
    if t<=7.5: return '4-7d'
    if t<=14.5: return '8-14d'
    if t<=30.5: return '15-30d'
    if t<=90.5: return '31-90d'
    return '>90d'

def dbucket(d):
    for t in [0.10,0.15,0.20,0.25,0.30]:
        if abs(d-t)<=0.025: return t
    return None

now=datetime.datetime(2026,12,4,8,50,tzinfo=datetime.timezone.utc)
puts=load_quotes('put_quotes.csv', now)
calls=load_quotes('call_quotes.csv', now)
print('fresh puts',len(puts),'calls',len(calls))

# ---------- exercise stats ----------
stats={}
for asset,(fn,spot0) in ASSETS.items():
    closes=[c for _,c in load_closes(fn)]
    for h in [1,2,3,7,14,30,60,90]:
        for d in [0.05,0.10,0.15,0.20,0.25,0.30]:
            stats[(asset,h,d,'all')]=window_stats(closes,h,d)
            stats[(asset,h,d,'all_nover')]=window_stats(closes,h,d,stride=h)
    for regime in ['down','up','crash','below200','above200']:
        for h in [1,3,7,14,30]:
            for d in [0.10,0.15,0.20,0.25]:
                stats[(asset,h,d,regime)]=window_stats(closes,h,d,regime)

with open('exercise_stats.csv','w',newline='') as f:
    w=csv.writer(f); w.writerow(['asset','horizon_d','distance','regime','n_windows','k_exercise','p_exercise','ci_lo','ci_hi','expected_loss_pct','expected_loss_apr_pct','loss_given_pct','loss_given_apr_pct'])
    for (asset,h,d,regime),s in sorted(stats.items(), key=lambda x:(x[0][0],x[0][1],x[0][2],x[0][3])):
        if not s: continue
        w.writerow([asset,h,f'{d:.2f}',regime,s['n'],s['k'],f"{s['p']:.6f}",f"{s['ci'][0]:.6f}",f"{s['ci'][1]:.6f}",
                    f"{s['es']*100:.4f}",f"{s['es_ann']*100:.4f}",f"{s['loss_given']*100:.4f}",f"{s['loss_given_ann']*100:.4f}"])

# ---------- premium surface table ----------
def premium_rows(rows, asset, side):
    out=[]
    for tgt in [0.10,0.15,0.20,0.25]:
        for tb in ['1d','2-3d','4-7d','8-14d','15-30d','31-90d','>90d']:
            xs=[x for x in rows if x['asset']==asset and tbucket(x['term'])==tb and abs(x['d']-tgt)<=0.025]
            if not xs: continue
            aprs=sorted(x['apr'] for x in xs)
            terms=sorted(x['term'] for x in xs)
            med=statistics.median(aprs); mt=statistics.median(terms)
            out.append(dict(asset=asset,side=side,term_bucket=tb,distance=tgt,n=len(xs),
                            apr_med=med,apr_p25=aprs[len(aprs)//4],apr_p75=aprs[3*len(aprs)//4],
                            term_med=mt,premium_pct=med*mt/365*100))
    return out

prem=[]
for asset in ['BTC','ETH']:
    prem += premium_rows(puts,asset,'P')
    prem += premium_rows(calls,asset,'C')
with open('premium_surface.csv','w',newline='') as f:
    w=csv.writer(f); w.writerow(['asset','side','term_bucket','distance','n','apr_med','apr_p25','apr_p75','term_med_d','premium_med_pct'])
    for r in prem:
        w.writerow([r['asset'],r['side'],r['term_bucket'],f"{r['distance']:.2f}",r['n'],
                    f"{r['apr_med']:.4f}",f"{r['apr_p25']:.4f}",f"{r['apr_p75']:.4f}",f"{r['term_med']:.2f}",f"{r['premium_pct']:.4f}"])

print('\n=== PREMIUM SURFACE (puts) ===')
for r in prem:
    if r['side']=='P':
        print(f"{r['asset']} {r['term_bucket']:6s} d={r['distance']:.0%} n={r['n']:2d} APR={r['apr_med']*100:7.1f}% IQR[{r['apr_p25']*100:.1f},{r['apr_p75']*100:.1f}] prem={r['premium_pct']:.2f}% term={r['term_med']:.1f}d")

# ---------- EV table ----------
# map term bucket for each horizon
def bucket_for_h(h):
    for tb,lo,hi in [('1d',0.5,1.5),('2-3d',1.5,3.5),('4-7d',3.5,7.5),('8-14d',7.5,14.5),('15-30d',14.5,30.5)]:
        if lo < h <= hi: return tb
    return None

def prem_lookup(asset, tb, d):
    for r in prem:
        if r['side']=='P' and r['asset']==asset and r['term_bucket']==tb and abs(r['distance']-d)<1e-9:
            return r
    return None

ev=[]
earn={'okx_usdt':0.035,'binance_usdt':0.0002070856*365}
for asset in ['BTC','ETH']:
    for h in [1,3,7,14,30]:
        tb=bucket_for_h(h)
        for d in [0.10,0.15,0.20,0.25]:
            pr=prem_lookup(asset,tb,d)
            s_all=stats.get((asset,h,d,'all')); s_down=stats.get((asset,h,d,'down')); s_crash=stats.get((asset,h,d,'crash'))
            if not pr or not s_all: continue
            row=dict(asset=asset,horizon=h,term_bucket=tb,distance=d,
                     apr_med=pr['apr_med'],premium_pct=pr['premium_pct'],
                     p_all=s_all['p'],loss_given_all=s_all['loss_given']*100,
                     ev_all=pr['premium_pct']-s_all['p']*s_all['loss_given']*100,
                     ev_apr_all=(pr['premium_pct']-s_all['p']*s_all['loss_given']*100)*365/h)
            if s_down:
                row.update(p_down=s_down['p'],loss_given_down=s_down['loss_given']*100,
                           ev_down=pr['premium_pct']-s_down['p']*s_down['loss_given']*100,
                           ev_apr_down=(pr['premium_pct']-s_down['p']*s_down['loss_given']*100)*365/h)
            if s_crash:
                row.update(p_crash=s_crash['p'],loss_given_crash=s_crash['loss_given']*100,
                           ev_crash=pr['premium_pct']-s_crash['p']*s_crash['loss_given']*100,
                           ev_apr_crash=(pr['premium_pct']-s_crash['p']*s_crash['loss_given']*100)*365/h)
            ev.append(row)
with open('ev_table.csv','w',newline='') as f:
    w=csv.writer(f); w.writerow(['asset','horizon_d','term_bucket','distance','apr_med','premium_pct','p_all','loss_given_all_pct','ev_all_pct','ev_apr_all_pct','p_down','loss_given_down_pct','ev_down_pct','ev_apr_down_pct','p_crash','loss_given_crash_pct','ev_crash_pct','ev_apr_crash_pct'])
    for r in ev:
        w.writerow([r['asset'],r['horizon'],r['term_bucket'],f"{r['distance']:.2f}",f"{r['apr_med']:.4f}",f"{r['premium_pct']:.4f}",
                    f"{r['p_all']:.6f}",f"{r['loss_given_all']:.4f}",f"{r['ev_all']:.4f}",f"{r['ev_apr_all']:.4f}",
                    f"{r.get('p_down',0):.6f}",f"{r.get('loss_given_down',0):.4f}",f"{r.get('ev_down',0):.4f}",f"{r.get('ev_apr_down',0):.4f}",
                    f"{r.get('p_crash',0):.6f}",f"{r.get('loss_given_crash',0):.4f}",f"{r.get('ev_crash',0):.4f}",f"{r.get('ev_apr_crash',0):.4f}"])

print('\n=== EV TABLE (puts, current quotes × historical probs) ===')
for r in ev:
    print(f"{r['asset']} h={r['horizon']:2d} d={r['distance']:.0%} APR={r['apr_med']*100:6.1f}% prem={r['premium_pct']:5.2f}% | all p={r['p_all']:.3f} lg={r['loss_given_all']:.1f}% EV={r['ev_all']:5.2f}%/term ({r['ev_apr_all']:6.1f}% APR) | down EV={r.get('ev_down',0):5.2f}% ({r.get('ev_apr_down',0):6.1f}%) | crash EV={r.get('ev_crash',0):5.2f}% ({r.get('ev_apr_crash',0):6.1f}%)")

# ---------- stress episodes ----------
print('\n=== WORST WINDOWS ===')
for asset,(fn,_) in ASSETS.items():
    closes=[c for _,c in load_closes(fn)]
    dates=[d for d,_ in load_closes(fn)]
    for h in [1,7,14,30]:
        worst=min((closes[i+h]/closes[i]-1,i) for i in range(0,len(closes)-h))
        print(f"{asset} h={h}d worst={worst[0]:.1%} start={dates[worst[1]]}")

# ---------- weekly chain simulation ----------
def chain(closes, dates, d, prem_rate, start, end, cap_frac=1.0, earn=0.035):
    # returns dict with final, assignments, maxdd, events
    cash=1.0; btc=0.0; assignments=0; peak=1.0; mdd=0.0; eq_curve=[]
    # find first index >= start
    idx=next(i for i,dt in enumerate(dates) if dt>=start)
    while idx+7 < len(dates) and dates[idx]<=end:
        S=closes[idx]; K=S*(1-d)
        # allocate cap_frac of cash to the put, rest earns daily
        alloc=cash*cap_frac; rest=cash-alloc
        rest=rest*(1+earn*7/365)
        S7=closes[idx+7]
        if S7 < K:
            assignments+=1
            # assigned: alloc converted to BTC at K, valued at S7; premium paid on alloc
            alloc=alloc*(1+prem_rate)*S7/K
        else:
            alloc=alloc*(1+prem_rate)
        cash=rest+alloc
        # mark to market if holding btc (not modeled here; cash-reset version)
        peak=max(peak,cash); mdd=min(mdd,cash/peak-1); eq_curve.append((dates[idx],cash))
        idx+=7
    return dict(final=cash, assignments=assignments, mdd=mdd, curve=eq_curve)

def chain_hold(closes, dates, d, prem_rate, start, end, cap_frac=1.0, earn=0.035):
    # on assignment hold BTC until end; no further puts (or sell covered calls? no)
    cash=1.0; btc=0.0; assignments=0; peak=1.0; mdd=0.0; last=None
    idx=next(i for i,dt in enumerate(dates) if dt>=start)
    while idx+7 < len(dates) and dates[idx]<=end:
        S=closes[idx]; K=S*(1-d); alloc=cash*cap_frac; rest=cash-alloc
        rest=rest*(1+earn*7/365)
        S7=closes[idx+7]
        if S7 < K:
            assignments+=1
            # convert alloc to BTC at K, plus premium in BTC terms -> btc qty
            qty=alloc*(1+prem_rate)/K
            btc+=qty
            cash=rest
            # after first assignment, stop selling puts (hold)
            break
        else:
            cash=rest+alloc*(1+prem_rate)
        idx+=7
    # mark btc at final close
    final=cash+btc*closes[-1] if btc else cash
    return dict(final=final, assignments=assignments, btc=btc)

# get 7d premium by distance from surface
def prem7(asset,d):
    for r in prem:
        if r['side']=='P' and r['asset']==asset and r['term_bucket']=='4-7d' and abs(r['distance']-d)<1e-9:
            return r['premium_pct']/100
    return None

print('\n=== WEEKLY CHAIN SIM (7d puts, current 7d premium, cash-reset) ===')
chain_rows=[]
for asset,(fn,_) in ASSETS.items():
    data=load_closes(fn); dates=[d for d,_ in data]; closes=[c for _,c in data]
    for period,(a,b) in {'2022_bear':(datetime.date(2022,1,1),datetime.date(2022,12,31)),
                         '2026_crash':(datetime.date(2026,9,1),datetime.date(2026,12,3)),
                         '5y':(datetime.date(2022,1,1),datetime.date(2026,12,3))}.items():
        for d in [0.10,0.15,0.20,0.25]:
            pr=prem7(asset,d)
            if pr is None: continue
            for cap in [1.0,0.2,0.05]:
                r=chain(closes,dates,d,pr,a,b,cap_frac=cap)
                chain_rows.append(dict(asset=asset,period=period,distance=d,premium_pct=pr*100,cap=cap,
                                       final=r['final'],assignments=r['assignments'],mdd=r['mdd']))
                print(f"{asset} {period:10s} d={d:.0%} prem={pr*100:.2f}% cap={cap:.0%} final={r['final']:.3f} assigns={r['assignments']} mdd={r['mdd']:.1%}")
with open('chain_sim.csv','w',newline='') as f:
    w=csv.writer(f); w.writerow(['asset','period','distance','premium_pct','cap_frac','final_nav','assignments','max_dd'])
    for r in chain_rows:
        w.writerow([r['asset'],r['period'],f"{r['distance']:.2f}",f"{r['premium_pct']:.2f}",r['cap'],f"{r['final']:.4f}",r['assignments'],f"{r['mdd']:.4f}"])


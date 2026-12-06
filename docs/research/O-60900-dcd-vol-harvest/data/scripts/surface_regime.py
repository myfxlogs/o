import csv, datetime, statistics, collections

def load(fn):
    rows=[]
    for r in csv.DictReader(open(fn)):
        ts=datetime.datetime.fromisoformat(r['ts']); exp=datetime.datetime.fromisoformat(r['expiry'])
        term=(exp-ts).total_seconds()/86400
        spot=float(r['spot']); strike=float(r['strike']); apr=float(r['annualized_yield'])
        if term<=0 or spot<=0: continue
        asset='BTC' if r['uly']=='BTC-USD' else 'ETH'
        rows.append(dict(asset=asset, ts=ts, term=term, d=(spot-strike)/spot, apr=apr, spot=spot,
                         strike=strike, pid=r['product_id'], day=ts.date()))
    return rows

def tbucket(t):
    if t<=1.5: return '1d'
    if t<=3.5: return '2-3d'
    if t<=7.5: return '4-7d'
    if t<=14.5: return '8-14d'
    if t<=30.5: return '15-30d'
    if t<=90.5: return '31-90d'
    return '>90d'

def summarize(rows,label):
    print(f'\n=== {label} ===')
    for asset in ['BTC','ETH']:
        print(f'-- {asset}')
        for tb in ['1d','2-3d','4-7d','8-14d','15-30d','31-90d','>90d']:
            out=[]
            for tgt in [0.10,0.15,0.20,0.25]:
                xs=[x for x in rows if x['asset']==asset and tbucket(x['term'])==tb and abs(x['d']-tgt)<=0.025]
                if not xs: continue
                # per-day median then average across days
                days=collections.defaultdict(list)
                for x in xs: days[x['day']].append(x['apr'])
                daymed=[statistics.median(v) for v in days.values()]
                med=statistics.median(x['apr'] for x in xs)
                mt=statistics.median(x['term'] for x in xs)
                out.append(f"d={tgt:.0%} n={len(xs):3d}/{len(days):2d}d APR med={med*100:6.1f}% dayavg={statistics.mean(daymed)*100:6.1f}% prem={med*mt/365*100:5.2f}%")
            if out: print(f'  {tb:6s} '+' | '.join(out))

pre=load('precrash_puts.csv'); post=load('postcrash_puts.csv')
print('pre rows',len(pre),'post rows',len(post))
summarize(pre,'PRE-CRASH 2026-10-28..11-10')
summarize(post,'POST-CRASH 2026-11-23..12-04')

# 66k product history
print('\n=== BTC 66k put quote history (strike 66000, expiry 261204) ===')
for x in sorted([x for x in pre+post if x['pid'].startswith('BTC-USDT-261204-66000-P')], key=lambda z:z['ts']):
    print(x['ts'].strftime('%Y-%m-%d %H:%M'), f"spot={x['spot']:.0f} d={x['d']*100:.1f}% term={x['term']:.1f}d APR={x['apr']*100:.2f}%")

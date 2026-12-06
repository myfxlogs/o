import csv, statistics

# load regime stats
st={}
for r in csv.DictReader(open('exercise_stats.csv')):
    if r['regime']=='all': continue
    h=int(r['horizon_d']); d=round(float(r['distance'])*100)
    st[(r['asset'],h,d,r['regime'])]=(float(r['p_exercise']),float(r['loss_given_pct']),
                                      float(r['expected_loss_pct']),float(r['expected_loss_apr_pct']))

# load post quotes from ev_final
rows=[]
for r in csv.DictReader(open('ev_final.csv')):
    if r['regime']!='post': continue
    rows.append(dict(asset=r['asset'],h=int(r['hist_horizon_d']),d=round(float(r['distance'])*100),
                     term=float(r['term_d']),apr=float(r['quoted_apr_pct']),prem=float(r['premium_pct'])))

print('asset h  d   quotedAPR prem% | regime: p% lg% ESann% edge_pp EVterm%')
out=[]
for q in rows:
    for reg in ['down','below200','crash']:
        s=st.get((q['asset'],q['h'],q['d'],reg))
        if not s: continue
        p,lg,es,esann=s
        es_term=es*q['term']/q['h']
        edge=q['apr']-esann
        ev=q['prem']-es_term
        out.append(dict(asset=q['asset'],h=q['h'],d=q['d'],term=q['term'],apr=q['apr'],prem=q['prem'],
                        regime=reg,p=p,lg=lg,esann=esann,edge=edge,ev=ev,
                        final=(1+ev/100) if True else 1))  # per-position growth on allocation
print(f'{"asset":4s} {"h":2s} {"d":>4s} {"APR":>6s} {"prem":>5s} | ' + ' | '.join(f'{r:>28s}' for r in ['down','below200','crash']))
for q in rows:
    cells=[]
    for reg in ['down','below200','crash']:
        s=st.get((q['asset'],q['h'],q['d'],reg))
        if not s: cells.append(' '*28); continue
        p,lg,es,esann=s
        es_term=es*q['term']/q['h']
        cells.append(f"p{p*100:4.1f} lg{lg:4.1f} BE{esann:5.1f} E{q['apr']-esann:+6.1f} V{q['prem']-es_term:+5.2f}")
    print(f"{q['asset']:4s} {q['h']:2d} {q['d']:3d}% {q['apr']:6.1f} {q['prem']:5.2f} | " + ' | '.join(cells))

with open('stress_ev.csv','w',newline='') as f:
    w=csv.writer(f); w.writerow(['asset','horizon_d','distance_pct','term_d','quoted_apr_pct','premium_pct','regime','p_exercise','loss_given_pct','es_ann_pct','edge_pp','ev_term_pct'])
    for o in out:
        w.writerow([o['asset'],o['h'],o['d'],f"{o['term']:.1f}",f"{o['apr']:.2f}",f"{o['prem']:.3f}",o['regime'],
                    f"{o['p']:.4f}",f"{o['lg']:.2f}",f"{o['esann']:.2f}",f"{o['edge']:+.1f}",f"{o['ev']:+.3f}"])
print('\nnegative cells under each regime:')
for reg in ['down','below200','crash']:
    xs=[o for o in out if o['regime']==reg]
    print(reg, 'n',len(xs),'neg',sum(1 for x in xs if x['ev']<0),'median edge',f"{statistics.median(x['edge'] for x in xs):+.1f}pp")

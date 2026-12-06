#!/usr/bin/env python3
# esccompact.py —— 唤知前零 LLM 升件压实件（O-64433）。
# 保守域：只压 market_structure/market_structure_pos 噪声；对账/部署/钱径
# 独立件永不进本机械面。append-only：只插 digest/处置/量表事实行，不改不删。
import json, os, re, subprocess, sys, urllib.parse
from datetime import datetime, timezone

def env_dsn():
    for ef in [os.environ.get('REPORT_ENV_FILE',''), '/opt/o-research/env', '/home/ubuntu/o-research/env']:
        if not ef or not os.path.exists(ef):
            continue
        with open(ef) as f:
            for line in f:
                if line.startswith('FIN_PG_DSN='):
                    return line.split('=',1)[1].strip().strip('"')
    return ''

def pgenv(dsn):
    u=urllib.parse.urlparse(dsn)
    env=os.environ.copy()
    env.update(
        PGUSER=urllib.parse.unquote(u.username or ''), PGPASSWORD=urllib.parse.unquote(u.password or ''),
        PGHOST=u.hostname or '', PGPORT=str(u.port or 5432), PGDATABASE=(u.path or '').lstrip('/'),
        PGSSLMODE='disable')
    return env

ENV=pgenv(env_dsn())

def psql(sql, input_text=None):
    args=['psql','-X','-qAt','-v','ON_ERROR_STOP=1']
    if input_text is not None:
        args.insert(1,'-1')
        p=subprocess.run(args,input=input_text,env=ENV,stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True)
    else:
        p=subprocess.run(args+['-c',sql],env=ENV,stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True)
    if p.returncode:
        raise RuntimeError('psql rc=%s stderr=%s' % (p.returncode,p.stderr[-800:]))
    return p.stdout

def sq(s):
    if '\x00' in s: raise ValueError('NUL in SQL text')
    return "'"+s.replace("'","''")+"'"

def tier(note):
    m=re.search(r'tier=([ABC])', note or '')
    return m.group(1) if m else '?'

def mv(note):
    m=re.search(r'\b(?:move|chg)=([-0-9.]+)%', note or '')
    return float(m.group(1)) if m else None

def field(note,name):
    m=re.search(r'\b'+re.escape(name)+r'=([^\s]+)', note or '')
    return m.group(1) if m else '?'

def load_rows():
    q="""
SELECT row_to_json(p) FROM ops_esc_pending p
WHERE p.esc_class IN ('market_structure','market_structure_pos')
ORDER BY p.id;
"""
    out=psql(q)
    rows=[json.loads(l) for l in out.splitlines() if l.strip()]
    total=int((psql('SELECT count(*) FROM ops_esc_pending').strip() or '0'))
    return rows,total

def summarize_scope(scope,xs):
    vals=[mv(r.get('note','')) for r in xs]
    vals=[abs(v) for v in vals if v is not None]
    latest=max(xs,key=lambda r:int(r['id']))
    return {'scope':scope,'n':len(xs),'maxmove':max(vals or [0.0]),
        'latest_id':int(latest['id']),'age_s':int(latest.get('age_s') or 0),
        'dirs':sorted({field(r.get('note',''),'dir') for r in xs}),
        'wins':sorted({field(r.get('note',''),'win') for r in xs})}

def build_plan(rows,total,min_rows=4,key=None):
    key=key or 'esccompact'+datetime.now(timezone.utc).strftime('%Y%m%dT%H%M%SZ')
    mkt=[r for r in rows if r.get('esc_class')=='market_structure' and not str(r.get('esc_scope','')).startswith('digest_tier_')]
    olddig=[r for r in rows if r.get('esc_class')=='market_structure' and str(r.get('esc_scope','')).startswith('digest_tier_')]
    pos=[r for r in rows if r.get('esc_class')=='market_structure_pos']
    digests=[]
    tiers=sorted({tier(r.get('note','')) for r in mkt if tier(r.get('note','')) in {'A','B','C'}})
    for t in tiers:
        rs=[r for r in mkt if tier(r.get('note',''))==t]
        if len(rs)<min_rows:
            continue
        by={}
        for r in rs: by.setdefault(r['esc_scope'],[]).append(r)
        summaries=sorted((summarize_scope(s,xs) for s,xs in by.items()), key=lambda x:(-x['maxmove'],x['scope']))
        oldids=sorted(int(r['id']) for r in olddig if r.get('esc_scope')=='digest_tier_'+t)
        digests.append({'tier':t,'rows':len(rs),'scopes':len(summaries),
            'ids':sorted(int(r['id']) for r in rs),'old_digest_ids':oldids,'summaries':summaries})
    canonical=[]
    by={}
    for r in pos: by.setdefault(r['esc_scope'],[]).append(r)
    for scope,xs in sorted(by.items()):
        xs=sorted(xs,key=lambda r:int(r['id']))
        canonical.append({'kind':'pos','scope':scope,'rows':len(xs),'keep_id':int(xs[-1]['id']),
            'close_ids':sorted(int(r['id']) for r in xs[:-1])})
    close_total=sum(len(d['ids'])+len(d['old_digest_ids']) for d in digests)+sum(len(x['close_ids']) for x in canonical)
    after=total-close_total+len(digests)
    return {'key':key,'rows':rows,'total':total,'digests':digests,'canonical':canonical,
        'close_total':close_total,'after_est':after,'min_rows':min_rows}

def digest_note(plan,d):
    parts=[]
    for x in d['summaries']:
        parts.append('%s[n=%d max=%.2f%% latest_id=%d age=%ds dir=%s win=%s]'%(
            x['scope'],x['n'],x['maxmove'],x['latest_id'],x['age_s'],','.join(x['dirs']),','.join(x['wins'])))
    return ('%s tier=%s 非持仓市场结构digest rows=%d scopes=%d——按品种压缩: %s。'
        '处置径=本digest承载市场宽面事实,需要明细按 compact_key=%s 或 latest_id 查原 ops_event 行;'
        '非持仓件无即时仓位风险,判读归唤知。') % (plan['key'],d['tier'],d['rows'],d['scopes'],'; '.join(parts),plan['key'])

def refs(ids):
    return ' '.join('升件#%d'%i for i in ids)

def closure_notes(plan):
    out=[]
    for d in plan['digests']:
        closeids=sorted(d['ids']+d['old_digest_ids'])
        note=(refs(closeids)+' 销——%s 机械压实:非持仓 tier=%s market_structure rows=%d/scopes=%d 归并入 compact_key=%s 新digest;'
            '原始事实行仍存,非判无病。底层命题判词:真——市场异动事实由新digest汇总承载,明细按 compact_key=%s 回查。')%(
            plan['key'],d['tier'],d['rows'],d['scopes'],plan['key'],plan['key'])
        out.append(('market_tier_'+d['tier'],closeids,note))
    for x in plan['canonical']:
        ids=x['close_ids']
        if not ids: continue
        note=(refs(ids)+' 销——%s 机械压实:持仓市场结构 scope=%s 旧帧被最新帧 id=%d 取代;'
            '原始事实行仍存,非判无病/非风险解除。底层命题判词:真——持仓品种快速波动命题由最新帧承载,风险判读未销。')%(
            plan['key'],x['scope'],x['keep_id'])
        out.append(('pos_'+x['scope'],ids,note))
    return out

def validate(plan,closures,digesttexts):
    errors=[]; allclose=[]
    keeps={x['keep_id'] for x in plan['canonical']}
    pending={int(r['id']) for r in plan['rows']}
    digestnew=sum(len(d['ids']) for d in plan['digests'])
    if digestnew==0 and not any(x['close_ids'] for x in plan['canonical']):
        errors.append('empty action plan')
    for name,ids,note in closures:
        if len(ids)!=len(set(ids)): errors.append(name+': duplicate ids')
        if set(ids)&keeps: errors.append(name+': close overlaps keep')
        if not set(ids).issubset(pending): errors.append(name+': close id outside pending snapshot')
        got=[int(x) for x in re.findall(r'升件#(\d+)',note)]
        if sorted(got)!=sorted(ids): errors.append(name+': note refs mismatch')
        if note.replace('升件#','').find('#')>=0: errors.append(name+': stray # in closure note')
        allclose.extend(ids)
    if len(allclose)!=len(set(allclose)): errors.append('duplicate close across groups')
    for t,txt in digesttexts.items():
        if '#' in txt: errors.append('digest tier '+t+' contains #')
    return errors

def build_sql(plan):
    digesttexts={d['tier']:digest_note(plan,d) for d in plan['digests']}
    closures=closure_notes(plan)
    errors=validate(plan,closures,digesttexts)
    if errors: raise RuntimeError('validation: '+'; '.join(errors))
    allclose=[]
    for d in plan['digests']: allclose.extend(d['ids']+d['old_digest_ids'])
    for x in plan['canonical']: allclose.extend(x['close_ids'])
    guard=min(allclose)
    lines=['-- '+plan['key']+' zero-LLM escalation compaction; append-only INSERTs only',
           'SELECT pg_advisory_lock(7968);']
    # 并发压实幂等界：双拍同快照串行进锁后，第二拍各行因 guard/组首 id
    # 已不在 ops_esc_pending 而整组跳过——不重复销同一批事实行。
    for d in plan['digests']:
        gid=min(d['ids'])
        lines.append('INSERT INTO ops_event(seat,event,ticket,note,esc_class,esc_scope) SELECT %s,%s,%s,%s,%s,%s WHERE EXISTS (SELECT 1 FROM ops_esc_pending WHERE id=%d);'%(
            sq('探测席'),sq('升件'),sq(''),sq(digesttexts[d['tier']]),sq('market_structure'),sq('digest_tier_'+d['tier']),gid))
    for name,ids,note in closures:
        lines.append('INSERT INTO ops_event(seat,event,ticket,note) SELECT %s,%s,%s,%s WHERE EXISTS (SELECT 1 FROM ops_esc_pending WHERE id=%d);'%(
            sq('处置席'),sq('处置'),sq(''),sq(note),min(ids)))
    summary=('key=%s mode=auto total_before=%d target_rows=%d close=%d digest_rows=%d canonical_keep=%d after_est=%d——零LLM机械压实,域限market_structure')%(
        plan['key'],plan['total'],len(plan['rows']),plan['close_total'],len(plan['digests']),sum(1 for x in plan['canonical']),plan['after_est'])
    lines.append('INSERT INTO ops_event(seat,event,ticket,note) SELECT %s,%s,%s,%s WHERE EXISTS (SELECT 1 FROM ops_esc_pending WHERE id=%d);'%(
        sq('处置席'),sq('量表'),sq('esccompact'),sq(summary),guard))
    return '\n'.join(lines)+'\n',digesttexts,closures

def main(argv):
    write='--write' in argv
    min_rows=int(os.environ.get('COMPACT_MKT_MIN_ROWS','4'))
    if not env_dsn():
        print('FIN_PG_DSN missing',file=sys.stderr); return 1
    rows,total=load_rows()
    plan=build_plan(rows,total,min_rows=min_rows)
    actionable=bool(plan['digests'] or any(x['close_ids'] for x in plan['canonical']))
    print('key=%s total=%d target_rows=%d close=%d digests=%d canonical_keep=%d after_est=%d actionable=%s'%(
        plan['key'],plan['total'],len(plan['rows']),plan['close_total'],len(plan['digests']),
        sum(1 for x in plan['canonical']),plan['after_est'],str(actionable).lower()))
    for d in plan['digests']:
        print('digest tier=%s rows=%d scopes=%d old_digest_close=%d'%(d['tier'],d['rows'],d['scopes'],len(d['old_digest_ids'])))
    if not actionable:
        print('dry=ok noop')
        return 0
    sql,dt,cl=build_sql(plan)
    print('validation=ok closure_rows=%d sql_bytes=%d'%(len(cl),len(sql.encode())))
    if not write:
        print('dry=ok')
        return 0
    psql('',input_text=sql)
    post=psql('SELECT count(*) FROM ops_esc_pending').strip()
    print('write=ok post_pending='+post)
    return 0

if __name__=='__main__':
    try: sys.exit(main(sys.argv[1:]))
    except Exception as e:
        print('ERROR '+str(e),file=sys.stderr); sys.exit(1)

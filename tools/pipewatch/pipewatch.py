#!/usr/bin/env python3
# pipewatch.py v3 —— 工厂层票本位进度账(投影架构·tmux常驻·事件驱动·零token)
# v3根修(业主令2026-12-06「为什么会有出入」):废累积器棘轮,改投影——
#   每拍从权威源(ops_event台账+git物理+进程物理)全新推导,state只存first-seen。
#   僵尸三族(支删冻行/进程死冻行/销票留行)绝种;倒退态(落地拒)可表达=红色✗。
# 票生命周期梯:待领10→施工25→收口45→复审过60→待并75→列车80→已并90→生产100;✗拒=倒退态
import os,sys,json,subprocess,time,urllib.parse,re,datetime

STATUS='/tmp/pipeline-status.txt'
STATE='/tmp/pipewatch-state.json'
G='\033[32m'; Y='\033[33m'; R='\033[31m'; D='\033[2m'; C='\033[36m'; Z='\033[0m'

def sh(cmd):
    try: return subprocess.run(cmd,shell=True,capture_output=True,text=True,timeout=15).stdout.strip()
    except Exception: return ''

def bar(pct,w=10):
    f=int(round(pct*w/100.0))
    return G+'█'*f+D+'░'*(w-f)+Z

def dbenv():
    with open('/opt/o-research/env') as f:
        dsn=next(l.split('=',1)[1].strip().strip('"') for l in f if l.startswith('FIN_PG_DSN='))
    u=urllib.parse.urlparse(dsn)
    return dict(os.environ,PGUSER=urllib.parse.unquote(u.username or ''),PGPASSWORD=urllib.parse.unquote(u.password or ''),
        PGHOST=u.hostname or '',PGPORT=str(u.port or 5432),PGDATABASE=(u.path or '').lstrip('/'),PGSSLMODE='disable')

def psql(sql):
    try: return subprocess.run(['psql','-X','-qAt','-F','|','-c',sql],env=dbenv(),capture_output=True,text=True,timeout=8).stdout.strip()
    except Exception: return ''

def ticknum(s):
    m=re.search(r'(?:^|[^0-9])([0-9]{5})(?:[^0-9]|$)',s)
    return m.group(1) if m else ''

fetchtick=[0]
def scan():
    if time.time()-fetchtick[0]>300:
        sh('git -C /opt/o fetch origin --quiet 2>/dev/null'); fetchtick[0]=time.time()
    w={}
    # 验证车间:check_all进程——v3不限/opt/o-wt,任何cwd含票号即收(/tmp净树施工同样可见)
    w['verify']={}
    for pid in sh("pgrep -f 'scripts/check_all.sh'").splitlines():
        if not os.path.exists(f'/proc/{pid}/cwd'): continue
        try: cwd=os.readlink(f'/proc/{pid}/cwd')
        except Exception: continue
        if '/o-wt/' not in cwd and '/tmp/' not in cwd: continue
        wt=cwd.rstrip('/').split('/')[-1]
        if wt=='wt' and 'o-land' in cwd: wt='列车合并点:'+cwd.split('/')[-2].replace('o-land-','')
        try: logp=os.readlink(f'/proc/{pid}/fd/1')
        except Exception: logp=''
        # O-70200:transient unit fd/1=journal socket 非文件——cgroup 叶件
        # 取 .service 名备 journalctl 数据源（步进盲根修——只补源不动契形）
        unit=''
        if not (logp.startswith('/') and os.path.exists(logp)):
            try:
                leaf=open(f'/proc/{pid}/cgroup').read().strip().splitlines()[-1].rsplit('/',1)[-1]
                if re.fullmatch(r'[0-9A-Za-z_.@-]+\.service',leaf): unit=leaf
            except Exception: unit=''
        # 同 wt 多 pid（父壳+闸段关域子壳同 cmdline——O-70180 形）——
        # 取小 pid=最早起壳，etimes 窗最大保 --since 不缺早段头
        if wt not in w['verify'] or int(pid) < int(w['verify'][wt]['pid']):
            w['verify'][wt]={'pid':pid,'log':logp,'cwd':cwd,'unit':unit}
    w['worktrees']={}
    for d in sh('ls /opt/o-wt/ 2>/dev/null').splitlines():
        if os.path.isdir(f'/opt/o-wt/{d}'):
            w['worktrees'][d]=ticknum(d)
    w['branches']={}
    for line in sh("git -C /opt/o branch -r 2>/dev/null | grep -oE 'origin/(feat|fix|hotfix|revfix)/[^ ]+'").splitlines():
        br=line.strip().replace('origin/','')
        tip=sh(f"git -C /opt/o rev-parse origin/{br} 2>/dev/null")
        if tip: w['branches'][br]=tip
    w['master']=sh("git -C /opt/o rev-parse origin/master 2>/dev/null")
    w['local']=sh("git -C /opt/o rev-parse master 2>/dev/null")
    w['stamps']=set()
    for f in sh("ls /opt/o/.git/ 2>/dev/null").splitlines():
        if f.startswith('check-green-') and '.' not in f[12:]: w['stamps'].add(f[12:])
    return w

def verify_raw(d):
    """验证单元输出原文——fd/1 落文件走文件径（原语义不动）；
    transient unit fd/1=journal socket→journalctl --user -u <unit>
    --since <pid起> 补数据源（O-70200 步进盲根修——unit stdout/stderr
    皆入 user journal，取证见条目；--since 按 pid 起刻截=只收本跑，
    长命 unit(o-land-queue)跨激活历史不混入）。"""
    lp=d.get('log','')
    if lp.startswith('/') and os.path.exists(lp):
        try: return open(lp,errors='ignore').read()
        except Exception: return ''
    un=d.get('unit',''); pid=str(d.get('pid',''))
    if not un.endswith('.service') or not pid.isdigit(): return ''
    et=sh(f"ps -o etimes= -p {pid} 2>/dev/null").strip()
    if not et.isdigit(): return ''  # pid 已殁取不到起刻——不收全史防旧跑头混入
    since=time.strftime('%Y-%m-%d %H:%M:%S',time.localtime(time.time()-int(et)-2))
    return sh(f"journalctl --user -u '{un}' --since '{since}' -o cat --no-pager -q 2>/dev/null")

# ══ 投影核心:权威事件台账→每票最新相 ══
def ledger():
    """ops_event落地链事件→{ticketnum:{phase,reason,sha,branch}}——权威生命周期账本投影"""
    rows=psql("SELECT id,coalesce(ticket,''),event,left(regexp_replace(note,E'[\\n\\r]',' ','g'),200),extract(epoch from ts)::bigint FROM ops_event WHERE ts>now()-interval '5 days' AND (event IN ('候审','施工收口','复审过','落地拒','销案','销号','核销','废案') OR (event='落地' AND note LIKE ANY(ARRAY['落成%','列车入列%','落地暂缓%','落地败%']))) ORDER BY id")
    per={}
    for line in rows.splitlines():
        p=line.split('|',4)
        if len(p)<5: continue
        _id,tk,ev,note,te=p
        tn=''
        m=re.search(r'O-(\d{5})',tk)
        if m: tn=m.group(1)
        if not tn:
            mb=re.search(r'支=(\S+)',note)
            if mb: tn=ticknum(mb.group(1))
        if not tn: continue
        phase=''
        if ev=='落地拒':
            mr=re.search(r'因=(\S+)',note); phase='rejected'
        elif ev=='落地':
            if note.startswith('落成'): phase='landed'
            elif note.startswith('列车入列'): phase='train'
            elif note.startswith('落地暂缓'): phase='trainwait'
            elif note.startswith('落地败'): phase='rejected'
        elif ev in('销案','销号','核销','废案'): phase='closed'
        elif ev=='复审过': phase='reviewed'
        elif ev=='施工收口': phase='wrapped'
        elif ev=='候审': phase='waiting'
        if not phase: continue
        d=per.setdefault(tn,{})
        # 幂序即真相序——后行者覆盖(同票生命周期推进)
        d['phase']=phase
        try:
            d['ets']=int(te)
            if 'fts' not in d: d['fts']=int(te)
        except Exception: d['ets']=0
        if phase=='rejected':
            mr=re.search(r'因=(\S+)',note)
            d['reason']=mr.group(1) if mr else '?'
        mb=re.search(r'支=(\S+)',note)
        if mb: d['branch']=mb.group(1)
        ms=re.search(r'(?:sha=|尖=)([0-9a-f]{40})',note)
        if ms: d['sha']=ms.group(1)
    return per

def landed_sha_ancestor(br):
    """O-70390：支名票号→票面最新交付行(落成∪完工/候审/施工收口回执,
    复审过行自排除)提 sha 集→任一系 origin/master 祖先=票已落地结案。
    与 land_queue landed_closed 同判据（祖先实证高于配对要件纠察——
    O-70260/O-70300 祖先语义族延展）；支尖 committerdate 新于交付行
    =返修在飞不结案；git/DB/sha/行形败=fail-closed False（保守向）。
    O-70460 第二判径=票号考古（landed_closed 同判据延展）：rebase/
    手工 ff 落地令交付行 sha 永不入 master——sha 祖先判物理闭不了，
    origin/master log 票号词命中=内容实落同效（词边界=O-<数字> 后随
    非数字/行尾；ERE 须 --extended-regexp）。"""
    m=re.match(r'[a-z]+/(\d+)-',br or '')
    if not m or not re.fullmatch(r'[A-Za-z0-9._/-]+',br): return False
    tid=m.group(1); bre=re.escape(br)
    row=psql("SELECT extract(epoch from ts)::bigint||'|'||left(regexp_replace(note,E'[\\n\\r]',' ','g'),300) FROM ops_event /* pw:lc */"
        " WHERE ts>now()-interval '14 days' AND ("
        " ((event IN ('落地','落成') AND note LIKE '落成%')"
        " OR ((event='施工收口' OR event ~ '完工|候审|工单完工|回执'"
        " OR note ~ '^.{0,40}(完工回执|完工推支候审|候审回执|施工收口)')"
        " AND seat NOT IN ('复审席','落地件')"
        " AND note !~ '^复审过[[:space:]]*sha='))"
        f" AND (ticket ~ '^(O-|工单#)?{tid}$'"
        f" OR note ~ 'O-{tid}([^0-9]|$)'"
        f" OR note ~ '工单#{tid}([^0-9]|$)'"
        f" OR note ~ '{bre}([^0-9A-Za-z/_-]|$)')"
        " ORDER BY id DESC LIMIT 1")
    if '|' not in row: return False
    dts,note=row.split('|',1)
    if not dts.isdigit(): return False
    landed=False
    for s in re.findall(r'(?:尖=|尖末=|sha=|merge=)([0-9a-f]{40})',note):
        if sh(f"git -C /opt/o merge-base --is-ancestor {s} origin/master 2>/dev/null; echo $?").strip()!='0':
            continue
        landed=True
        break
    # O-70460 票号考古第二判径：sha 祖先判不证即落（无 sha 指纹面
    # 同走本径）——git log --grep 默认 BRE 不认 (|) 组须
    # --extended-regexp；零命中/exec 败=fail-closed False 不误放。
    if not landed and sh(f"git -C /opt/o log --extended-regexp --format=%H -1 --grep='O-{tid}([^0-9]|$)' origin/master 2>/dev/null").strip():
        landed=True
    if not landed: return False
    tip=sh(f"git -C /opt/o rev-parse --verify -q origin/{br} 2>/dev/null || git -C /opt/o rev-parse --verify -q {br} 2>/dev/null").strip()
    if not tip: return False
    cts=sh(f"git -C /opt/o log -1 --format=%ct {tip} 2>/dev/null").strip()
    return cts.isdigit() and int(cts)<=int(dts)

# ══ L2 负状态堵点账(O-70050)——按「在等谁」分账;零负状态整层不显 ══
def negblock():
    """返回[(行级,是否置顶红)]——tripped闸态置顶永显;各源0不占行。"""
    rows=[]
    # 闸态置顶律:cognition.budget.tripped 真源=app_config(参数调整行为
    # 审计投影——真源直读防审计断档);true=红色顶格永显(12-05预算闸跳断
    # 脑死亡20h屏面零征兆实证后不许invisible)
    tr=psql("SELECT value,extract(epoch from now()-updated_at)::int FROM app_config WHERE key='cognition.budget.tripped'")
    if '|' not in tr:  # 真源缺席→审计投影回退(老部署面/表结构变)
        tr=psql("SELECT substring(note from '新=(true|false)'),extract(epoch from now()-ts)::int FROM ops_event WHERE event='参数调整' AND note ~ 'key=cognition\\.budget\\.tripped' ORDER BY id DESC LIMIT 1")
    if '|' in tr:
        tv,ta=tr.split('|',1)
        if tv.strip() in('true','t'):
            bb=psql("SELECT count(*) FROM ops_event WHERE event='量表' AND ticket='budget_block' AND ts>now()-interval '1 hour'")
            rows.append((R+f"🔴 预算闸 tripped=true{Z} — {Y}闸态置顶·跳闸中{Z} 参数调整龄{int(ta)//3600}h{D} budget_block 1h×{bb or '?'}{Z}",True))
    # 等业主:condreq open(fin_condition_gap pending)/desk rulable/高valence升件
    own=[]
    cq=psql("SELECT count(*),COALESCE(min(extract(epoch from now()-requested_at))::int,0) FROM fin_condition_gap WHERE state='pending'")
    if '|' in cq:
        n,a=cq.split('|',1)
        if n.isdigit() and int(n)>0: own.append(f"condreq pending×{n} 最陈{int(a)/86400:.1f}d")
    dr=psql("SELECT count(*) FROM ops_ticket_desk WHERE closed IS NOT TRUE AND rulable IS TRUE")
    if dr.isdigit() and int(dr)>0: own.append(f"desk rulable×{dr}")
    ev=psql("SELECT count(*) FROM ops_esc_pending WHERE valence>=60")
    if ev.isdigit() and int(ev)>0: own.append(f"高valence升件×{ev}")
    if own: rows.append(('   '+Y+'等业主:'+Z+' '+' | '.join(own),False))
    # 等机器:落地拒未配对落成/dispstarve·constarve升件/超龄未领票
    mac=[]
    # 拒配对走双轻查+Python对拍(重CTE自联8s超时会偶发空→负状态闪烁
    # =invisible病复发;拆两查各轻,配对在内存完成)
    rej=psql("SELECT substring(note from '支=([A-Za-z0-9][A-Za-z0-9._/-]*)'),extract(epoch from ts)::bigint,extract(epoch from now()-ts)::int FROM ops_event WHERE event='落地拒' AND ts>now()-interval '5 days' ORDER BY id")
    lnd=psql("SELECT substring(note from '支=([A-Za-z0-9][A-Za-z0-9._/-]*)'),extract(epoch from ts)::bigint FROM ops_event WHERE event='落地' AND note LIKE '落成%' AND ts>now()-interval '5 days'")
    trm=psql("SELECT ticket,extract(epoch from ts)::bigint FROM ops_event WHERE event IN ('销案','废案','核销','销号') AND ts>now()-interval '5 days'")
    if rej and lnd:  # lnd空=查询败或5d零落成——保守不显拒计(防假阳性)
        try:
            lts={}
            for ln in lnd.splitlines():
                q=ln.split('|')
                if len(q)>=2 and q[0] and q[1].isdigit(): lts[q[0]]=max(lts.get(q[0],0),int(q[1]))
            # 逐支最新拒 vs 该支最新落成ts——落成晚于拒=已配对销账
            per={}
            for ln in rej.splitlines():
                q=ln.split('|')
                if len(q)>=3 and q[0] and q[1].isdigit() and q[2].lstrip('-').isdigit():
                    ts=int(q[1]); age=int(q[2])
                    if q[0] not in per or ts>per[q[0]][0]: per[q[0]]=(ts,age)
            tts={}
            if trm:
                for ln in trm.splitlines():
                    q=ln.split('|')
                    if len(q)>=2 and q[0] and q[1].isdigit(): tts[q[0]]=max(tts.get(q[0],0),int(q[1]))
            def closed(br,ts):
                if lts.get(br,0)>ts: return True  # 落成晚于拒=配对
                m=re.match(r'(?:feat|fix)/(\d+)',br or '')
                if m and tts.get('O-'+m.group(1),0)>ts: return True  # 票终结案晚于拒=已处置非弃置
                return False
            # O-70390 祖先结案配对（land_queue landed_closed 同判据同族
            # 延展）：直部署/landpipe 落地尖≠支尖≠票面sha——配对要件
            # （支=/票号字面）对移位落地永久失明=未配对假阳性（实证
            # 70310/60940/53727 等×6+starve×5）。票面最新交付行提
            # sha=|尖=|尖末=|merge= 40hex，任一系 origin/master 祖先
            # =已落地结案销账；git/DB/sha败=fail-closed不配对保守向。
            unpaired=[br for br,(ts,age) in per.items() if not closed(br,ts)]
            unpaired=[br for br in unpaired if not landed_sha_ancestor(br)]
            unpaired_n=len(unpaired)
            maxage=max((per[br][1] for br in unpaired),default=0)
            if unpaired_n: mac.append(f"落地拒未配对×{unpaired_n} 最陈{maxage//3600}h")
        except Exception: pass # tolerate: 拒配对解析败=本项缺席下拍重试,不炸整帧
    sv=psql("SELECT string_agg(esc_scope||'×'||c,' '),COALESCE(max(m),0) FROM (SELECT esc_scope,count(*) c,max(age_s) m FROM ops_esc_pending WHERE esc_scope ~ 'starved' GROUP BY 1) t")
    if '|' in sv:
        sc,ma=sv.split('|',1)
        if sc.strip() and sc.strip()!='|' and ma.strip().lstrip('-').isdigit():
            mac.append(f"starve升件 {sc.strip()} 最陈{int(ma)//3600}h")
    ul=psql("SELECT count(*),COALESCE(min(extract(epoch from now()-filed_ts))::int,0) FROM ops_ticket_desk WHERE closed IS NOT TRUE AND workable IS TRUE AND claimed IS NOT TRUE AND filed_ts<now()-interval '12 hours'")
    if '|' in ul:
        n,a=ul.split('|',1)
        if n.isdigit() and int(n)>0: mac.append(f"超龄未领票×{n} 最陈{int(a)/86400:.1f}d")
    if mac: rows.append(('   '+C+'等机器:'+Z+' '+' | '.join(mac),False))
    # 置顶红件提到最前;组行随后
    return sorted(rows,key=lambda x:not x[1])

# ══ L3 吞吐速率行(O-70050)——7d/24h双窗产/落/净差+涨潮符号+落地中位分列 ══
def throughput():
    p=psql("SELECT count(*) FILTER (WHERE filed_ts>now()-interval '7 days'),count(*) FILTER (WHERE filed_ts>now()-interval '24 hours') FROM ops_ticket_desk")
    l=psql("SELECT count(*) FILTER (WHERE ts>now()-interval '7 days'),count(*) FILTER (WHERE ts>now()-interval '24 hours') FROM ops_event WHERE event='落地' AND note LIKE '落成%'")
    if '|' not in p or '|' not in l: return f"── 吞吐: {D}?（账不可达）{Z}"
    p7,p24=map(int,p.split('|')); l7,l24=map(int,l.split('|'))
    # 涨潮/退潮:净差=产-落;24h窗净正=涨潮(库存增)负=退潮;零=平
    n24=p24-l24; n7=p7-l7
    tide=(Y+'涨潮↑'+Z) if n24>0 else ((C+'退潮↓'+Z) if n24<0 else (D+'平'+Z))
    if n24==0: tide=(Y+'涨潮↑'+Z) if n7>0 else ((C+'退潮↓'+Z) if n7<0 else (D+'平'+Z))
    # 落地中位时长:回执(支=/票号配对)→落成,直部署/列车分列
    med=''
    try:
        rec=psql("""SELECT substring(note from '支=([A-Za-z0-9][A-Za-z0-9._/-]*)'),min(extract(epoch from ts))::bigint,bool_or(note ~ 'lane=direct') FROM ops_event WHERE ts>now()-interval '14 days' AND seat NOT IN ('复审席','落地件') AND (event ~ '完工|候审|施工收口|工单完工|回执' OR note ~ '^.{0,40}(完工回执|完工推支候审|候审回执|施工收口)') AND note !~ '^复审过' GROUP BY 1""")
        land=psql("SELECT substring(note from '支=([A-Za-z0-9][A-Za-z0-9._/-]*)'),min(extract(epoch from ts))::bigint FROM ops_event WHERE event='落地' AND note LIKE '落成%' AND ts>now()-interval '14 days' GROUP BY 1")
        lm={}
        for ln in land.splitlines():
            q=ln.split('|')
            if len(q)>=2: lm[q[0]]=int(q[1])
        dur={'direct':[],'train':[]}
        for ln in rec.splitlines():
            q=ln.split('|')
            if len(q)>=3 and q[0] in lm:
                d=(lm[q[0]]-int(q[1]))/3600.0
                if 0<=d<720: dur['direct' if q[2]=='t' else 'train'].append(d)
        def medv(v):
            if not v: return '—'
            v=sorted(v); m=len(v)//2
            return f"{(v[m] if len(v)%2 else (v[m-1]+v[m])/2):.1f}h"
        med=f" 落地中位 {D}直部署{medv(dur['direct'])}/列车{medv(dur['train'])}{Z}"
    except Exception: med=''
    return f"── 吞吐: {D}7d产{p7}/落{l7} 净{p7-l7:+d} · 24h产{p24}/落{l24} 净{n24:+d}{Z} {tide}{med}"

# ══ L0 器官心跳层(O-70040)——resident_units登记×末跳龄对拍,四类证据阶;
#    与L2/L3渲染块物理隔离。拍距=app_config ops.nerve_registry(机读SSOT)
#    优先,登记表拍距列解析兜底;解析败/证据皆无='?'不猜;被动件豁免显事件驱 ══
RU='/opt/o/docs/resident_units.txt'

def ru_entries():
    out=[]
    try: lines=open(RU).read().splitlines()
    except Exception: return out
    for ln in lines:
        ln=ln.strip()
        if not ln or ln.startswith('#'): continue
        p=[x.strip() for x in ln.split('|')]
        if len(p)<5: continue
        out.append({'name':p[0],'cls':p[1],'beat':p[2],'host':p[3],'duty':p[4]})
    return out

_ncache=[0,{}]
def nerve_map():
    """ops.nerve_registry→{id:{period_s,beat_src}}——机读拍距/末搏源SSOT(fin_0331)"""
    if time.time()-_ncache[0]<300: return _ncache[1]
    m={}
    v=psql("SELECT value::text FROM app_config WHERE key='ops.nerve_registry'")
    try:
        for n in json.loads(v).get('nerves',[]):
            m[n.get('id','')]={'period_s':int(n.get('period_s') or 0),'beat_src':n.get('beat_src','')}
    except Exception: pass # tolerate: 登记册读败=空表→全件走拍距列兜底,不编数
    _ncache[0]=time.time(); _ncache[1]=m
    return m

def beat_period_s(beat):
    """拍距列→秒(取最小周期);无数字/纯常驻返None=活性判非龄判"""
    c=[]
    if '日拍' in beat: c.append(86400)
    for m in re.finditer(r'(\d+)\s*(secs|sec|min|hrs|hr|h|s|d)\b',beat):
        v=int(m.group(1)); u=m.group(2)
        c.append(v*{'s':1,'sec':1,'secs':1,'min':60,'h':3600,'hr':3600,'hrs':3600,'d':86400}[u])
    return min(c) if c else None

def nerve_id_for(e,nerves):
    n=e['name']; cands=[n]
    if n.startswith('cmd/'): cands.append('o-'+n.split('/',1)[1])
    m=re.search(r'(o-[A-Za-z0-9_-]+)\.service',e['duty'])
    if m: cands.append(m.group(1))
    for c in cands:
        if c in nerves: return c
    return None

def ctime_epoch(s):
    """systemctl时间戳'Sun 2026-12-06 10:05:21 CST'→epoch(剥TZ按本地解)"""
    s=(s or '').strip()
    if not s: return 0
    try: return int(time.mktime(time.strptime(' '.join(s.split()[:3]),'%a %Y-%m-%d %H:%M:%S')))
    except Exception: return 0

def sysd_show(units):
    """本机user systemd批量实查→{unit:{state,result,last_run,active_enter}}"""
    if not units: return {}
    q=' '.join(u+'.service' for u in units)
    out=sh(f"systemctl --user show {q} -p Id,ActiveState,Result,ActiveEnterTimestamp,ExecMainStartTimestamp,InactiveEnterTimestamp --no-pager 2>/dev/null")
    res={}; cur={}
    for ln in out.splitlines():
        if not ln.strip():
            if cur.get('Id'): res[cur['Id']]=cur
            cur={}; continue
        if '=' in ln:
            k,v=ln.split('=',1); cur[k]=v
    if cur.get('Id'): res[cur['Id']]=cur
    for uid,d in res.items():
        d['state']=d.get('ActiveState','')
        d['last_run']=max(ctime_epoch(d.get('ExecMainStartTimestamp','')),ctime_epoch(d.get('InactiveEnterTimestamp','')))
        d['up_s']=int(time.time()-ctime_epoch(d.get('ActiveEnterTimestamp',''))) if ctime_epoch(d.get('ActiveEnterTimestamp','')) else None
    return res

def ssh_oci_sysd(units):
    """OCI宿主机user systemd批量→{unit:{state,last_log}}——常驻判+末次日志龄"""
    if not units: return {}
    lst=' '.join(u+'.service' for u in units)
    cmd=("for u in "+lst+"; do "
         "st=$(systemctl --user is-active $u 2>/dev/null); "
         "j=$(journalctl --user -u $u -n 1 -o short-unix --no-pager -q 2>/dev/null | head -1); j=${j%% *}; "
         "echo \"$u|$st|$j\"; done")
    out=sh("ssh -o BatchMode=yes -o ConnectTimeout=5 oci '"+cmd+"' 2>/dev/null")
    res={}
    for ln in out.splitlines():
        p=ln.split('|')
        if len(p)>=3 and p[0]: res[p[0].replace('.service','')]={'state':p[1].strip(),'last_log':int(p[2]) if p[2].strip().isdigit() else 0}
    return res

def ssh_sg_docker(names):
    """SG宿主机docker容器态→{name:{state,started_epoch}}"""
    if not names: return {}
    lst=' '.join(names)
    out=sh("ssh -o BatchMode=yes -o ConnectTimeout=5 sg 'for c in "+lst+"; do docker inspect -f \"{{.Name}}|{{.State.Status}}|{{.State.StartedAt}}\" $c 2>/dev/null; done' 2>/dev/null")
    res={}
    for ln in out.splitlines():
        p=ln.split('|')
        if len(p)>=3 and p[0]:
            ep=0
            try: ep=int(datetime.datetime.fromisoformat(p[2].strip().replace('Z','+00:00')).timestamp())
            except Exception: pass
            res[p[0].lstrip('/')]= {'state':p[1].strip(),'last_log':ep}
    return res

def ssh_sg_simdrill():
    """SG宿主机simdrill cron日志龄(日拍cron+手动件唯一实证面)"""
    o=sh("ssh -o BatchMode=yes -o ConnectTimeout=5 sg 'stat -c %Y /var/log/o-simdrill.log 2>/dev/null' 2>/dev/null")
    try: return int(o.strip())
    except Exception: return 0

_esc=lambda s: s.replace("'","''")
def organblock():
    """L0心跳层→行列表。全绿压缩一行;红件展开;?=无据;豁免=事件驱/按需"""
    ents=ru_entries()
    if not ents: return []
    nerves=nerve_map(); now=time.time()
    items=[]
    for e in ents:
        beat=e['beat']
        exempt=bool(re.search(r'按需|一次性',beat))
        nid=nerve_id_for(e,nerves); nv=nerves.get(nid) if nid else None
        period=(nv or {}).get('period_s') or beat_period_s(beat) or 0
        items.append({'e':e,'nid':nid,'nv':nv,'period':period,'exempt':exempt})
    # duty文本roster名兜底(cmd/sweeper类——登记原文语义实读)
    def duty_roster(e):
        m=re.search(r'roster\s*beat\s*[（(]([^）)]+)[）)]',e['duty'])
        return m.group(1).strip() if m else ''
    # 定时脚本父service集——'(o-x.service'直载+'/.'简写双件(o-ops-relay/.urgent.service=o-ops-relay+-urgent)'
    def script_services(e):
        c=set(re.findall(r'[（(](o-[A-Za-z0-9_-]+)\.service',e['duty']))
        for m in re.finditer(r'(o-[A-Za-z0-9_-]+)/\.([A-Za-z0-9_-]+)\.service',e['duty']):
            c.add(m.group(1)); c.add(m.group(1)+'-'+m.group(2))
        return c
    # 在跑判:oneshot active/activating=执行中——末跑龄从ExecMainStart起算,长跑不冤枉
    def run_state(d):
        return d.get('state') in('active','activating')
    # ── 证据面收集(全件先归类再批量探,每拍一次ssh/一次systemctl批量) ──
    local_units={}; oci_units={}; sg_dk={}; sg_sim=False
    db_roster=set(); db_sig=[]; db_seat=set(); db_tbl=[]
    for it in items:
        if it['exempt']: continue
        e=it['e']; h=e['host']; cls=e['cls']
        # 本机systemd件收集:dev宿主oci单元+定时脚本父service+cmd本地宿主
        if cls in('oci单元','定时脚本'):
            if cls=='定时脚本':
                for un in script_services(e): local_units[un]=cls
            elif 'OCI' in h:
                un=e['name'].replace('/','-')  # oci单元名=单元名(host列裸'OCI'不载名)
                oci_units[un]=cls
            else:  # dev(models)/dev宿主→本机
                un=e['name'].replace('/','-')
                if un.startswith('o-'): local_units[un]=cls
        elif cls=='cmd入口':
            if it['nv'] and (it['nv'].get('beat_src') or '').startswith(('roster:','ops_sig:','ops_seat:','table:')):
                src=it['nv']['beat_src']; kind,_,arg=src.partition(':')
                if kind=='roster': db_roster.add(arg)
                elif kind=='ops_sig':
                    s,_,ev=arg.partition(':'); db_sig.append((s,ev))
                elif kind=='ops_seat': db_seat.add(arg)
                elif kind=='table': db_tbl.append(arg)
            # duty文本roster名兜底——登记原文语义实读(cmd/sweeper类)
            drm=re.search(r'roster\s*beat\s*[（(]([^）)]+)[）)]',e['duty'])
            if drm: db_roster.add(drm.group(1).strip())
            # 宿主机件兜底映射(host列点名运行面)
            if 'OCI' in h:
                m=re.search(r'(o-[A-Za-z0-9_-]+)',h)
                if m: oci_units.setdefault(m.group(1),cls)
            elif 'SG' in h:
                if e['name']=='cmd/simdrill': sg_sim=True
                else:
                    m=re.search(r'(o-[A-Za-z0-9_-]+?)(?:容器|镜像)',h)
                    if m: sg_dk.setdefault(m.group(1),cls)
            elif 'dev' in h:
                m=re.search(r'(o-[A-Za-z0-9_-]+)',h)
                if m: local_units.setdefault(m.group(1),cls)
    loc=sysd_show(sorted(local_units))
    oc=ssh_oci_sysd(sorted(oci_units)); sg=ssh_sg_docker(sorted(sg_dk)); sim=ssh_sg_simdrill() if sg_sim else 0
    # DB beat_src批量
    roster_age={}; sig_age={}; seat_age={}; tbl_age={}
    if db_roster:
        lst=','.join("'"+_esc(x)+"'" for x in db_roster)
        for ln in psql(f"SELECT name,extract(epoch from max(last_beat))::bigint FROM fin_employee_registry WHERE status='active' AND name IN ({lst}) GROUP BY name").splitlines():
            p=ln.split('|')
            if len(p)>=2 and p[1].isdigit(): roster_age[p[0]]=now-int(p[1])
    if db_seat:
        lst=','.join("'"+_esc(x)+"'" for x in db_seat)
        for ln in psql(f"SELECT seat,extract(epoch from max(ts))::bigint FROM ops_event WHERE seat IN ({lst}) GROUP BY seat").splitlines():
            p=ln.split('|')
            if len(p)>=2 and p[1].isdigit(): seat_age[p[0]]=now-int(p[1])
    if db_sig:
        cond=','.join(f"('{_esc(s)}','{_esc(v)}')" for s,v in db_sig)
        for ln in psql(f"SELECT seat,event,extract(epoch from max(ts))::bigint FROM ops_event WHERE (seat,event) IN ({cond}) GROUP BY 1,2").splitlines():
            p=ln.split('|')
            if len(p)>=3 and p[2].isdigit(): sig_age[(p[0],p[1])]=now-int(p[2])
    for arg in db_tbl:
        t,_,rest=arg.partition(':'); col=rest.split(':')[-1]
        if re.fullmatch(r'[a-z_][a-z0-9_]*',t) and re.fullmatch(r'[a-z_][a-z0-9_]*',col):
            r=psql(f'SELECT extract(epoch from max("{col}"))::bigint FROM "{t}"')
            if r.strip().isdigit(): tbl_age[arg]=now-int(r.strip())
    # ── 逐件判 ──
    def verdict(it):
        """→(色,龄s|None,证据src,附注)"""
        e=it['e']; cls=e['cls']; h=e['host']; per=it['period']; beat=e['beat']
        # cmd入口:beat_src→duty roster→宿主机件
        if cls=='cmd入口':
            nv=it['nv']; src=(nv or {}).get('beat_src','') or ''
            if src.startswith('roster:'):
                nm=src.split(':',1)[1]; a=roster_age.get(nm)
                if a is not None and per: return ('G',a,f'roster:{nm}',f'/{per}s拍')
            if src.startswith('ops_seat:'):
                a=seat_age.get(src.split(':',1)[1])
                if a is not None and per: return ('G',a,'ops_seat',f'/{per}s拍')
            if src.startswith('ops_sig:'):
                s,_,ev=src.split(':',1)[1].partition(':'); a=sig_age.get((s,ev))
                if a is not None and per: return ('G',a,f'ops_sig:{s}:{ev}',f'/{per}s拍')
            if src.startswith('table:'):
                a=tbl_age.get(src[6:])
                if a is not None and per: return ('G',a,'table:'+src[6:],f'/{per}s拍')
            drn=duty_roster(e)
            if drn:
                a=roster_age.get(drn)
                if a is not None and per: return ('G',a,f'roster:{drn}',f'/{per}s拍')
            # 宿主机件兜底
            if 'OCI' in h:
                m=re.search(r'(o-[A-Za-z0-9_-]+)',h); un=m.group(1) if m else ''
                d=oc.get(un)
                if d:
                    if d['state']=='active': return ('G',now-d['last_log'] if d['last_log'] else None,'ssh:oci·'+un,'常驻active'+(f" 迹{int((now-d['last_log'])/3600)}h" if d['last_log'] else ''))
                    return ('R',None,'ssh:oci·'+un,f"state={d['state'] or '?'}")
            elif 'SG' in h:
                if e['name']=='cmd/simdrill':
                    if sim:
                        a=now-sim; col='G' if (per and a<=per*2) else ('R' if per else 'G')
                        return (col,a,'ssh:sg·simdrill.log',f'/{per}s拍' if per else '')
                    return ('?',None,'ssh:sg·simdrill.log','日志缺席')
                m=re.search(r'(o-[A-Za-z0-9_-]+?)(?:容器|镜像)',h); un=m.group(1) if m else ''
                d=sg.get(un)
                if d:
                    if d['state']=='running': return ('G',now-d['last_log'] if d['last_log'] else None,'ssh:sg·docker:'+un,'常驻running')
                    return ('R',None,'ssh:sg·docker:'+un,f"state={d['state'] or '?'}")
            elif 'dev' in h:
                m=re.search(r'(o-[A-Za-z0-9_-]+)',h); un=m.group(1) if m else ''
                d=loc.get(un+'.service')
                if d:
                    if d['state']=='active': return ('G',now-d['last_run'] if d['last_run'] else None,'systemd·'+un,'常驻active')
                    return ('R',None,'systemd·'+un,f"state={d['state'] or '?'}")
            return ('?',None,'','')
        # oci单元/定时脚本:宿主机件直查(本机/ssh:oci)
        if cls=='定时脚本':
            cands=script_services(e)
            if not cands: return ('?',None,'','无父service')
            best=None; bu=''
            for un in cands:
                d=loc.get(un+'.service')
                if d and d['last_run'] and (best is None or d['last_run']>best['last_run']): best=d; bu=un
            if best:
                if run_state(best):
                    a=now-best['last_run']
                    return ('G',a,'systemd·'+bu,f'在跑{a//60}m/{per}s拍' if per else '在跑')
                a=now-best['last_run']
                col='G' if (not per or a<=per*2) else 'R'
                return (col,a,'systemd·'+bu,f'末跑龄/{per}s拍' if per else '末跑龄')
            return ('?',None,'systemd·'+'/'.join(sorted(cands)),'无运行戳')
        # oci单元
        if 'OCI' in h:
            un=e['name'].replace('/','-')
            d=oc.get(un)
            if d:
                if '常驻' in beat:
                    if d['state']=='active': return ('G',now-d['last_log'] if d['last_log'] else None,'ssh:oci·'+un,'常驻active')
                    return ('R',None,'ssh:oci·'+un,f"state={d['state'] or '?'}")
                if d['last_log']:
                    a=now-d['last_log']; col='G' if (per and a<=per*2) else ('R' if per else '?')
                    return (col,a,'ssh:oci·'+un,f'/{per}s拍' if per else '拍距未解')
                return ('?',None,'ssh:oci·'+un,'无日志')
            return ('?',None,'','ssh:oci不可达/单元缺')
        # dev宿主本机
        un=e['name'].replace('/','-')
        d=loc.get(un+'.service')
        if not d: return ('?',None,'','本机无此单元')
        if '常驻' in beat:
            if d['state']=='active': return ('G',d['up_s'],'systemd·'+un,'常驻active')
            return ('R',None,'systemd·'+un,f"state={d['state'] or '?'}")
        if run_state(d):
            a=now-d['last_run'] if d['last_run'] else 0
            return ('G',a,'systemd·'+un,f'在跑{a//60}m/{per}s拍' if per else '在跑')
        if d['last_run']:
            a=now-d['last_run']; col='G' if (per and a<=per*2) else ('R' if per else '?')
            return (col,a,'systemd·'+un,f'末跑龄/{per}s拍' if per else '拍距未解')
        return ('?',None,'systemd·'+un,'无运行戳')
    green=[];red=[];unk=[]
    for it in items:
        if it['exempt']: continue
        col,age,src,note=verdict(it)
        nm=it['e']['name']; h=it['e']['host']
        if col=='G':
            agestr=f"{age//3600}h{age%3600//60}m" if age is not None and age>=3600 else (f"{age//60}m{age%60}s" if age is not None and age>=60 else (f"{age}s" if age is not None else '?'))
            green.append((nm,agestr,src,note,h))
        elif col=='R':
            red.append((nm,src,note,h))
        else:
            unk.append(nm)
    # ── 渲染:全绿压缩一行;红展开;?计数+短名 ──
    T=len(green)+len(red); nex=len(unk)
    head=f"── 器官心跳: {G}{len(green)}/{T} 心跳齐{Z}"
    if nex: head+=f" {D}?×{nex}({','.join(u.split('/')[-1] for u in unk[:4])}{'…' if nex>4 else ''}){Z}"
    exm=sum(1 for it in items if it['exempt'])
    if exm: head+=f" {D}豁免×{exm}(事件驱/按需){Z}"
    lines=[head]
    for nm,src,note,h in red:
        lines.append(f"   {R}🔴{Z} {nm} — {Y}{note}{Z} {D}{src} {h}{Z}")
    return lines

def render(st,w):
    out=[f"═══ 票本位进度账 {time.strftime('%m-%d %H:%M:%S')} ═══"]
    sync='同步' if w['master']==w['local'] else '≠尖!'
    out.append(f"── master尖: {w['master'][:10]} 生产树{sync}")
    # ══ L0 器官心跳(O-70040)——与L2/L3渲染块物理隔离
    try: out.extend(organblock())
    except Exception as _e:
        out.append(f"── 器官心跳: {R}?（探测败 {_e}{Z}）") # tolerate: L0探测败不拖垮整帧,下拍重试
    closedids=set(psql("SELECT id FROM ops_ticket_desk WHERE closed IS TRUE").split())
    led=ledger()
    # ══ 物理活性证据
    evidence=set()
    for wt in w['verify']:
        tn=ticknum(wt)
        if tn: evidence.add(tn)
    import glob as _g
    for d in _g.glob('/opt/o-wt/*')+_g.glob('/tmp/sync*'):
        tn=ticknum(os.path.basename(d))
        if not tn: continue
        ct=sh(f"git -C {d} log -1 --format=%ct 2>/dev/null").strip()
        if ct.isdigit() and time.time()-int(ct)<86400: evidence.add(tn)
    # ══ 支面物理:祖先判定/戳
    brphys={}
    for br,tip in w['branches'].items():
        tn=ticknum(br)
        if not tn: continue
        anc=sh(f"git -C /opt/o merge-base --is-ancestor {tip} origin/master 2>/dev/null; echo $?").strip()
        hit=any(s==tip or s==tip[:len(s)] for s in w['stamps'])
        brphys[tn]={'ancestor':anc=='0','stamped':hit,'branch':br}
    # ══ 全票号宇宙=台账∪支面∪活性
    universe=set(led.keys())|set(brphys.keys())|evidence
    rows=[]
    nterm=0
    for tn in sorted(universe):
        L=led.get(tn,{}); B=brphys.get(tn,{})
        phase=L.get('phase','')
        # 终态判:销案/desk闭/落成/支已并——出局进计数
        if phase in('closed',) or tn in closedids or phase=='landed' or (B.get('ancestor') and phase not in('rejected',)):
            nterm+=1; continue
        # 考古抑制闸(先于定相):最新台账>36h且零物理零活支=dormant——
        # 非终态是「沉睡」非「在管」,再激活(新事件/新证据)自归
        if L.get('ets',0) and time.time()-L['ets']>129600 and tn not in evidence and not B:
            nterm+=1; continue
        # 投影定相:验证活性>拒>列车>台账相位>物理在场兜底
        if tn in evidence and any(ticknum(wt)==tn for wt in w['verify']):
            stage,pct,note='验证中',50,''
        elif phase=='rejected':
            stage,pct,note='✗落地拒',70,L.get('reason','?')
        elif phase in('train','trainwait'):
            stage,pct,note='列车中',80,''
        elif B.get('stamped') and phase in('reviewed','waiting','wrapped'):
            stage,pct,note='待并',75,''
        elif phase=='reviewed':
            stage,pct,note='复审过',60,''
        elif phase in('wrapped','waiting'):
            stage,pct,note='收口',45,''
        elif B.get('stamped'):
            stage,pct,note='待并',75,'缺复审'
        elif tn in evidence:
            stage,pct,note='施工',25,''
        else:
            continue  # 零台账零物理=非在管票,不占屏
        rows.append({'tn':tn,'stage':stage,'pct':pct,'note':note})
    # ══ desk可拣计数
    nwork=0; nstalled=0
    drows=psql("SELECT id,workable,claimed FROM ops_ticket_desk WHERE closed IS NOT TRUE OR closed IS NULL ORDER BY id DESC LIMIT 60")
    for line in drows.splitlines():
        p=line.split('|')
        if len(p)<3 or not p[0].isdigit(): continue
        tid,claimed=p[0],p[2]=='t'
        if claimed and tid in evidence: continue
        if claimed: nstalled+=1; continue
        nwork+=1
    # ══ first-seen持久化(耗时列唯一州)
    firsts=st.setdefault('firsts',{})
    for r in rows:
        ft=led.get(r['tn'],{}).get('fts',0)
        seed=time.strftime('%m-%d %H:%M',time.localtime(ft)) if ft else time.strftime('%m-%d %H:%M')
        old=firsts.get(r['tn'])
        if old and ft:
            try:
                oe=time.mktime((time.localtime().tm_year,)+time.strptime(old,'%m-%d %H:%M')[1:])
                if ft<oe: firsts[r['tn']]=seed
            except Exception: pass
        else: firsts.setdefault(r['tn'],seed)
    # 终态票firsts清理(防胀)
    livekeys={r['tn'] for r in rows}
    for k in list(firsts):
        if k not in livekeys and k in universe and len(firsts)>200: del firsts[k]
    # ══ 渲染
    out.append(f"── 票桌可拣: {Y}{nwork} 张{Z} 待领"+(f" {R}挂起{nstalled}{Z}" if nstalled else ''))
    out.append('── 进度账:')
    try: totalsteps=len([l for l in open('/opt/o/scripts/check_all.sh') if 'step "' in l]) or 20
    except Exception: totalsteps=20
    # 序数冒充基数根修(业主令2026-12-06「这个进度条和%,不是流?」):
    # 阶段是序数非定量——施工25%/收口45%类硬编码映射=伪精密,杀。
    # 条只在有真流处出现:验证段step X/Y可实测(日志步进/总步数);
    # 其余阶段=状态非进度,只呈「阶段+耗时」——无数据不编数。
    STGORD={'✗落地拒':0,'列车中':1,'待并':2,'复审过':3,'验证中':4,'收口':5,'施工':6}
    for r in sorted(rows,key=lambda x:(STGORD.get(x['stage'],9),x['tn'])):
        flow=''
        if r['stage']=='验证中':
            started=0
            for wt,d in w['verify'].items():
                if ticknum(wt)!=r['tn']: continue
                try: started=max(started,len([l for l in verify_raw(d).splitlines() if l.startswith('── ')]))
                except Exception: pass
            if started:
                vpct=min(int(started*100/totalsteps),99)
                flow=f"{bar(vpct)} {vpct:3d}% {D}验证{started}/{totalsteps}步{Z} "
            else:
                flow=f"{D}验证(步进未出){Z} "
        icon='✗' if r['stage'].startswith('✗') else '🔄️'
        stg=(R if r['stage'].startswith('✗') else Y)+r['stage']+Z
        fs=firsts.get(r['tn'],'')
        try:
            ft=time.strptime(fs,'%m-%d %H:%M'); el=int(time.time()-time.mktime((time.localtime().tm_year,)+ft[1:]))//60
            dur=f"{el//60}h{el%60:02d}m" if el>=60 else f"{el}m"
        except Exception: dur='?'
        nt=(' '+r['note'][:22]) if r['note'] else ''
        out.append(f"   {icon} {flow}#{r['tn']} — {stg} {D}耗时{dur}{Z}{nt}")
    if nterm: out.append(f"   {G}✓{Z} {D}已结案/落地 {nterm} 件(终态即销不占屏){Z}")
    # ══ L2/L3(O-70050)——负状态堵点账+吞吐速率;与L0心跳块物理隔离
    neg=negblock()
    if neg:
        out.append('── 堵点账(负状态):')
        out.extend(t for t,_ in neg)
    out.append(throughput())
    # ══ 车间实态
    out.append('── 验证车间:')
    if not w['verify']: out.append('   (空)')
    for wt,d in sorted(w['verify'].items()):
        hdrs=[]; raw=''
        try:
            raw=verify_raw(d)
            hdrs=[l for l in raw.splitlines() if l.startswith('── ')]
        except Exception: pass
        if hdrs:
            started=len(hdrs); curstep=hdrs[-1][3:].split('——')[0][:26]
            pct=min(95,int(started*100/totalsteps))
            out.append(f"   🔄️ {bar(pct)} {pct:3d}% {wt} — step{started}/{totalsteps} {curstep}")
        elif '等锁' in raw[-2000:]:
            out.append(f"   ⏸️ {wt} — {Y}排队等锁{Z}")
        else:
            et=sh(f"ps -o etimes= -p {d.get('pid','')} 2>/dev/null").strip()
            mins=int(et)//60 if et.isdigit() else 0
            out.append(f"   🔄️ {wt} — {Y}在跑{mins}min(步进未出){Z}")
    open(STATUS,'w').write('\n'.join(out)+'\n')
    open(STATUS+'.ts','w').write(str(time.time()))

def load():
    try: return json.load(open(STATE))
    except Exception: return {'firsts':{}}

def save(st): json.dump(st,open(STATE,'w'))

def gen_loop():
    st=load()
    if 'firsts' not in st: st={'firsts':{}}  # v2旧state迁徙:items累积器废弃
    mymtime=os.path.getmtime(__file__)
    while True:
        try:
            w=scan(); render(st,w); save(st)
        except Exception as e:
            with open('/tmp/pipewatch-gen.err','a') as ef:
                ef.write(f"{time.strftime('%m-%d %H:%M:%S')} 拍败(下拍重试): {type(e).__name__} {e}\n")
            time.sleep(10); continue
        logs=[d['log'] for d in w.get('verify',{}).values() if d.get('log','').startswith('/')]
        paths='/opt/o/.git/ '+' '.join(set(logs)) if logs else '/opt/o/.git/'
        subprocess.run(f'inotifywait -q -e create -e moved_to -e modify --timeout 60 {paths} >/dev/null 2>&1',shell=True)
        if os.path.getmtime(__file__)!=mymtime:
            os.execv(sys.executable,[sys.executable,__file__,'gen'])

def show():
    mymtime=os.path.getmtime(__file__)
    while True:
        body=open(STATUS).read() if os.path.exists(STATUS) else 'waiting…'
        ts=0.0
        try: ts=float(open(STATUS+'.ts').read())
        except Exception: pass
        age=str(int(time.time()-ts))+'s' if ts else '?'
        subprocess.run('clear',shell=True)
        print(f"── 屏钟 {time.strftime('%H:%M:%S')} 数据龄 {age} ──")
        print(body)
        # O-70040②屏自知死:末行本帧龄活算——gen死则龄随秒飞涨,监视者沉默不再无声
        print(f"── 本帧龄 {age} ──")
        time.sleep(1)
        if os.path.getmtime(__file__)!=mymtime:  # 与gen同律:码面改动自载零停机
            os.execv(sys.executable,[sys.executable,__file__,'show'])

if sys.argv[1:2]==['gen']: gen_loop()
elif sys.argv[1:2]==['show']: show()
elif sys.argv[1:2]==['once']:
    st=load()
    if 'firsts' not in st: st={'firsts':{}}
    w=scan(); render(st,w); save(st); print(open(STATUS).read())
    try: print(f"── 本帧龄 {int(time.time()-float(open(STATUS+'.ts').read()))}s ──")
    except Exception: pass
else: print('用法: pipewatch.py gen|show|once')

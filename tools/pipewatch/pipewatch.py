#!/usr/bin/env python3
# pipewatch.py v3 —— 工厂层票本位进度账(投影架构·tmux常驻·事件驱动·零token)
# v3根修(业主令2026-12-06「为什么会有出入」):废累积器棘轮,改投影——
#   每拍从权威源(ops_event台账+git物理+进程物理)全新推导,state只存first-seen。
#   僵尸三族(支删冻行/进程死冻行/销票留行)绝种;倒退态(落地拒)可表达=红色✗。
# 票生命周期梯:待领10→施工25→收口45→复审过60→待并75→列车80→已并90→生产100;✗拒=倒退态
import os,sys,json,subprocess,time,urllib.parse,re,datetime,glob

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
    # O-100016⑤ 链条在动面——digest拍+landpipe步进物化态（/tmp/landpipe-
    # <票>.result 每步落行非stdout——session/digest两径同件同面）
    w['landpipe']=scan_landpipe()
    w['digest']=scan_digest()
    return w

LANDPIPE_RESULT_GLOB='/tmp/landpipe-*.result'   # 桩测可覆写根
def scan_landpipe():
    """/tmp/landpipe-<票>.result→{tk:{verdict,last,ts,age}}——verdict=行
    在=终态已了；无verdict=在飞，last=末步 step=/state= 行。"""
    out={}
    for f in glob.glob(LANDPIPE_RESULT_GLOB):
        try: lines=open(f,errors='ignore').read().splitlines()
        except Exception: continue
        if not lines: continue
        tk=os.path.basename(f)[len('landpipe-'):-len('.result')]
        verdict=next((l for l in reversed(lines) if l.startswith('verdict=')),'')
        last=next((l for l in reversed(lines) if ' step=' in l and ' state=' in l),'')
        m=re.search(r'(\d{4}-\d{2}-\d{2}T[\d:]+)',lines[-1])
        out[tk]={'verdict':verdict,'last':last,'ts':m.group(1) if m else '',
                 'age':time.time()-os.path.getmtime(f)}
    return out

def scan_digest():
    """o-landpipe-digest 拍面——timer下拍+service在飞/末rc+末动作目标票。
    本机user systemd直读（landpipe digest宿主=dev非OCI——pgrep/结果件
    同域零ssh）。"""
    d={}
    try:
        nxt=sh("systemctl --user show o-landpipe-digest.timer -p NextElapseUSecRealtime --value 2>/dev/null").strip()
        if nxt and nxt!='n/a': d['next']=nxt
    except Exception: pass
    try:
        kv={}
        for l in sh("systemctl --user show o-landpipe-digest.service -p ActiveState,SubState,Result,ExecMainStartTimestamp --no-pager 2>/dev/null").splitlines():
            if '=' in l:
                k,v=l.split('=',1); kv[k]=v.strip()
        d['active']=kv.get('ActiveState',''); d['result']=kv.get('Result','')
        st=kv.get('ExecMainStartTimestamp','').split()
        if len(st)>=3: d['since']=st[-2]   # "Fri 2026-12-11 11:19:09 CST"→HH:MM:SS
    except Exception: pass
    try:
        j=sh("journalctl --user -u o-landpipe-digest.service -n 15 -o cat --no-pager -q 2>/dev/null")
        for l in reversed(j.splitlines()):
            m=re.search(r'(消化|跳)\s*(O-\d+)',l)
            if m: d['last']=f"{m.group(2)}{'消化' if m.group(1)=='消化' else '跳过'}"; break
    except Exception: pass
    return d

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

# ══ 投影消费面(O-70490)：生命周期/结案/可派性语义唯一正本=SQL视图
#    fin_ticket_lifecycle——本文件只搬列不判语义（语义三副本漂移根修：
#    旧 ledger()/landed_sha_ancestor()/渲染阶梯/negblock配对全删）。
#    物理直测面（进程/支尖/git祖先/戳）非语义——保留为事实证据。
def lifecycle():
    """fin_ticket_lifecycle→{tn:row}——SQL投影列原样搬运，零判据。"""
    rows=psql("SELECT tn,stage,stage_detail,closed,claimed,workable,rulable,dispatchable,susp_active,tier,filed_epoch,active_epoch,landed_epoch,sig_epoch,first_sig_epoch,block_cause FROM fin_ticket_lifecycle")
    per={}
    for line in rows.splitlines():
        p=line.split('|')
        if len(p)<16 or not p[0]: continue
        def _i(x):
            try: return int(x)
            except Exception: return 0
        per[p[0]]={'stage':p[1],'note':p[2],'closed':p[3]=='t','claimed':p[4]=='t',
                   'workable':p[5]=='t','rulable':p[6]=='t',
                   'disp':(True if p[7]=='t' else (False if p[7]=='f' else None)),
                   'susp':p[8]=='t','tier':p[9],'filed':_i(p[10]),'active':_i(p[11]),
                   'landed':_i(p[12]),'sig':_i(p[13]),'first':_i(p[14]),'block':p[15]}
    return per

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
    ev=psql("SELECT count(*) FROM ops_esc_pending WHERE valence>=60")
    if ev.isdigit() and int(ev)>0: own.append(f"高valence升件×{ev}")
    if own: rows.append(('   '+Y+'等业主:'+Z+' '+' | '.join(own),False))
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
    head=f"── 器官在岗: {G}{len(green)}/{T} 心跳齐{Z}"
    if nex: head+=f" {D}?×{nex}({','.join(u.split('/')[-1] for u in unk[:4])}{'…' if nex>4 else ''}){Z}"
    exm=sum(1 for it in items if it['exempt'])
    if exm: head+=f" {D}豁免×{exm}(事件驱/按需){Z}"
    lines=[head]
    for nm,src,note,h in red:
        lines.append(f"   {R}🔴{Z} {nm} — {Y}{note}{Z} {D}{src} {h}{Z}")
    return lines

# ══ O-70770 部署泳道——三行说清钱在哪一步 ════════════════════════════
def deploy_img_tag(inspect_out):
    """docker inspect 输出→(镜像tag sha段, StartedAt)——'o-core:44d21c98516a|2026-…'"""
    p=inspect_out.split('|')
    if len(p)<2: return '',''
    img=p[0].strip().split(':')[-1].strip()
    return img,p[1].strip()

def deploy_ticket_of(sha):
    """sha→票号——git log -1 提交面 O-\\d+ 首个命中(merge:landpipe O-x/直推[域:O-x]同径)"""
    if not re.fullmatch(r'[0-9a-f]{6,40}',sha or ''): return ''
    s=sh(f"git -C /opt/o log -1 --format=%s {sha} 2>/dev/null")
    m=re.search(r'O-\d+[A-Z]?',s)
    return m.group(0) if m else ''

def deploy_tickets_in_transit(deployed_sha):
    """在途票=deployed_sha..origin/master 提交面 O-票提取(祖先链对拍——
    git 物理裁定,landed 签字×镜像祖先链语义);FIFO 序=最旧先部署,去重保序。"""
    if not re.fullmatch(r'[0-9a-f]{6,40}',deployed_sha or ''): return []
    if sh(f"git -C /opt/o merge-base --is-ancestor {deployed_sha} origin/master 2>/dev/null; echo $?").strip()!='0':
        return []  # 产镜像不在 master 祖先链=对拍基准失效,不猜
    subs=sh(f"git -C /opt/o log {deployed_sha}..origin/master --format=%s 2>/dev/null").splitlines()
    seen=set(); out=[]
    for s in reversed(subs):  # git log 新→旧,屏显 FIFO 旧→新
        for m in re.finditer(r'O-\d+[A-Z]?',s):
            t=m.group(0)
            if t not in seen: seen.add(t); out.append(t)
    return out

def deploy_parse_procs(ps_out):
    """pgrep -af 输出→[(kind,ticket,sha8,pid)]——landpipe.sh O-x <sha> /
    deploy_at_sha.sh <sha> 两形;自匹配由调用方 bracket-pattern 防。"""
    res=[]
    for ln in ps_out.splitlines():
        m=re.match(r'\s*(\d+)\s+(.*)',ln)
        if not m: continue
        pid,cmd=int(m.group(1)),m.group(2)
        if 'landpipe' in cmd:
            tm=re.search(r'(O-\d+[A-Z]?)\s+([0-9a-f]{7,40})',cmd)
            res.append(('landpipe',tm.group(1) if tm else '',(tm.group(2) if tm else '')[:8],pid))
        elif 'deploy_at_sha' in cmd:
            sm=re.search(r'deploy_at_sha\.sh\s+([0-9a-f]{7,40})',cmd)
            res.append(('deploy','',(sm.group(1)[:8] if sm else ''),pid))
    # 同件去重——bash -c 壳与 nohup 脚本双 pid 同指一部署只显一次
    seen=set(); out=[]
    for r in res:
        k=(r[0],r[1],r[2])
        if k in seen: continue
        seen.add(k); out.append(r)
    return out

def deployblock():
    """三行部署泳道——①产实跑 ②在途 ③部署中;全件 ?=读败不猜。"""
    lines=[f"── {C}钱在哪一步:{Z}"]
    # ① 生产实跑——SG o-core 镜像 tag sha(=部署 commit 前12)+容器起龄
    ins=sh("ssh -o BatchMode=yes -o ConnectTimeout=5 sg 'docker inspect -f \"{{.Config.Image}}|{{.State.StartedAt}}\" o-core 2>/dev/null'")
    tag,started=deploy_img_tag(ins)
    if not tag:
        lines.append(f"   {Y}①生产实跑: ssh sg 读不了{Z}")
    else:
        full=sh(f"git -C /opt/o rev-parse {tag} 2>/dev/null").strip() or tag
        tk=deploy_ticket_of(full)
        age=''
        try:
            ep=int(datetime.datetime.fromisoformat(started.replace('Z','+00:00')).timestamp())
            h=(time.time()-ep)/3600
            age=f" 起{h:.1f}h" if h<48 else f" 起{h/24:.1f}d"
        except Exception: pass
        tk_s=f"({tk})" if tk else ''
        lines.append(f"   {G}①生产实跑{Z} o-core@{tag}{tk_s}{D}{age}{Z}")
        # ② 在途——产镜像..origin/master 票面
        tr=deploy_tickets_in_transit(full)
        if tr:
            show=tr[:6]; more=f" +{len(tr)-6}" if len(tr)>6 else ''
            lines.append(f"   {Y}②在途{Z} {'→'.join(show)}{more} {D}(已合master未进产镜像){Z}")
        else:
            lines.append(f"   {G}②在途{Z} {D}净——产=master尖{Z}")
    # ③ 部署中——deploy/landpipe 进程物理直读(宿主=dev 本机)
    ps=sh("pgrep -af 'deploy_at_sha[.]sh|landpipe[.]sh' 2>/dev/null")
    procs=deploy_parse_procs(ps)
    if not procs:
        lines.append(f"   {D}③部署中: 无{Z}")
    for kind,tk,sha8,pid in procs[:3]:
        et=sh(f"ps -o etimes= -p {pid} 2>/dev/null").strip()
        mins=int(et)//60 if et.isdigit() else 0
        what=f"{tk}@{sha8}" if tk else (sha8 or '?')
        lines.append(f"   {C}③部署中{Z} {kind} {what} {D}跑{mins}min pid={pid}{Z}")
    return lines

def render(st,w):
    out=[f"═══ 工程票流转实况 {time.strftime('%m-%d %H:%M:%S')} ═══"]
    sync='同步' if w['master']==w['local'] else '≠尖!'
    out.append(f"── 仓库最新: {w['master'][:10]} {'生产已同步' if sync=='同步' else R+'生产未同步!'+Z}")
    # ══ L0 器官心跳(O-70040)——与L2/L3渲染块物理隔离
    try: out.extend(organblock())
    except Exception as _e:
        out.append(f"── 器官在岗: {R}?（探测败 {_e}{Z}）") # tolerate: L0探测败不拖垮整帧,下拍重试
    life=lifecycle()  # 投影唯一消费面——阶段/终态/可派/死因全在SQL侧裁定
    # ══ L2 诚实失效(O-70560)——投影失联/陈旧即大字布告,永不静默裸奔
    mvage=psql("SELECT extract(epoch from now()-refreshed_at)::int FROM fin_pipe_mv_state WHERE id=1")
    if not life:
        out.append(f"── {R}⚠投影失联——票态行=物理证据裸奔,阶段/终态判词不可信{Z}")
    elif not mvage.isdigit():
        out.append(f"── {R}⚠投影状态不可读——staleness未知,票态行存疑{Z}")
    elif int(mvage)>600:
        out.append(f"── {R}⚠投影陈旧{int(mvage)//60}分——MV刷新器失联{Z}")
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
    # ══ 支面物理:祖先判定/戳（git/文件直测事实——非生命周期语义）
    brphys={}
    for br,tip in w['branches'].items():
        tn=ticknum(br)
        if not tn: continue
        anc=sh(f"git -C /opt/o merge-base --is-ancestor {tip} origin/master 2>/dev/null; echo $?").strip()
        hit=any(s==tip or s==tip[:len(s)] for s in w['stamps'])
        brphys[tn]={'ancestor':anc=='0','stamped':hit,'branch':br}
    # ══ 全票号宇宙=投影∪支面∪活性
    universe=set(life.keys())|set(brphys.keys())|evidence
    rows=[]
    nterm=0
    for tn in sorted(universe):
        V=life.get(tn,{}); B=brphys.get(tn,{})
        stage=V.get('stage') or ''
        # 终态判:投影终态(closed/landed=SQL裁定)∪支尖物理已并(直测)
        # ——出局进计数；reject 相位不被祖先判吞（拒因仍是真账）
        if stage in('closed','landed') or (B.get('ancestor') and stage!='reject'):
            nterm+=1; continue
        # 考古抑制闸(先于定相):投影最新信号>36h且零物理零活支=dormant——
        # 非终态是「沉睡」非「在管」,再激活(新事件/新证据)自归
        se=V.get('sig',0)
        if se and time.time()-se>129600 and tn not in evidence and not B:
            nterm+=1; continue
        # 定相=投影stage原样+物理覆盖(验证中/戳=直测事实非语义)
        if tn in evidence and any(ticknum(wt)==tn for wt in w['verify']):
            stg='验证中'; note=''
        elif stage=='reject':
            stg='✗落地拒'; note=V.get('note','?')
        elif stage=='train':
            stg='列车中'; note=''
        elif stage=='reviewed':
            stg='待并' if B.get('stamped') else '复审过'; note=''
        elif stage=='receipt':
            stg='待并' if B.get('stamped') else '收口'; note=''
        elif stage=='doing':
            stg,note=('待并','缺复审') if B.get('stamped') else ('施工','')
        elif stage in('open',''):
            # 零定相=未认领/无信号票——物理在场兜底同旧律
            if B.get('stamped'): stg,note='待并','缺复审'
            elif tn in evidence: stg,note='施工',''
            else: continue  # 零台账零物理=非在管票,不占屏
        else:
            continue
        rows.append({'tn':tn,'stage':stg,'note':note})
    # ══ desk可拣=dispatchable真集对拍+死票死因分解(全投影列消费)
    nwork=0; nstalled=0; dead={}
    for tn,v in life.items():
        if v['claimed'] and not v['closed'] and tn not in evidence: nstalled+=1
        if v['disp'] is True: nwork+=1
        elif v['stage'] in('','open') and v['workable'] and not v['claimed'] \
             and not v['closed'] and not v['landed']:
            c=v['block'] or '其他'; dead[c]=dead.get(c,0)+1
    # ══ first-seen持久化(耗时列唯一州)
    firsts=st.setdefault('firsts',{})
    for r in rows:
        ft=life.get(r['tn'],{}).get('first',0) or life.get(r['tn'],{}).get('filed',0)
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
    try: totalsteps=len([l for l in open('/opt/o/scripts/check_all.sh') if 'step "' in l]) or 20
    except Exception: totalsteps=20
    try:
        import sqlite3 as _s
        cx=_s.connect('file:'+os.environ.get('O_TICKETS_DB','/opt/o-research/share/tickets.db')+'?mode=ro',uri=True,timeout=3)
        lrows=cx.execute("""SELECT t.ticket,t.state,COALESCE(t.title,''),
          COALESCE((SELECT seat FROM transitions tr WHERE tr.ticket=t.ticket ORDER BY tr.id DESC LIMIT 1),'?'),
          COALESCE((SELECT tr2.ts FROM transitions tr2 WHERE tr2.ticket=t.ticket ORDER BY tr2.id DESC LIMIT 1),0)
          FROM tickets t WHERE t.state NOT IN ('deployed','dropped') ORDER BY t.prio,t.ticket""").fetchall()
        nlnd=cx.execute("SELECT count(*) FROM tickets WHERE state IN ('deployed','dropped')").fetchone()[0]
        sigs=cx.execute("""SELECT ticket,seat,(ts-2440587.5)*86400,state FROM transitions ORDER BY id DESC LIMIT 4""").fetchall()
        cx.close()
    except Exception as _e:
        lrows=[]; nlnd=0; sigs=[]
    out.append(f'── 票在哪一站: 在飞{len(lrows)}件')
    if not lrows and not sigs and nlnd==0:
        out.append(f"   {R}台账库读不了{Z}")
    LSTG={'dispatched':'已派未接','accepted':'已接待开工','building':'施工中','closed':'施工完待审','reviewing':'复审中','rejected':'✗被驳回','landed':'已合并待部署'}
    LORD={'✗被驳回':0,'已合并待部署':1,'复审中':3,'验证中':4,'施工完待审':5,'施工中':6,'已接待开工':7,'已派未接':8}
    for tk,stt,ti,seat,ts2 in sorted(lrows,key=lambda x:(LORD.get(LSTG.get(x[1],x[1]),9),x[0])):
        stg=LSTG.get(stt,stt)
        tn5=re.sub(r'[^0-9]','',tk)[-5:]
        if tn5 and any(ticknum(wt)==tn5 for wt in w['verify']): stg='验证中'
        col=R if stg.startswith('✗') else (C if stg in('复审中','已合并待部署') else Y)
        try:
            mins=int(time.time()-((ts2-2440587.5)*86400))//60 if ts2 else 0
            dur=f"{mins//60}小时{mins%60}分" if mins>=60 else f"{mins}分钟"
        except Exception: dur='?'
        tis=(' · '+ti[:18]) if ti else ''
        out.append(f"   🔄️ {tk} — {col}{stg}{Z} 在{seat}手上 {D}停留{dur}{Z}{D}{tis}{Z}")
    if nlnd: out.append(f"   {G}✓{Z} {D}已上线/废案 {nlnd} 件(办结不占屏){Z}")
    if sigs:
        sf=[]
        for tk,seat,ep,stt in sigs:
            hh=time.strftime('%H:%M',time.localtime(ep))
            sf.append(f"{D}{hh} {tk} {LSTG.get(stt,stt)}({seat}){Z}")
        out.append("   最近动向: "+"  ".join(sf))
    # ══ O-70770 部署泳道——钱在哪一步(产实跑/在途/部署中三行)
    try: out.extend(deployblock())
    except Exception as _e:
        out.append(f"── {C}钱在哪一步:{Z} {Y}?（探测败 {_e}{Z}）") # tolerate: 泳道探测败不拖垮整帧
    # ══ L2/L3(O-70050)——负状态堵点账+吞吐速率;与L0心跳块物理隔离
    neg=negblock()
    if neg:
        out.append('── 卡在哪:')
        out.extend(t for t,_ in neg)
    out.append(throughput())
    # ══ 落地链在动面(O-100016⑤)——digest拍行+landpipe步进+verify在飞
    #    三件同屏：链条动不动不靠席位闲忙当代理指标（2026-12-11三度
    #    误判实证——verify善终交接未发生时席位空载假象）。
    dg=w.get('digest') or {}
    if dg:
        if dg.get('active') in ('active','activating'):
            out.append(f"── 落地digest拍: {R}在飞{Z} 自{dg.get('since','?')} 末动={dg.get('last','-')} 下拍={dg.get('next','-')}")
        else:
            out.append(f"── 落地digest拍: {G}闲{Z} 末rc={dg.get('result','-') or '-'} 下拍={dg.get('next','-')}")
    lp=w.get('landpipe') or {}
    inflight={k:v for k,v in lp.items() if not v['verdict'] and v['age']<21600}
    stale={k:v for k,v in lp.items() if not v['verdict'] and v['age']>=21600}
    failed={k:v for k,v in lp.items() if v['verdict'].startswith('verdict=failed') and v['age']<86400}
    if inflight or stale or failed:
        out.append('── 落地在飞:')
        for tk in sorted(inflight):
            v=inflight[tk]
            m=re.search(r'step=(\w+)',v['last']); st=m.group(1) if m else '?'
            out.append(f"   🚂 {tk} — {Y}step={st}{Z} 自{v['ts'][11:19] if v['ts'] else '?'}")
        for tk in sorted(stale):
            out.append(f"   {R}❗ {tk} — 无verdict超6h疑似断链(verify善终交接未发生族){Z}")
        for tk in sorted(failed):
            v=failed[tk]
            m=re.search(r'step=(\w+)',v['verdict']); st=m.group(1) if m else '?'
            out.append(f"   {R}❌ {tk} — 败@{st} {v['ts'][11:19] if v['ts'] else ''}{Z}")
    # ══ 车间实态
    out.append('── 正在验证:')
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
            out.append(f"   🔄️ {wt} — {Y}在跑{mins}min(还没出进度){Z}")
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
        # O-70720事驱根修：席位签字写 tickets.db 即触发重渲——签字事件入watch面,
        # 退化轮询的病根(签字不在paths=屏面最长60s盲)消除;O_TICKETS_DB同源可配
        tdb=os.environ.get('O_TICKETS_DB','/opt/o-research/share/tickets.db')
        base=f'/opt/o/.git/ {tdb}'
        paths=base+' '+' '.join(set(logs)) if logs else base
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

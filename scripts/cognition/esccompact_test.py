#!/usr/bin/env python3
# esccompact_test.py —— esccompact 纯夹具桩测（零 DB）：覆盖 digest/持仓canonical/
# 旧digest替换/保留件不闭合/引用对拍五锚；O-78870 增非持仓 TTL 归档锚。
import sys, os
sys.dont_write_bytecode=True
sys.path.insert(0, os.path.dirname(__file__))
import esccompact

def row(i,cls,scope,note,age=100):
    return {'id':i,'esc_class':cls,'esc_scope':scope,'note':note,'age_s':age}

def main():
    rows=[]
    for i in range(10,14):
        rows.append(row(i,'market_structure','AAA-USDT-SWAP','mkts rapid_move tier=A rapid_move inst=AAA dir=down win=1h move=-5.%d%% ref_px=1'%i,100+i))
    rows.append(row(20,'market_structure','digest_tier_A','esccompactOLD tier=A digest'))
    rows.append(row(30,'market_structure_pos','H-USDT-SWAP','pos old'))
    rows.append(row(31,'market_structure_pos','H-USDT-SWAP','pos new'))
    plan=esccompact.build_plan(rows,total=20,min_rows=4,key='esccompactTEST')
    assert len(plan['digests'])==1, plan
    d=plan['digests'][0]
    assert d['ids']==[10,11,12,13] and d['old_digest_ids']==[20], d
    sql,dt,cl=esccompact.build_sql(plan)
    assert len(cl)==2, cl
    allrefs=' '.join(x[2] for x in cl)
    for i in [10,11,12,13,20,30]: assert '升件#%d'%i in allrefs
    assert '升件#31' not in allrefs
    assert '部署' not in allrefs and '对账' not in allrefs
    assert 'compact_key=esccompactTEST' in sql
    small=esccompact.build_plan(rows[:3],total=10,min_rows=4,key='esccompactTEST')
    assert not small['digests'], 'threshold must suppress tiny digest'
    chgrows=[]
    for i in range(40,44):
        chgrows.append(row(i,'market_structure','BBB-USDT-SWAP','mkts vol_spike tier=A vol_spike inst=BBB dir=down chg=-16.62% volx=4.1',200+i))
    chgplan=esccompact.build_plan(chgrows,total=4,min_rows=4,key='esccompactCHG')
    assert len(chgplan['digests'])==1, chgplan
    chgnote=esccompact.digest_note(chgplan,chgplan['digests'][0])
    assert 'BBB-USDT-SWAP[n=4 max=16.62%' in chgnote, chgnote
    assert esccompact.mv('x move=-5.25% y') == -5.25
    assert esccompact.mv('x chg=3.5% y') == 3.5
    assert esccompact.mv('x drift=9% y') is None

    # O-78870 红桩：>24h 非持仓 market_structure（逐条/类级digest/旧compact digest）
    # 不再因不足 min_rows 永驻待决——TTL 后降观测归档并销原升件；持仓面同龄不受影响。
    stalerows=[
        row(50,'market_structure','STALE-USDT-SWAP','mkts rapid_move tier=A rapid_move inst=STALE dir=up win=1h move=9.71% ref_px=1',90000),
        row(51,'market_structure','*','mktsdigest win=30m0s n=2 kinds=rapid_move:2 items=AAA:rapid_move:up:s2',100000),
        row(52,'market_structure','digest_tier_B','esccompactOLD tier=B digest',110000),
        row(53,'market_structure_pos','H-USDT-SWAP','mkts rapid_move tier=A rapid_move inst=H dir=down win=1h move=-8% ref_px=1',120000),
        row(54,'market_structure','FRESH-USDT-SWAP','mkts rapid_move tier=A rapid_move inst=FRESH dir=up win=1h move=8% ref_px=1',100),
    ]
    staleplan=esccompact.build_plan(stalerows,total=5,min_rows=4,key='esccompactSTALE',stale_after_s=86400)
    assert len(staleplan['stales'])==1, staleplan
    assert staleplan['stales'][0]['ids']==[50,51,52], staleplan['stales']
    assert not staleplan['digests'], 'aged rows must not be reborn as fresh pending digest'
    stalesql,_,stalecl=esccompact.build_sql(staleplan)
    allstalerefs=' '.join(x[2] for x in stalecl)
    for i in [50,51,52]: assert '升件#%d'%i in allstalerefs
    assert '升件#53' not in allstalerefs and '升件#54' not in allstalerefs
    assert "'观测'" in stalesql and 'stale_digest' in stalesql, stalesql
    assert 'TTL' in stalesql and '24h' in stalesql, stalesql

    # 同龄四件也不许先压成新待决 digest 再续命——TTL 优先于 tier 压实。
    agedtier=[]
    for i in range(60,64):
        agedtier.append(row(i,'market_structure','OLD%d-USDT-SWAP'%i,'mkts rapid_move tier=A rapid_move inst=OLD%d dir=up win=1h move=8%% ref_px=1'%i,90000+i))
    agedplan=esccompact.build_plan(agedtier,total=4,min_rows=4,key='esccompactAGED',stale_after_s=86400)
    assert not agedplan['digests'], agedplan
    assert sorted(i for x in agedplan['stales'] for i in x['ids'])==[60,61,62,63], agedplan['stales']

    chunkplan=esccompact.build_plan(stalerows[:3],total=3,min_rows=4,key='esccompactCHUNK',stale_after_s=86400,stale_chunk=2)
    assert [x['ids'] for x in chunkplan['stales']]==[[50,51],[52]], chunkplan['stales']
    chunksql,_,chunkcl=esccompact.build_sql(chunkplan)
    assert len(chunkcl)==2 and chunksql.count("'stale_digest'")==2, chunksql
    print('esccompact_test: PASS')
if __name__=='__main__': main()

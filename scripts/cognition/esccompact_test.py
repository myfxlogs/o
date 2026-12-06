#!/usr/bin/env python3
# esccompact_test.py —— esccompact 纯夹具桩测（零 DB）：覆盖 digest/持仓canonical/
# 旧digest替换/保留件不闭合/引用对拍五锚。
import sys, os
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
    print('esccompact_test: PASS')
if __name__=='__main__': main()

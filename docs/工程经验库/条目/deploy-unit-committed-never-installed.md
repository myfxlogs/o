---
schema_version: 2
id: deploy-unit-committed-never-installed
kind: pitfall
risk: high
status: verified
keywords: [systemd 单元, deploy/*.timer, 装机闭环, 静默死亡, unit_registry, opstool_reconcile, 候审滞留]
scope: [deploy/ 单元对, scripts/opstool_reconcile.sh, scripts/unit_watch.sh, ops.unit_registry]
summary: deploy/*.service|timer 入仓≠装机启用——O-70870 立案环单元对落地后零安装静默死亡 30h+，量表零拍无人察；单元生命周期须有「入仓→装机→差分盯防」闭环，reconcile 收养对件+unit_registry 登记缺一即盲区。
first_seen: 2026-12-10
last_verified: 2026-12-10
skills: [KB维护]
evidence_refs:
  - type: commit
    ref: aaa770d9a
  - type: server_fact
    source: postgres
    query: "ops_event seat='立案环' 全量=8 行全在 2026-12-09 01:39-01:47（开发期手跑）；此后零拍；systemctl --user 无 o-escfile.*；~/.config/systemd/user/ 无对件"
    observed_at: 2026-12-10T07:20:00Z
  - type: ticket
    ref: O-99960
---
## 事实/症状
O-70870 机器立案环（esc_auto_file.py+o-escfile.{service,timer}）2026-12-09 落地，验收四条全实证——但实证全是开发期手跑。落地后立案环 ops_event 量表**零拍**：15 件审计升件积压 pending 无人滤网，2 件候审件靠 COS 手工转票。`deploy/o-escfile.*` 在仓、`docs/resident_units.txt` 已登记、check_resident_units 闸全绿——而 `~/.config/systemd/user/` 里该对件**从未存在**。
## 根因
单元生命周期断在「入仓→装机」缝：deploy/*.service|timer 入仓后无人负责拷入 systemd 目录+enable。全仓装机径是**各家自举**——opstool_reconcile 管自己+cto-dispatch、canonhit/pipewatch 各有 reconcile 臂；o-escfile 无任何收养方=永久死件。叠加二层盲区：`ops.unit_registry`（unit_watch 差分盲防册）未登记该对件，连「死了」都无人报。
## 修法
O-99960 三件套：①`opstool_reconcile.sh` 单元对清单 +o-escfile（可选对件——在册即装机 enable+start，停摆下拍自愈）；②`fin_0392` 迁移把对件追加进 `ops.unit_registry`（追加式 jsonb 拼接不互覆+@>幂等闸）；③`esc_auto_file_test.py` 补幂等/超时/责任归属/资金语义/撞号守卫测试锚。
## 反证条件 / 适用边界
凡「deploy/ 单元对 + 自有 reconcile/registry 登记」俱在的单元不在本坑面；oci 单元（deploy_oci.sh 臂）与本机 user 单元是两套装机面勿混。
## 泛化判断
「文件在仓」≠「器官在跑」——凡新增 resident unit 必须三件套同票落：deploy 对件 + 装机收养方（reconcile 清单/自举臂）+ 差分盯防登记（unit_registry）。缺装机方=出生即死；缺盯防登记=死了无声。check_resident_units 只对拍仓内登记↔文件存在，管不到 systemd 实态——登记册绿不等于活着。

---
schema_version: 2
id: deploy-stale-image-conditional-order-fill
kind: pitfall
risk: high
status: observed
keywords: [deploy_cmcweb, docker save, 镜像船运, 切换断言, 旧镜像, triggerPrice, 误成交, healthy老镜像, 切换窗口, O-54615]
scope: [部署管道, cmcweb 写面, 生产实证序]
summary: 镜像船运窗口期探针打到旧镜像——新字段 triggerPrice 被 54612 旧码吞=市价径成交 Sell 2500@0.29192 真仓；脚本完工判据只有 healthy（老镜像照样 healthy）不验运行 tag——修法=deploy 收尾断言 Config.Image==期望 TAG，生产实证必等完工戳+imgid 对拍后动手
first_seen: 2026-12-02
last_verified: 2026-12-02
skills: []
evidence_refs:
  - type: doc
    ref: scripts/deploy_cmcweb.sh
  - type: doc
    ref: ops_event O-54615 坑实报行（2026-12-02）
  - type: doc
    ref: fin_cmc_write_intent intent_id=O54615-probe-1
---

# 部署切换窗口实证探针→旧镜像吞新字段=市价误成交

## 现象

O-54615 条件单面生产实证：`docker save|gzip|ssh docker load` 船运
991MB 镜像走慢 WAN 需 10+ 分钟；输出停在「船运」行看似卡死（实际仍在
传）。此时打 `POST /write/intent {triggerPrice:0.35}`——容器仍跑旧
54612 镜像：未知字段被 JSON 解码静默吞→走市价执行径→**真实成交**
Sell 2500 @0.29192（orderId O2-G7-C941NH，约 $730 名义），与本票
「零成交验证」意图相反。

脚本最终在 ~15:11 自行完成（compose up+healthy）——部署没死是我误判；
但窗口期的探针已经产生了不可逆副作用。

## 根因（两层）

1. **脚本完工判据只有 health**：healthy 断言对「换了新镜像」零区分度——
   老镜像 healthy 照样放行，收尾 echo 给出假成功感。
2. **新字段前向兼容坑**：旧码 json.Decoder 对未知字段静默丢弃——
   triggerPrice 在 54612 码面上等于不存在，条件单语义退化为市价单。
   凡「新参数字段依赖新部署」的实证，**版本对拍是前置闸**不是事后查。

## 修法（已落）

- `deploy_cmcweb.sh` 收尾加切换断言：
  `Config.Image == 期望 TAG` 不符即 die（healthy 老镜像不得放行）。
- 实证序铁律：等 ✅ 完工戳 + `docker inspect imgid` 对拍后再打写面探针。
- 船运观察法：`ssh sg 'docker images | grep <tag>'` 直查落没落到，
  不以「输出行停」断死活（后台命令 get_output 无增量≠进程死）。

## 痕迹

- fin_cmc_write_intent `O54615-probe-1` state=confirmed（旧码路径如实记）
- ops_event O-54615 坑实报行；误成交仓并入 hedge 序列（方向同向、
  2500 ≤ max_units 36500 闸内——归属 hedge batch0 零星填充记）

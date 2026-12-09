---
schema_version: 2
id: drift-seed-catastrophic-blindness
kind: pitfall
risk: high
status: verified
keywords: [driftKill, drift_open_bps, 基线播种, 灾难绝对闸, band_eff, 腿量漂移, delta_drift, O-82061, O-70650, 复审82804]
scope: [internal/guard/facts.go, internal/guard/driftqty.go, internal/guard/driftqty_test.go, fin_position.drift_open_bps, guard.drift_catastrophic_bps, guard.drift_seed_max_bps]
mech: [mech#名册盲]
immune_layer: [机制防呆]
summary: 宽赦后首拍把当前 diffBps 无上限播种为 drift_open_bps——perp 腿全损的 10000bps 灾难值被当基线，band_eff=mult×|seed| 撑到永不触发=腿损盲；修法=播种前灾难绝对闸（diff≥cat 直通滞回链，灾难值永不入基线）+seed_max 基线上限+band_eff 钳 mult×seed_max 归一存量污染
first_seen: 2026-12-09
last_verified: 2026-12-09
skills: []
scenes: [delta_drift判死链, 基线播种, 灾难腿损, 复审驳回根修, 钱径守卫]
evidence_refs:
  - type: ticket
    ref: O-82061
  - type: doc
    ref: ops_event#82804 复审驳回（31min+diff=10000 第二拍仍 false，seeded=10000 band_eff=20000 实证）
  - type: doc
    ref: ops_event#97408 自我接续 P1 验收要求
  - type: doc
    ref: internal/guard/facts.go driftKill/driftSustain
---

## 事实/症状

O-70650 部署的基线播种机制被复审驳回（#82804）：宽赦期（默认
30min）内 perp 腿全损的仓，宽赦后首拍 diffBps=10000 被**无上限**
播种为 `drift_open_bps`→`band_eff=max(hedge_band, 2×10000)=20000`→
diff 永远≤带→delta_drift 永不触发。复审桩实证：pos 龄 31min+
diff=10000 连调两次 driftKill 第二拍仍 false。真腿全损反而比
正常仓更「安全」——灾难值被canon化成基线=名册盲顶格形态。

## 根因或策略解释

「首拍实测值=稳态基线」的前提是首拍值属于**生理噪声域**——但
代码不验证前提直接落列。基线机制的本意是「让 band 罩住持续性
粒度残差」，实现却成了「让 band 罩住任何首拍值」：播种无闸、
band_eff 无顶、存量污染值无归一。三处缺一即盲区复发：
①播种收灾难值；②band_eff 随 |seed| 线性无界放大；③已落库的
污染基线没有任何上限机制能拉回来。

## 处置

取舍=spec 二选一取「**播种前绝对闸**」主径，基线/带宽上限为
spec②「基线播种必须有上限」独立要求的同链兑现：

- `guard.drift_catastrophic_bps`（缺省 9000=单腿 relLoss 差分
  90%——「venue 实读量接近零/缺失且另一腿仍在」的等效 diffBps
  判据；venue 读败仍走 facts_missing 跳判不杀，读败≠腿损）：
  diff≥阈在**播种与 band_eff 之前**判，直通 `driftSustain`
  滞回确认链——灾难值永不入 `drift_open_bps`，闸不被 band_eff/
  噪声自适应/任何播种值覆盖；ge=true 等值亦杀（spec「达到/
  高于灾难阈杀」）。
- `guard.drift_seed_max_bps`（缺省 1000=生理基差噪声上界）：
  播种写 `min(diff,seed_max)`——超界残差不入基线，由
  `band_eff≤mult×seed_max` 兜住走正常判死链。
- `band_eff` 钳 `mult×seed_max`：存量污染基线（部署窗已落大值）
  每拍归一——持续超带宽照杀，不依赖人工清库。
- 滞回确认/幼仓宽赦/腿量证据口径全保留：`driftSustain` 公共尾
  复用同一 breach 计时面，杀仓仍凭不可逆腿量证据（confirm_s
  跨拍），价格/基差呼吸结构性零入量不变。

## 判读要点

- 「首拍实测=基线」类机制必须自带**域校验**：实测值先过
  「此值是否属于该被基线化的语义域」闸，再谈落列。无闸落列=
  把病灶 canon 化。
- 绝对兜底闸的正确位置=**所有自适应机制之前**：凡能被基线/
  带宽/噪声估计覆盖的阈值都不是绝对闸；闸必须先于一切
  「值→阈」的换算链。
- 存量数据污染要按「读时归一」修，不只修写入路径——已落库
  的坏值不会自己变好，band_eff 钳制让污染值每拍被上限归一，
  零迁移零人工。
- 边界验收要证「闸优先于带内判」：diff=cat 阈=band_eff 等值
  本属带内（diff≤band_eff 不杀），绝对闸 ge=true 口径照杀——
  这才是「不被 band_eff 覆盖」的可证形态。

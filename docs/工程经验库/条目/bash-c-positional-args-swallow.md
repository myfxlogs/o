---
schema_version: 2
id: bash-c-positional-args-swallow
kind: pitfall
risk: high
status: verified
keywords: [bash -c, $0, 位置参, 吞参, breakglass, git_push, refspec, 授权语义]
scope: [scripts/*.sh bash -c 调用面]
mech: [名册盲]
immune_layer: [机制防呆]
summary: bash -c 的串后参数序=首参是$0次参才是$1——「bash -c CMD arg1 arg2」形 arg1/arg2 被吞成 $0/$1 不进 argv，内层命令实收零参走缺省值；急诊直推实证=推 HEAD 非授权 sha（门放行靶与实推对象脱钩）；外传参正解=命令串尾挂 "$@" 且 _ 占 $0 位
first_seen: 2026-12-09
last_verified: 2026-12-09
skills: []
evidence_refs:
  - type: ticket
    ref: O-83535
  - type: doc
    ref: scripts/breakglass_push.sh sha 径推送行
---

## 事实/症状

`bash -c "$PUSH" origin "$sha:master"`——本意给 git_push.sh 传
remote+refspec，实际 bash -c 把 `origin` 吞成 $0、`sha:master` 吞成
$1，git_push.sh 实收**零参**走缺省 `origin HEAD:master`：急诊授权
推 sha:X 却推 HEAD——若 HEAD≠X 推错对象；桩测只断言「gitpush」
前缀在案零参断言盲区放行。

## 根因

bash -c 用法 `bash -c command_string [name [args]]`：串后第一参=
命令名（$0），其后才是位置参（$1…）——直觉以为的 argv 直通全错位。
凡「bash -c CMD arg」形都是吞参温床。

## 纪律

1. 外传参一律走位置参重展开：`bash -c "$CMD \"\$@\"" _ arg1 arg2`
   ——$@ 在串内展开为 $1.. 串成真 argv，_ 占 $0 位。
2. 或干脆串内嵌参：`bash -c "$CMD arg1 arg2"`（landpipe/land_queue
   现行形——参在串内无吞参面，但注意串内变量须提前展开/转义）。
3. 桩测断言到「实收参值」不只断言「命令被唤起」——前缀 grep 是
   吞参盲区标准配套。

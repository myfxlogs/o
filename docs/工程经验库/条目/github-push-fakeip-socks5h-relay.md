---
schema_version: 2
id: github-push-fakeip-socks5h-relay
kind: pitfall
risk: medium
status: verified
keywords: [github push 失败, gnutls_handshake, SSL_ERROR_SYSCALL, fake-ip 198.18, mihomo, socks5h, ssh -D, http.proxy, 推送断流]
scope: [施工席/外席工位 git push origin 径, 本机网络环境]
summary: 本机 mihomo fake-IP DNS 把 github.com 解到 198.18.x.x 段——代理上游断时 git push/curl 全 TLS 重置（gnutls_handshake/SSL_ERROR_SYSCALL）；正解=复用既有 ssh -D SOCKS5 隧道（127.0.0.1:1081 经 SG）+ git http.proxy=socks5h://（h=远端解析——socks5 本地解析会吃 fake-IP 必败）。
first_seen: 2026-11-29
last_verified: 2026-11-29
evidence_refs:
  - type: ops
    source: unit=o-worker-1795916152 场——check_all 绿后 push 三连败 TLS 重置，socks5h 经 1081 一推即通（支 fix/45759-premise-roster 落地）
  - type: code
    source: 本机 /etc/hosts 无 github 条目；getent hosts github.com=198.18.0.13（mihomo fake-IP 段）；ss -tlnp 见 ssh -D 127.0.0.1:1081→root@192.229.85.35
---

# github 推送断流——fake-IP 截断下走既有 SOCKS5 隧道（socks5h 必带 h）

- **坑**：施工席工位 push origin 瞬时全灭——`gnutls_handshake() failed:
  The TLS connection was non-properly terminated`，curl 同病
  `SSL_ERROR_SYSCALL`。根因=本机 mihomo（clash 系）fake-IP DNS：
  `getent hosts github.com`→`198.18.0.13`（198.18.0.0/15 基准保留段
  专作 fake-IP），TCP 通到本地代理后上游断=TLS 重置。ICMP ping 反而
  通（0.05ms=本地应答）——**ping 通≠HTTPS 通**，别被误导重试裸 push。
- **律**：断流期正解=**复用既有 SSH 动态转发**（本机常驻
  `ssh -N -D 127.0.0.1:1081 root@192.229.85.35`——SG 出口 github
  实测 200）：
  `git -c http.proxy=socks5h://127.0.0.1:1081 push origin <支>`。
  **socks5h 的 h 不可省**——`socks5://` 让 git 本地解析 github.com
  吃到 fake-IP 198.18.x.x 再喂代理=照样败；h=主机名交给代理端
  （SG）解析。验证先行：`curl --socks5-hostname 127.0.0.1:1081
  https://github.com` 200 再推。1080 口是另一条转发勿混。
- **防点**：①push 败先 `getent hosts github.com` 看是否 198.18 段
  再判网络死活——fake-IP 在=代理层病非远端病；②socks5h 写进
  `-c http.proxy=` 单次注入不改全局 gitconfig（会话级件不留痕）；
  ③gh/git-credential 本地取凭据不走网，代理只罩 git-remote-https
  数据面即可；④长期断流归环境监护件，施工席不修代理只绕行。

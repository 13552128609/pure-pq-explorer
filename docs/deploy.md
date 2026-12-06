# 部署（第二期：多机）

```
用户 ─▶ Cloudflare（Managed Challenge / Bot Fight / WAF / CDN）─▶ nginx ─▶ 机器 A / B / C
                                                                     每台：pqnode(archive) + pqexplorer + SQLite
```

每台机器完全一样、互不通信：pqexplorer 只从本机节点建索引，写本机 SQLite。扩容就加机器，新机器从创世块开始自己建完整索引（证书签名者来自区块头的 `parentSigners`，历史块也完整）。

## 每台机器

1. 运行归档节点：`pqnode --mode archive --http 127.0.0.1:8545 ...`（RPC 只监听本机）。节点需包含 `pq_getValidators(epoch)`（pure-pq-chain 2026-12-06 之后的版本），否则历史 epoch 的验证者编号无法对应到地址，浏览器会告警并只记录当前 epoch。
2. 安装 `pqexplorer`（`make` 构建，前端已嵌入）和 [deploy/pqexplorer.service](../deploy/pqexplorer.service)。
3. 密钥文件（权限 600，属主 pqexplorer）：
   - `/etc/pqexplorer/turnstile-secret`：Cloudflare Turnstile 的 secret key。
   - `/etc/pqexplorer/session-key`：会话 cookie 的签名密钥，**所有机器用同一个**（例如 `openssl rand -hex 32` 生成一次后分发），这样用户被分到哪台都能通过校验。

## nginx

[deploy/nginx.conf](../deploy/nginx.conf)：

- `hash $http_cf_connecting_ip consistent`：按真实用户 IP 固定到同一台机器，连续翻页看到同一个索引高度。
- 被动健康检查：`max_fails` / `fail_timeout`；`/api/*` 上 `proxy_next_upstream ... http_503`，某台索引落后（`/api/health` 503）时请求自动转到下一台。
- `limit_req` 按 `CF-Connecting-IP` 限流。
- 只放行 Cloudflare 的 IP 段（或用 Cloudflare Tunnel，源站不开公网端口），并配置 `set_real_ip_from`。

## Cloudflare

- **页面层**：WAF 规则对站点开 Managed Challenge，打开 Bot Fight Mode（不需要代码）。
- **API 层**：Turnstile。`pqexplorer` 带 `--turnstile-sitekey` 和 `--turnstile-secret-file` 启动后：
  1. 前端从 `GET /api/config` 得知需要验证，渲染 Turnstile 组件；
  2. 用户通过后，前端 `POST /api/session {token}`；后端把 token 和用户 IP 发给 Cloudflare `siteverify`（不发送任何链上数据）；
  3. 成功则签发 HttpOnly 会话 cookie（默认 30 分钟，`--session-ttl`），之后 API 只校验 cookie；
  4. 没有有效 cookie 的 `/api/*` 请求返回 `401 {"challenge":true}`。`/api/health`、`/api/config`、`/api/session` 不需要 cookie。
- **缓存**：已确认的区块、交易和已结算 epoch 返回 `immutable`，可在 Cloudflare 边缘缓存。注意边缘缓存命中时不会经过源站的 cookie 校验——这些数据本身公开，闸门的目的是保护源站不被刷，边缘缓存同样起到这个作用。如果要求每个 API 请求都必须过验证，在 Cloudflare 缓存规则里对 `/api/*` 关闭缓存。

## 合约验证

- 运行时需要 Node.js 和 `verifier/node_modules`（`make verifier`）。`--solc-cmd` 默认 `node verifier/compile.mjs`（相对工作目录），systemd 下建议写绝对路径。
- 验证结果存为 `--verified-dir` 下的 JSON 文件。用户的验证请求只到达其中一台机器，所以该目录要放在共享存储上，或用定时 rsync 同步到其他机器。
- 编译限制为同时 1 个、超时 2 分钟；`POST /api/contracts/*/verify` 在开启 Turnstile 时同样需要会话。

## 一致性

- 每个 API 响应带 `X-Indexed-Height`；请求的区块 / 交易在本机还没索引到时返回 `404 {"syncing":true}`，前端显示“同步中”并重试。
- `/api/health`：本机索引高度与节点高度之差超过 `--max-lag`（默认 10）返回 503。

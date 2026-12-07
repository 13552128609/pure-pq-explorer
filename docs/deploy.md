# 浏览器部署文档

本文说明怎样部署 PQ-Chain 区块浏览器 `pqexplorer`：需要准备什么、怎样配置、怎样启动和检查，以及日常运维和排错。先按第 1–6 节在一台机器上跑通，需要对外服务时再看第 7–9 节（人机验证、合约验证、多机部署）。

## 1. 架构

```
单机：  浏览器用户 ─▶ pqexplorer（:8080，API + 网页）─▶ pqnode 归档节点（127.0.0.1:8545）─▶ PQ-Chain 网络
                          │
                          └─ SQLite 索引（explorer.db）+ 已验证合约目录

多机：  用户 ─▶ Cloudflare ─▶ nginx ─▶ 机器 A / B / C（每台都是上面这一套，互不通信）
```

- `pqexplorer` 是一个二进制文件，里面同时包含索引程序、REST API 和网页前端。
- 它只从**本机的归档节点**读数据，写到本机的 SQLite 文件里。节点的 RPC 只监听 127.0.0.1，不对外开放。
- 链是 BFT 即时确认的，没有分叉回滚，索引只追加。浏览器重启后从已索引的高度继续。

## 2. 环境要求

| 项目 | 要求 |
| --- | --- |
| 操作系统 | Linux x86_64（文档以 systemd 发行版为例） |
| 构建 | Go 1.25.5、Node.js ≥ 18、make；npm 默认使用 npmmirror 镜像（`web/.npmrc`、`verifier/.npmrc`），Go 默认使用 goproxy.cn（Makefile） |
| 运行 | 只有 `pqexplorer` 一个二进制文件；开启合约验证时还需要 Node.js ≥ 18 和 `verifier/` 目录 |
| 节点 | 同一台机器上的 `pqnode`，**归档模式**，版本需支持 `pq_getValidators(epoch)`（pure-pq-chain 提交 bc04ebe 之后） |
| 端口 | 浏览器 8080（对 nginx 或内网开放）；节点 RPC 8545（只监听本机）；节点 P2P 30333（需要能连到链的种子节点） |
| 磁盘 | 节点数据加上索引数据库。索引数据库的大小大致与交易数成正比，空块很少占空间。建议使用 SSD |

## 3. 构建

在构建机上（可以和运行机是同一台）：

```bash
git clone <pure-pq-explorer 仓库地址> && cd pure-pq-explorer
make            # 构建网页（web/dist）、安装验证器依赖（verifier/node_modules）、编译 bin/pqexplorer
make test       # 可选：单元测试
```

产物：

| 文件 | 用途 |
| --- | --- |
| `bin/pqexplorer` | 浏览器主程序，网页已经嵌入 |
| `verifier/`（含 `node_modules`） | 合约验证用的 solc 0.8.28 编译脚本；不开合约验证时不需要 |

节点二进制在链仓库里构建：`cd pure-pq-chain && go build -o bin/ ./cmd/pqnode`。

## 4. 安装

以下命令在运行机上以 root 执行。目录约定：

| 路径 | 内容 | 属主 |
| --- | --- | --- |
| `/usr/local/bin/pqexplorer`、`/usr/local/bin/pqnode` | 二进制 | root |
| `/opt/pqexplorer/verifier/` | 合约验证脚本 | root |
| `/etc/pqnode/genesis.json` | 链的创世文件 | root |
| `/etc/pqexplorer/` | 密钥文件（人机验证用） | pqexplorer，权限 600 |
| `/var/lib/pqnode/` | 节点数据 | pqnode |
| `/var/lib/pqexplorer/` | 索引数据库 `explorer.db`、已验证合约 `verified/` | pqexplorer |

```bash
useradd --system --home /var/lib/pqnode --shell /usr/sbin/nologin pqnode
useradd --system --home /var/lib/pqexplorer --shell /usr/sbin/nologin pqexplorer
install -d -o pqnode -g pqnode /var/lib/pqnode
install -d -o pqexplorer -g pqexplorer /var/lib/pqexplorer
install -d /etc/pqnode /opt/pqexplorer
install -d -m 700 -o pqexplorer -g pqexplorer /etc/pqexplorer

install -m 755 bin/pqexplorer /usr/local/bin/
install -m 755 ../pure-pq-chain/bin/pqnode /usr/local/bin/
cp -r verifier /opt/pqexplorer/          # 包含 node_modules
install -m 644 genesis.json /etc/pqnode/ # 从链的运营方获取，所有节点必须是同一个文件

install -m 644 deploy/pqnode.service deploy/pqexplorer.service /etc/systemd/system/
```

## 5. 配置归档节点

浏览器需要链上的每一个块，所以节点必须用归档模式（`--mode archive`，这是默认值）。裁剪模式的节点删掉了旧块，浏览器索引到缺失的块时会停下并报错。

浏览器机器上的节点不出块，不需要验证者密钥和 PSK：它通过公开 P2P 链接（`host:port` 形式的 peer）从种子节点同步。

编辑 [deploy/pqnode.service](../deploy/pqnode.service)：

| 参数 | 设置 |
| --- | --- |
| `--genesis` | 链的创世文件 |
| `--datadir` | 节点数据目录 |
| `--mode archive` | 保留全部历史，不要改 |
| `--http 127.0.0.1:8545` | RPC 只监听本机，**不要**改成 0.0.0.0 |
| `--p2p 0.0.0.0:30333` | P2P 监听地址 |
| `--peers` | 种子节点列表，逗号分隔，写成 `host:port`。由链的运营方提供 |

启动并确认节点在同步：

```bash
systemctl daemon-reload
systemctl enable --now pqnode
journalctl -u pqnode -f            # 能看到 "chain loaded"、连接 peer、导入区块的日志
curl -s -X POST -H 'content-type: application/json' \
  --data '{"jsonrpc":"2.0","id":1,"method":"eth_blockNumber","params":[]}' http://127.0.0.1:8545
```

`eth_blockNumber` 的返回值应该不断增长，最后追上链的高度。同时确认节点支持按 epoch 查询验证者，下面的命令应返回验证者列表，而不是 "too many arguments"：

```bash
curl -s -X POST -H 'content-type: application/json' \
  --data '{"jsonrpc":"2.0","id":1,"method":"pq_getValidators","params":["0x0"]}' http://127.0.0.1:8545
```

浏览器可以在节点同步完成之前就启动，节点同步到哪里，浏览器就索引到哪里。

## 6. 配置并启动浏览器

### 6.1 参数

`pqexplorer` 没有配置文件，所有配置都通过命令行参数传入。

**基本参数**

| 参数 | 默认 | 说明 |
| --- | --- | --- |
| `--rpc` | `http://127.0.0.1:8545` | 本机归档节点的 JSON-RPC 地址 |
| `--db` | `explorer.db` | SQLite 数据库文件。运行时旁边会生成 `-wal`、`-shm` 文件，三者属于同一个数据库 |
| `--http` | `127.0.0.1:8080` | API 和网页的监听地址。单机直接对外时可以设为 `0.0.0.0:8080`；前面有 nginx 时，设为 nginx 能访问到的地址 |
| `--poll` | `1s` | 向节点查询新区块的间隔。出块间隔是 5 秒时，1 秒足够 |
| `--max-lag` | `10` | 索引落后节点超过这么多块时，`/api/health` 返回 503 |
| `--no-index` | `false` | 只提供服务、不建索引。一般不需要 |
| `--log-level` | `info` | `debug` / `info` / `warn` / `error`，日志输出到标准错误 |

**合约验证**（见第 8 节）

| 参数 | 默认 | 说明 |
| --- | --- | --- |
| `--solc-cmd` | `node verifier/compile.mjs` | 编译命令，按空格拆分，所以路径里不能有空格。默认值是相对**当前目录**的路径，部署时请写绝对路径。设为空字符串（`--solc-cmd ""`）关闭合约验证 |
| `--verified-dir` | `<db>.verified` | 已验证合约的保存目录，每个地址一个 JSON 文件 |

**人机验证**（见第 7 节；以下三个参数都提供时才开启）

| 参数 | 默认 | 说明 |
| --- | --- | --- |
| `--turnstile-sitekey` | 空 | Cloudflare Turnstile 的 site key（公开值，会发给网页） |
| `--turnstile-secret-file` | 空 | 保存 Turnstile secret key 的文件 |
| `--session-key-file` | 空 | 保存会话 cookie 签名密钥的文件，至少 16 字节；多机时所有机器用同一个 |
| `--session-ttl` | `30m` | 用户通过验证后会话的有效期 |
| `--turnstile-verify-url` | Cloudflare 官方地址 | 仅测试时修改 |

### 6.2 先在前台试运行

第一次部署时，建议先在前台跑一次，确认能连上节点：

```bash
sudo -u pqexplorer /usr/local/bin/pqexplorer \
  --rpc http://127.0.0.1:8545 \
  --db /var/lib/pqexplorer/explorer.db \
  --http 127.0.0.1:8080 \
  --solc-cmd "node /opt/pqexplorer/verifier/compile.mjs" \
  --verified-dir /var/lib/pqexplorer/verified
```

正常时日志里会出现 `explorer listening`，之后就开始索引；没有报错就说明能正常工作。在另一个终端检查：

```bash
curl -s http://127.0.0.1:8080/api/health
# {"indexedHeight":1234,"lag":0,"nodeHeight":1234,"ok":true}
```

确认无误后按 Ctrl+C 停止（会正常关闭），再改用 systemd 运行。

### 6.3 用 systemd 运行

编辑 [deploy/pqexplorer.service](../deploy/pqexplorer.service)：

- 暂时不开人机验证时，删掉 `--turnstile-sitekey`、`--turnstile-secret-file`、`--session-key-file` 三行。
- 不开合约验证时，把 `--solc-cmd` 那一行改成 `--solc-cmd ""`。
- 按需修改 `--http`。

```bash
systemctl daemon-reload
systemctl enable --now pqexplorer
systemctl status pqexplorer
journalctl -u pqexplorer -f
```

`pqexplorer.service` 依赖 `pqnode.service`，开机时会先启动节点。

### 6.4 首次同步

- **首次启动**：浏览器把节点的创世块哈希记进数据库，然后从第 0 块开始逐块索引。每个块在一个事务里写入，所以随时停止都不会留下写了一半的块。
- **同步期间**：网页可以正常访问。还没索引到的块和交易，页面显示"同步中"并自动重试。`/api/health` 在落后超过 `--max-lag` 块时返回 503，所以多机部署时，还在同步的机器不会接到 `/api/*` 请求。
- **查看进度**：看 `/api/health` 里的 `indexedHeight` 和 `nodeHeight`，或者看每个 API 响应头里的 `X-Indexed-Height`。

### 6.5 启动后检查

| 检查 | 方法 | 预期 |
| --- | --- | --- |
| 健康 | `curl -s 127.0.0.1:8080/api/health` | `"ok":true`，`lag` 很小 |
| 统计 | `curl -s 127.0.0.1:8080/api/stats` | 有高度、平均出块间隔、验证者集合 |
| 网页 | 浏览器打开 `http://<地址>:8080/` | 首页显示最新区块；能搜索块号、交易哈希、地址 |
| 验证者 | 打开"验证者"页 | 有当前验证者；epoch 结束后有结算记录 |
| 合约验证 | `curl -s -X POST 127.0.0.1:8080/api/contracts/0x0000000000000000000000000000000000000001/verify -d '{"sources":{"a.sol":"contract A{}"},"contract":"A"}'` | 返回 `no contract code at this address`（说明验证功能已开启）；返回 501 说明合约验证被关闭了 |
| 日志 | `journalctl -u pqexplorer --since -10min` | 没有持续出现的 `WARN` 或 `ERROR` |

## 7. 人机验证（Cloudflare Turnstile）

对外公开的站点建议开启，用来防止 API 被脚本刷。开启后的流程：

1. 网页先请求 `GET /api/config`，得知需要验证，于是显示 Turnstile 组件。
2. 用户通过后，网页调用 `POST /api/session` 提交 token。浏览器把 token 和用户 IP 发给 Cloudflare 的 siteverify 接口（不发送任何链上数据），验证通过后签发会话 cookie `pqx_session`（HttpOnly，默认有效 30 分钟）。
3. 之后的 API 请求只检查这个 cookie。没有有效 cookie 的 `/api/*` 请求返回 `401 {"challenge":true}`，网页会重新显示验证。
4. `/api/health`、`/api/config`、`/api/session` 和网页本身不需要 cookie。

配置步骤：

1. 在 Cloudflare 控制台创建 Turnstile 组件，域名填浏览器的域名，得到 site key 和 secret key。
2. 在每台机器上写入密钥文件：

   ```bash
   printf '%s' '<secret key>' > /etc/pqexplorer/turnstile-secret
   openssl rand -hex 32 > /etc/pqexplorer/session-key     # 只在一台机器上生成，再复制到其他机器
   chown pqexplorer:pqexplorer /etc/pqexplorer/*; chmod 600 /etc/pqexplorer/*
   ```

3. 在 `pqexplorer.service` 里填上 `--turnstile-sitekey`，然后执行 `systemctl restart pqexplorer`。日志里出现 `turnstile gate enabled` 表示已经开启。

注意：

- 三个参数缺一个，或者 session key 少于 16 字节，浏览器会报错并拒绝启动，不会在没有验证的情况下悄悄运行。
- 浏览器从 `CF-Connecting-IP` 请求头读取用户 IP，所以源站只能让 Cloudflare 访问（见第 9 节），否则这个请求头可以被伪造。
- 请求经过 HTTPS（`X-Forwarded-Proto: https` 或 Cloudflare 的 `CF-Visitor` 头）时，cookie 带 Secure 标记。
- 更换 session key 后，所有用户需要重新验证一次。

## 8. 合约验证

用户在合约页提交 Solidity 源码和编译设置。浏览器用 solc 0.8.28 编译，再和链上代码逐字节比对，一致才保存。

- **运行要求**：需要 Node.js ≥ 18 和 `/opt/pqexplorer/verifier`（含 `node_modules`）。`--solc-cmd` 写绝对路径，例如 `"node /opt/pqexplorer/verifier/compile.mjs"`。如果 `node` 不在 systemd 的 PATH 里，也要写成绝对路径。
- **资源**：同一时间只编译一个合约，单次超时 2 分钟，编译时会占用一个 CPU 核。
- **保存**：结果保存在 `--verified-dir`，每个地址一个 JSON 文件，不在数据库里。删除或重建数据库不影响已验证的合约。
- **多机**：验证请求只会到达其中一台机器。`--verified-dir` 要放在共享存储（如 NFS）上，或者定时同步到其他机器，例如在提交验证的机器上执行：

  ```bash
  rsync -a /var/lib/pqexplorer/verified/ other-host:/var/lib/pqexplorer/verified/
  ```

  文件按地址命名，写入是原子的，多台机器互相同步不会冲突。
- **合约写入**：由用户浏览器里的 PQ 钱包扩展签名，服务端不需要任何配置，也不接触私钥。

## 9. 多机部署（nginx + Cloudflare）

每台机器按第 4–6 节部署一套完整的节点和浏览器，机器之间不通信。扩容时直接加机器：新机器从创世块开始自己建索引，`/api/health` 恢复 200 之后再加入 nginx。

### nginx

参考 [deploy/nginx.conf](../deploy/nginx.conf)，在 `upstream` 中列出各台机器的 `IP:8080`：

- `hash $http_cf_connecting_ip consistent`：同一个用户固定访问同一台机器，连续翻页时看到的索引高度一致。
- `max_fails` / `fail_timeout`：被动健康检查，连不上的机器会被暂时跳过。
- `/api/` 配置了 `proxy_next_upstream ... http_503`：某台机器的索引落后时（health 返回 503），请求会转到下一台。
- `limit_req`：按用户真实 IP 限流（默认每秒 20 个请求，突发 40 个）。
- 只允许 Cloudflare 的 IP 段访问源站（防火墙，或用 Cloudflare Tunnel 不开公网端口），并按 https://www.cloudflare.com/ips/ 填写 `set_real_ip_from`。

### Cloudflare

- **页面层**：用 WAF 规则对站点开启 Managed Challenge，再打开 Bot Fight Mode。这两项不需要改代码。
- **API 层**：Turnstile，见第 7 节。
- **缓存**：已确认的区块、交易和已结算的 epoch 返回 `Cache-Control: public, max-age=31536000, immutable`，可以在 Cloudflare 边缘缓存。边缘缓存命中时请求不会到达源站，也就不检查 cookie。这些数据本来就是公开的，人机验证的目的是保护源站不被刷，边缘缓存同样能起到这个作用。如果要求每个 API 请求都必须经过验证，在 Cloudflare 的缓存规则里对 `/api/*` 关闭缓存。

## 10. 运维

### 日志

```bash
journalctl -u pqexplorer -f                 # 实时查看
journalctl -u pqexplorer -p warning --since today
```

需要更详细的日志时，临时加 `--log-level debug`，然后重启服务。

### 监控

- 定期请求 `/api/health`：返回 503 或连接失败时告警。返回内容里的 `lag` 是索引落后节点的块数。
- 同时监控节点高度是否在增长。如果节点本身停在某个高度（比如断网），浏览器的 `lag` 是 0，但数据已经不是最新的。
- 磁盘空间：`/var/lib/pqnode` 和 `/var/lib/pqexplorer`。

### 备份

索引数据库可以从节点完整重建，备份它只是为了节省重建时间。备份时不要直接复制正在运行的数据库文件，用 SQLite 的在线备份（需要 `sqlite3` 命令行工具，Debian/Ubuntu 上的包名是 `sqlite3`）：

```bash
sqlite3 /var/lib/pqexplorer/explorer.db ".backup /backup/explorer-$(date +%F).db"
```

或者先 `systemctl stop pqexplorer`，再复制 `explorer.db`（停止后 `-wal` 的内容已经合并回主文件）。

**需要备份的**：`--verified-dir`（用户提交的合约源码无法从链上恢复）和 `/etc/pqexplorer/` 下的密钥文件。

### 升级

```bash
make                                        # 构建新版本
install -m 755 bin/pqexplorer /usr/local/bin/
cp -r verifier /opt/pqexplorer/
systemctl restart pqexplorer
```

数据库表结构在启动时自动升级，不需要手动迁移，比如旧数据库会在第一次启动时自动补算统计图表的数据。多机部署时逐台升级：先从 nginx 里摘掉一台，升级完、health 正常后再放回去。

### 重建索引

需要从头建索引时（例如换了一条链，或者数据库文件损坏）：

```bash
systemctl stop pqexplorer
mv /var/lib/pqexplorer/explorer.db{,.old}; rm -f /var/lib/pqexplorer/explorer.db-{wal,shm}
systemctl start pqexplorer
```

`verified/` 目录不受影响。数据库记录了创世块哈希，接到另一条链的节点时浏览器会拒绝启动，不会把两条链的数据混在一起。

## 11. 常见问题

| 现象 | 原因 | 处理 |
| --- | --- | --- |
| 启动后立即退出：`read genesis from node: ... connection refused` | 节点没启动或 `--rpc` 地址不对 | 检查 `systemctl status pqnode` 和 `--rpc`。systemd 会每 3 秒自动重试 |
| 退出：`database was built for genesis ... but the node's genesis is ...` | 数据库属于另一条链，或者节点换了创世文件 | 确认节点连的链是对的；确实换了链就按"重建索引"处理 |
| 日志反复出现 `indexing paused` ... `the explorer needs an archive node` | 节点是裁剪模式，缺少历史块 | 节点改用 `--mode archive` 并重新同步 |
| 日志出现 `indexing paused`（其他原因） | 节点暂时不可用 | 节点恢复后自动继续，不需要处理 |
| 警告 `node does not support pq_getValidators(epoch)` | 节点版本太旧 | 升级 pqnode；升级前历史区块的签名者只显示编号，没有对应的地址 |
| 警告 `cannot read epoch length` | 节点不支持 `pq_getValidators` | 同上；验证者和奖励页面不可用 |
| `/api/health` 一直返回 503，`lag` 很大 | 首次同步还没完成，或者机器性能跟不上出块 | 首次同步等它追上即可；如果 `lag` 一直在增大，检查磁盘和 CPU |
| 页面一直显示"同步中" | 节点有这个块或交易，但浏览器还没索引到 | 看 `/api/health`；如果索引高度不动，查日志 |
| 启动报错 `turnstile gate needs --turnstile-sitekey, ...` | 人机验证的三个参数不全，或者 session key 少于 16 字节 | 补全参数或密钥文件；不需要人机验证就把三个参数都去掉 |
| 用户反复被要求验证 | 多台机器的 session key 不一致，或者 cookie 被拦截 | 所有机器使用同一个 session key 文件 |
| `turnstile verify failed` | 连不上 Cloudflare，或者 secret key 不对 | 检查服务器的出网连接和 secret 文件 |
| 合约验证返回 `compiler failed` | `--solc-cmd` 路径不对，没有 Node.js，或者缺少 `node_modules` | 手动运行 `echo '{}' \| node /opt/pqexplorer/verifier/compile.mjs`，应该输出 `{"ok":false,"error":"no sources"}` |
| 合约验证返回 501 | 合约验证被关闭了（`--solc-cmd ""`） | 配置 `--solc-cmd` |
| 日志警告 `web UI not built; serving the API only`，打开网页是 404 | 构建时没有先构建前端 | 用 `make`（而不是只用 `go build`）重新构建 |

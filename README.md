# PQ-Chain 区块浏览器

PQ-Chain（纯抗量子链，代码在 [pure-pq-chain](https://github.com/13552128609/pure-pq-chain)）的区块浏览器：indexer + SQLite + REST API + React 前端，打包成单个二进制 `pqexplorer`。

- 设计方案：[docs/explorer-design.md](docs/explorer-design.md)
- 状态：**三期全部完成**（2026-12-06）。
  - 第一期：indexer、区块 / 交易 / 地址页、搜索。
  - 第二期：ERC-20（代币、转账、持有人）、验证者页（每个 epoch 的验证者集合、参与率、奖励、保证金、关押、变更与罚没记录）、提交证书与锚点、多机部署（nginx、健康检查、Turnstile 会话）。
  - 第三期：合约源码验证（solc 0.8.28）、合约读写界面（读走浏览器的 eth_call，写由 PQ 钱包扩展 `window.pqchain` 签名）、统计图表。
- 界面语言：中文 / English，页头右侧切换；选择存在浏览器 localStorage，第一次打开按浏览器语言（中文系统显示中文，其它显示英文）。新增文字写成 `L('中文', 'English')`（`web/src/i18n.js`）。
- 白天 / 黑夜模式：默认跟随系统，页头 ☾/☀ 按钮手动切换，选择存在 localStorage（`web/src/theme.js`）。
- 部署：`./install.sh` 一键安装浏览器和归档节点，`./update.sh` 只更新浏览器、保留数据，见下文[一键安装](#一键安装)和 [docs/deploy.md](docs/deploy.md)

## 一键安装

```bash
git clone https://github.com/13552128609/pure-pq-explorer.git
cd pure-pq-explorer
./install.sh
```

脚本逐项询问，直接回车用默认值：

- **安装目录**：默认 `~/pqexplorer`。程序、配置、节点数据、数据库、日志都放在这里，用当前登录用户运行，不创建系统用户，不用 systemd。
- **网络**：`devnet`（chainId 7777）、`testnet`（9999）或 `mainnet`（8888）。每个网络的数据在 `<安装目录>/<网络>/` 下，互不混用；几个网络可以同时运行，默认端口互不冲突。
- **归档节点**：默认在本机一起安装。本仓库旁边没有 `../pure-pq-chain` 时自动从 GitHub 克隆，再编译 pqnode，以 `--network <网络>` 启动。需要提供这个网络的创世文件（chainId 必须和网络一致）和种子节点地址。已有节点就选 `n`，填它的 RPC 地址，脚本会核对 chainId。
- **其他**：浏览器监听地址、Cloudflare Turnstile 人机验证、合约源码验证、开机自启（crontab `@reboot`）。

装好后用这个网络目录下的脚本管理，例如：

```bash
~/pqexplorer/devnet/pqexplorer.sh status     # 节点高度、索引进度
~/pqexplorer/devnet/pqexplorer.sh {start|stop|restart|log|log node}
~/pqexplorer/devnet/pqexplorer.sh restart explorer   # 只重启浏览器，节点不动
```

以后只更新浏览器程序（网页界面和 pqexplorer），数据全部保留，在本仓库目录运行：

```bash
cd pure-pq-explorer
./update.sh            # 默认 ~/pqexplorer，也可以 ./update.sh 目录；-y 不询问
```

它先 `git pull` 本仓库、编译新版，再把这个目录下所有网络正在运行的浏览器换成新版重启；节点不停也不动，数据库、已验证源码、设置和密钥都不碰。旧程序留在 `bin/pqexplorer.old`，新版起不来会自动换回去。

升级节点或改设置：重新运行 `./install.sh`。它会先 `git pull` 本仓库和 `../pure-pq-chain`，上次的回答就是默认值，节点数据、数据库和密钥都保留。`./install.sh -y` 跳过询问，全部用默认值（可以用 `PQX_NETWORK`、`PQX_GENESIS`、`PQX_PEERS` 等环境变量预先指定）。

依赖：Go 1.25、Node.js ≥ 18（含 npm）、make、curl、git。完整说明见 [docs/deploy.md](docs/deploy.md)。

## 构建与运行

下面是手动构建和运行的方式，开发时用；部署用上面的 `install.sh`。


依赖：Go 1.25.5、Node.js ≥ 18（构建前端；合约验证在运行时也需要 Node）。`web/.npmrc`、`verifier/.npmrc` 默认使用 npmmirror 镜像。

```bash
make            # 构建前端（web/dist）、安装验证器依赖（verifier/），编译 bin/pqexplorer（前端嵌入二进制）
./bin/pqexplorer --rpc http://127.0.0.1:8545 --db explorer.db --http 127.0.0.1:8080
```

必须连接**归档节点**（`pqnode --mode archive`，默认就是），裁剪节点删掉的历史区块无法索引。节点需支持 `pq_getValidators(epoch)`（pure-pq-chain 2026-12-06 之后），否则历史 epoch 的验证者编号无法对应到地址。

| 参数 | 默认 | 说明 |
| --- | --- | --- |
| `--rpc` | `http://127.0.0.1:8545` | 本机归档节点的 JSON-RPC |
| `--db` | `explorer.db` | SQLite 文件（WAL 模式） |
| `--http` | `127.0.0.1:8080` | API 与页面的监听地址 |
| `--poll` | `1s` | 轮询新区块的间隔 |
| `--max-lag` | `10` | 索引落后节点超过这么多块时 `/api/health` 返回 503 |
| `--no-index` | `false` | 只提供服务，不跑 indexer |
| `--solc-cmd` | `node verifier/compile.mjs` | 合约验证用的编译命令（相对当前目录）；设为空字符串关闭验证 |
| `--verified-dir` | `<db>.verified` | 已验证合约源码目录（每个地址一个 JSON）；多机部署时共享或同步 |
| `--turnstile-sitekey` | | Cloudflare Turnstile site key |
| `--turnstile-secret-file` | | Turnstile secret 文件；与 site key、session key 一起提供时开启 API 人机验证 |
| `--session-key-file` | | 会话 cookie 签名密钥（≥ 16 字节），所有机器用同一个 |
| `--session-ttl` | `30m` | 会话有效期 |
| `--turnstile-verify-url` | Cloudflare siteverify | 测试时可指向假服务 |

前端开发：`cd web && npm run dev`（Vite，`/api` 代理到 `PQEXPLORER_API`，默认 `http://127.0.0.1:8080`）。

## 目录

| 路径 | 内容 |
| --- | --- |
| `cmd/pqexplorer` | 主程序 |
| `rpc/` | 极简 JSON-RPC 客户端（不依赖 go-ethereum） |
| `chain/` | 链相关常量与解码：epoch 计算、M6 奖励存储槽、验证者变更 / 双签证据 RLP、ERC-20 Transfer 日志、ABI 字符串 |
| `verifier/` | solc-js 0.8.28 编译脚本（合约验证） |
| `install.sh` | 一键安装脚本（浏览器 + 归档节点，按网络分目录） |
| `update.sh` | 只更新浏览器程序，保留数据，节点不动 |
| `deploy/` | 各网络的管理脚本 `pqexplorer.sh`（安装时复制）、nginx 配置、systemd 服务（可选） |
| `indexer/` | 逐块拉取区块和收据，一块一个事务写库；启动时核对创世块哈希 |
| `store/` | SQLite 表结构与查询；游标分页，计数表代替 `COUNT(*)` |
| `api/` | REST API、缓存头、`X-Indexed-Height`、同步中 404、内嵌前端 |
| `web/` | React + Vite 前端，构建产物 `web/dist` 由 `go:embed` 嵌入 |
| `tests/e2e.sh` | 端到端测试；证据在 `tests/evidence/<日期>/` |

## API

| 接口 | 说明 |
| --- | --- |
| `GET /api/health` | 索引高度、节点高度、落后块数；落后超过 `--max-lag` 返回 503 |
| `GET /api/stats` | 高度、总数、最近 100 块平均出块间隔和 TPS、链信息、共识状态、验证者集合 |
| `GET /api/blocks?before=N&limit=20` | 区块列表（新到旧），`next` 为下一页游标 |
| `GET /api/blocks/{号码或哈希}` | 区块、交易、提交证书签名者（来自下一块的 `parentSigners`） |
| `GET /api/txs?before=块-序号&limit=20` | 交易列表 |
| `GET /api/txs/{哈希}` | 交易；输入数据、公钥、日志从节点实时读取 |
| `GET /api/addresses/{地址}` | 余额、nonce、代码大小（实时），交易数、首次出现、创建交易、提议区块数 |
| `GET /api/addresses/{地址}/txs` | 地址的交易列表 |
| `GET /api/search?q=` | 按形状识别：区块号 / 32 字节哈希（先交易后区块）/ 20 字节地址 |
| `GET /api/addresses/{地址}/transfers` | 地址的代币转账 |
| `GET /api/tokens`、`/api/tokens/{地址}` | 代币列表与详情（总供应量实时读取） |
| `GET /api/tokens/{地址}/transfers`、`/holders` | 代币转账、持有人排行 |
| `GET /api/token-transfers` | 全部代币转账 |
| `GET /api/validators`、`/api/validators/{地址}` | 当前验证者与 M6 状态、epoch 结算、变更与罚没；单个验证者的历史 |
| `GET /api/epochs`、`/api/epochs/{n}` | epoch 结算与当期验证者集合 |
| `GET /api/contracts/{地址}` | 已验证合约的源码与 ABI |
| `POST /api/contracts/{地址}/verify` | 提交源码验证：`{sources, contract, optimizer:{enabled,runs}, evmVersion}` |
| `POST /api/contracts/{地址}/call` | 对已验证合约做只读调用：`{data}` |
| `GET /api/charts?unit=hour\|day` | 统计时间序列：交易、区块、出块间隔、新地址、代币转账、gas、数据量 |
| `GET /api/config`、`POST /api/session` | Turnstile 配置与会话（开启人机验证时） |

已提交的区块和交易返回 `Cache-Control: public, max-age=31536000, immutable`；节点上有但还没索引到的返回 `404 {"syncing":true}`（`no-store`），前端显示“同步中”并自动重试。

## 测试

```bash
make test                 # 单元测试：store、交易识别、存储槽与 RLP（对照链代码生成的样本）、会话闸门、字节码比对、图表
./tests/e2e.sh            # 端到端：1 验证者 devnet（epoch 10 块、保证金、增发）+ 转账 + ERC-20 + 双签罚没 + 验证 + 图表
```

`e2e.sh` 把链的 `pqnode` / `pqwallet` / `doublesign` 编译到 `tests/.work/chain-bin`（已存在则复用，`PQ_REBUILD_CHAIN=1` 强制重编），`PQCHAIN` 指定链仓库位置，`PQCHAIN_BIN` 指定二进制目录。证据：[第一期](tests/evidence/2026-12-06-phase1/e2e.log)、[第二期](tests/evidence/2026-12-06-phase2/e2e.log)、[第三期](tests/evidence/2026-12-06-phase3/e2e.log)。

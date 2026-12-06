# PQ-Chain 区块浏览器

PQ-Chain（纯抗量子链，代码在 [pure-pq-chain](../pure-pq-chain)）的区块浏览器：indexer + SQLite + REST API + React 前端，打包成单个二进制 `pqexplorer`。

- 设计方案：[docs/explorer-design.md](docs/explorer-design.md)
- 状态：**第一期完成**（indexer、区块 / 交易 / 地址页、搜索，单机）。第二期（多机部署、ERC-20、验证者页、M6 奖惩数据）未开始。

## 构建与运行

依赖：Go 1.25.5、Node.js ≥ 18（只在构建前端时需要）。`web/.npmrc` 默认使用 npmmirror 镜像。

```bash
make            # 构建前端（web/dist）并编译 bin/pqexplorer（前端嵌入二进制）
./bin/pqexplorer --rpc http://127.0.0.1:8545 --db explorer.db --http 127.0.0.1:8080
```

必须连接**归档节点**（`pqnode --mode archive`，默认就是），裁剪节点删掉的历史区块无法索引。

| 参数 | 默认 | 说明 |
| --- | --- | --- |
| `--rpc` | `http://127.0.0.1:8545` | 本机归档节点的 JSON-RPC |
| `--db` | `explorer.db` | SQLite 文件（WAL 模式） |
| `--http` | `127.0.0.1:8080` | API 与页面的监听地址 |
| `--poll` | `1s` | 轮询新区块的间隔 |
| `--max-lag` | `10` | 索引落后节点超过这么多块时 `/api/health` 返回 503 |
| `--no-index` | `false` | 只提供服务，不跑 indexer |

前端开发：`cd web && npm run dev`（Vite，`/api` 代理到 `PQEXPLORER_API`，默认 `http://127.0.0.1:8080`）。

## 目录

| 路径 | 内容 |
| --- | --- |
| `cmd/pqexplorer` | 主程序 |
| `rpc/` | 极简 JSON-RPC 客户端（不依赖 go-ethereum） |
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

已提交的区块和交易返回 `Cache-Control: public, max-age=31536000, immutable`；节点上有但还没索引到的返回 `404 {"syncing":true}`（`no-store`），前端显示“同步中”并自动重试。

## 测试

```bash
make test                 # 单元测试（store 写入 / 计数 / 游标分页，交易类型识别）
./tests/e2e.sh            # 端到端：1 验证者 devnet + 转账 + ERC-20，65 个检查点
```

`e2e.sh` 默认复用 `../pure-pq-chain/bin` 下已编译的 `pqnode` / `pqwallet`（`PQ_REBUILD_CHAIN=1` 强制重编），可用 `PQCHAIN` 指定链仓库位置。

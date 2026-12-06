# PQ-Chain 区块浏览器设计方案

## 1. 部署架构

```
用户 ─▶ Cloudflare（真人验证 / WAF / CDN 缓存）
          │  只放行经过 Cloudflare 的流量
          ▼
        nginx（负载均衡，按真实 IP 固定到同一台）
     ┌────┴─────┬──────────┐
     ▼          ▼          ▼
   机器 A      机器 B      机器 C      ← 每台机器完全一样，互不通信
   pqnode (--mode archive)
     │ RPC 只监听 127.0.0.1
   pqexplorer = indexer + SQLite + REST API + React 静态文件
```

- **数据不离开机器**：每台机器的 pqexplorer 只从本机的 pqnode 建索引，写入本机的 SQLite。机器之间不复制数据，也不共享数据库。
- **SQLite 不能多机共享的问题就此消失**：每台机器自己建一份完整索引，要扩容就加机器。
- 每台机器是一个单二进制程序 `pqexplorer`，React 打包产物用 `go:embed` 嵌在里面。
- 代码放在独立仓库 `pure-pq-explorer`（与链代码 `pure-pq-chain` 分开）。浏览器只读 JSON-RPC，所以自带一个极简 RPC 客户端，不依赖链仓库和 go-ethereum。
- 必须连接归档节点，因为裁剪节点会删除历史区块体和收据。
- BFT 出块即最终确定，不需要处理回滚（reorg），indexer 只要顺序追加。

## 2. 技术栈

| 层 | 选型 |
|---|---|
| 前端 | React + Vite + React Router + Recharts，构建产物 `go:embed` |
| API | Go `net/http`，JSON |
| 存储 | SQLite（WAL 模式），通过 `store.Store` 接口访问，以后可换 PostgreSQL |
| 索引 | Go，逐块拉取本机 RPC，每个区块一个事务 |
| 入口 | Cloudflare（Turnstile + WAF + CDN）→ nginx |

### SQLite 容量

- 只有 indexer 一个进程写库，正好符合 SQLite 单写者的模型；WAL 模式下读写互不阻塞。
- 按每秒 1 块估算，区块表每年约 3150 万行，加上索引约 10 GB。
- 签名和公钥不存进库（128s 签名约 7.8 KB），详情页需要时从本机节点实时读取。
- 大表不做 `COUNT(*)` 和 OFFSET 深分页：另建计数表，分页改用游标（`WHERE number < ? LIMIT 20`）。
- 单机数据库超过约 100 GB，或持续每秒几百笔以上交易时，考虑迁移到 PostgreSQL。

## 3. 索引

indexer 用 `eth_getBlockByNumber(full)`、`eth_getTransactionReceipt`、`eth_getLogs`（ERC-20 Transfer）、`pq_getCommitCert`、`pq_getValidators` 拉数据，写入下面这些表：

| 表 | 主要字段 |
|---|---|
| blocks | number, hash, proposer, time, txCount, gasUsed, parentSigners |
| txs | hash, block, from, to, value, nonce, status, gasUsed, sigAlg, kind（普通 / 合约创建 / valset 系统交易） |
| addresses | addr, firstSeen, txCount, isContract |
| token_transfers | tx, token, from, to, amount |
| tokens | addr, name, symbol, decimals, supply |
| validator_events | epoch, 加入 / 退出, 奖励, 罚没 (M6) |
| counters | 各表总数等汇总值 |

## 4. 页面

1. **首页**：最新区块和交易、当前高度、出块间隔、TPS、共识状态（`pq_consensusStatus`）
2. **区块**：头部信息、交易列表、提交证书（几个签名者、哪些验证者签了）
3. **交易**：基本信息、logs、回滚原因；PQ 字段：签名算法（128s/128f）、签名和公钥大小、3000 gas 验签附加费
4. **地址**：余额、nonce、交易列表、代币持仓；合约地址额外显示代码
5. **验证者**：当前验证者集合、在线和参与率、保证金、奖励和罚没记录、valset 变更历史（发往 `0x…fa01` 的系统交易）
6. **代币**：ERC-20 列表和详情、持有人、转账记录

顶部放一个搜索框，按长度判断输入类型：区块号、32 字节哈希（区块或交易）、20 字节地址。

## 5. 这条链特有的注意点

- **提交证书的签名者从下一个区块头读取**。节点只永久保留锚点块（每 128 块和 epoch 末块）和最新块的完整证书，但 M6 之后每个区块头都有 `parentSigners` 位图，永久记录谁签了父块的证书。所以浏览器不必抢在证书被裁剪前抓取，新机器也能显示全部历史区块的签名者；只有最新一块（还没有下一块）向节点实时查询证书。
- **提议者签名已被丢弃**，区块页只显示提议者地址，不显示它的 seal。
- 调用 ecrecover（`0x01`）的合约在这条链上会得到 `address(0)`，合约页可以对此给出提示。
- SLH-DSA 验签预编译（`0x…0901`）的调用单独标出来，方便看到链上验签的使用情况。

## 5.1 M6 奖惩数据怎么来

- **验证者集合**：每个 epoch 第一次遇到时调用 `pq_getValidators(epoch)`（链 2026-12-06 新增的可选参数）记录下来，用于把证书签名者编号映射到地址。区块 h 的证书对应 epoch `(h−1)/L` 的集合。
- **结算**：在每个 epoch 的最后一块（h % L == 0），用 `eth_getStorageAt(…, h)` 读取该块之后的状态：`lastReward`、`participation(e)`、`blocks(e)`、`bond`、`jailedUntil`、`inactiveEpoch`、`burnedTotal`。存储槽为 `keccak256(tag ‖ 参数)`，与链的 `core/rewards.go` 一致（单元测试对照链代码生成的样本）。节点每块都提交状态，所以历史块的状态可读。
- **变更与罚没**：解码发往 `0x…fa01`（验证者变更）和 `0x…fa05`（双签证据）且执行成功的系统交易。

## 6. 多机一致性

各台机器的索引高度可能差一两个块，用户连续两次请求落到不同机器上，可能看到对不上的数据。处理分三层：

- **nginx 固定会话**：`hash $http_cf_connecting_ip consistent;`，按真实用户 IP 分流，同一个用户基本固定在同一台机器上。
- **API 返回索引高度**：每个响应带 `X-Indexed-Height`。请求的区块或交易还没索引到时返回 `404 + syncing`，前端显示"同步中"并自动重试，不显示"不存在"。
- **健康检查**：`/api/health` 返回本机索引高度与节点高度的差值。落后超过阈值（默认 10 块）就返回 503，nginx 通过 `max_fails` / `fail_timeout` 暂时把这台机器摘掉（开源版 nginx 只有被动检查）。

## 7. Cloudflare 真人验证与访问控制

- **页面层**：在 WAF 里对站点配置 Managed Challenge，并打开 Bot Fight Mode，不需要写代码。
- **API 层**：前端集成 Turnstile。用户通过验证后，后端调用 Cloudflare `siteverify` 校验 token（只发送 token，不发送链上数据），然后签发一个 HttpOnly 会话 cookie，有效期 30 分钟。之后 API 只检查这个 cookie。
  - 签名密钥在所有机器上配成同一个，这样用户被分到哪台机器都能通过校验。
- **只接受 Cloudflare 的流量**：防火墙只放行 Cloudflare 的 IP 段，或者用 Cloudflare Tunnel，源站不暴露公网端口。
- **按真实 IP 限流**：nginx 的 `limit_req` 以 `CF-Connecting-IP` 作为 key。

## 8. 缓存（利用 BFT 最终性）

区块一旦提交就不会再变：

| 内容 | Cache-Control |
|---|---|
| 已确认的区块、交易、收据 | `public, max-age=31536000, immutable`（Cloudflare 边缘缓存） |
| 首页、地址余额、验证者状态 | `max-age=2~5` |
| React 静态资源（文件名带 hash） | 长期缓存 |
| 同步中的 404 响应 | `no-store` |

## 9. 分期

- **第一期（已完成，2026-12-06）**：indexer + 区块、交易、地址页 + 搜索，单机跑通；端到端测试 65 个检查点通过
- **第二期（已完成，2026-12-06）**：多机部署（nginx、健康检查、Turnstile 会话）、ERC-20、验证者页、提交证书、M6 奖惩数据；端到端 104 个检查点通过
- **第三期（已完成，2026-12-06）**：合约源码验证（solc 0.8.28）、合约读写界面、统计图表
  - 合约写入不接入 `pqchain-sdk` 的私钥签名（浏览器不应接触私钥），改为调用 PQ 钱包扩展注入的 `window.pqchain`（`isPQWallet: true`，见 pure-pq-wallet 设计）；没有扩展时生成调用数据。读取走浏览器后端的 `eth_call`，前端用 ethers 的 ABI 编解码。
  - 验证：solc-js 编译后与链上运行时代码逐字节比对，immutable 位置忽略；元数据哈希相同为“完全匹配”，不同为“部分匹配”。结果按地址存为 JSON 文件（`--verified-dir`），多机部署时需要共享或同步该目录。
  - 统计：indexer 维护按小时的汇总表，按天的序列由小时表聚合。

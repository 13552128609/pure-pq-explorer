# 浏览器部署文档

PQ-Chain 区块浏览器 `pqexplorer` 用一个脚本完成部署。它以当前登录用户运行，不创建系统用户，也不用 systemd，所有文件都放在一个目录里。

## 1. 准备

| 项目 | 要求 |
| --- | --- |
| 系统 | Linux x86_64 |
| 工具 | Go 1.25 或更新、Node.js 18 或更新（含 npm）、make、curl |
| 节点 | 一个**归档模式**的 `pqnode`（`--mode archive`，默认值），浏览器通过它的 JSON-RPC 读链。最好和浏览器在同一台机器上，RPC 只监听 127.0.0.1 |

节点还没有的话，先在链仓库构建 `go build -o bin/ ./cmd/pqnode`，再用当前用户启动一个只同步、不出块的归档节点（种子节点地址和创世文件由链的运营方提供）：

```bash
nohup pqnode --datadir ~/pqnode --genesis genesis.json --mode archive \
  --http 127.0.0.1:8545 --p2p 0.0.0.0:30333 \
  --peers seed1.example.org:30333,seed2.example.org:30333 >> ~/pqnode.log 2>&1 &
```

浏览器可以在节点同步完成前就启动，节点同步到哪里，浏览器就索引到哪里。

## 2. 一键安装

```bash
git clone https://github.com/13552128609/pure-pq-explorer.git
cd pure-pq-explorer
./install.sh
```

脚本会逐项询问，直接回车就使用括号里的默认值：

| 问题 | 默认 | 说明 |
| --- | --- | --- |
| 安装目录 | `~/pqexplorer` | 程序、配置、数据库、日志都放在这里。路径不能有空格 |
| 归档节点 RPC 地址 | `http://127.0.0.1:8545` | 安装时会测试能否连通，连不上会提示是否继续 |
| 浏览器监听地址 | `0.0.0.0:8080` | 只允许本机访问（前面有 nginx）就填 `127.0.0.1:8080` |
| 启用 Turnstile 人机验证 | 否 | 选是会再问 Site Key 和 Secret Key（输入时不显示），见第 4 节 |
| 启用合约源码验证 | 是 | 需要 Node.js，见第 5 节 |
| 开机自动启动 | 否 | 选是会在当前用户的 crontab 里加一行 `@reboot … start` |

确认后脚本会构建网页和程序，把文件装进安装目录，然后启动浏览器并显示健康检查结果。看到类似下面的输出就说明成功了：

```
运行中 (pid 12345)
{"indexedHeight":120,"lag":0,"nodeHeight":120,"ok":true}
```

然后在浏览器里打开 `http://<本机地址>:8080/`。

不想回答问题时用 `./install.sh -y`，全部使用默认值。默认值也可以用环境变量预先指定，例如 `PQX_DIR=/data/pqx PQX_RPC=http://127.0.0.1:9545 ./install.sh -y`。

## 3. 安装后的目录和日常操作

```
~/pqexplorer/
├── pqexplorer.sh          管理脚本
├── bin/pqexplorer         浏览器程序（网页已嵌入）
├── config/                权限 700
│   ├── explorer.env       全部设置
│   ├── turnstile-secret   开启人机验证时才有
│   └── session-key        开启人机验证时自动生成
├── data/
│   ├── explorer.db        索引数据库（旁边的 -wal、-shm 属于同一个库）
│   └── verified/          已验证合约的源码
├── verifier/              合约验证用的 solc 编译器
├── logs/pqexplorer.log    日志，超过 100 MB 时启动会转存为 .1
└── run/pqexplorer.pid
```

```bash
~/pqexplorer/pqexplorer.sh status     # 是否在运行 + 同步进度
~/pqexplorer/pqexplorer.sh log        # 实时日志
~/pqexplorer/pqexplorer.sh restart
~/pqexplorer/pqexplorer.sh stop
~/pqexplorer/pqexplorer.sh start
```

**修改设置**：重新运行 `./install.sh`，上次的答案就是默认值，只改需要改的那一项；或者直接编辑 `config/explorer.env` 后执行 `restart`。`explorer.env` 里还有几个不常用的设置：`MAX_LAG`（索引落后多少块时 `/api/health` 返回 503，默认 10）、`LOG_LEVEL`（默认 info）、`EXTRA_ARGS`（其他命令行参数，例如 `--session-ttl 1h`）。

**升级**：`git pull` 后重新运行 `./install.sh`（或 `./install.sh -y`）。脚本会停掉旧进程、装上新程序再启动，数据库和密钥保留。数据库表结构在启动时自动升级。

**首次同步**：浏览器从第 0 块开始逐块索引，`status` 输出里的 `lag` 降到 0 即同步完成。同步期间网页可以正常访问，还没索引到的内容显示"同步中"。随时停止都安全，重启后从已索引的高度继续。

**备份**：索引数据库可以从节点完整重建，不备份也行。需要备份的是 `data/verified/`（用户提交的合约源码无法从链上恢复）和 `config/`。在线备份数据库用 `sqlite3 ~/pqexplorer/data/explorer.db ".backup explorer-backup.db"`。

**重建索引**（换了链或数据库损坏）：

```bash
~/pqexplorer/pqexplorer.sh stop
rm ~/pqexplorer/data/explorer.db*
~/pqexplorer/pqexplorer.sh start
```

**卸载**：`pqexplorer.sh stop`，删除安装目录；开过开机自启的话再用 `crontab -e` 删掉那一行。

## 4. 人机验证（Cloudflare Turnstile）

对公网开放的站点建议开启，用来防止 API 被脚本刷。

1. 在 Cloudflare 控制台创建 Turnstile 组件，域名填浏览器的域名，得到 Site Key 和 Secret Key。
2. 运行 `./install.sh`，在"启用 Cloudflare Turnstile"一项选 `y`，填入这两个值。脚本会保存 Secret Key，并自动生成会话签名密钥 `config/session-key`。

开启后，网页会先让用户完成一次验证，之后 30 分钟内访问 API 不再需要验证。`/api/health` 不受影响。

- 浏览器从 `CF-Connecting-IP` 请求头读取用户 IP，所以开启后源站应该只允许 Cloudflare 访问，否则这个请求头可以被伪造。
- 多台机器时，把同一个 `config/session-key` 复制到每台机器上，否则用户会被反复要求验证。

## 5. 合约验证

用户在合约页提交 Solidity 源码，浏览器用 solc 0.8.28 编译，和链上代码逐字节比对，一致才保存到 `data/verified/`。同一时间只编译一个合约，单次最长 2 分钟。

安装时记录了 `node` 的绝对路径（`explorer.env` 里的 `NODE_BIN`），所以开机自启时即使 PATH 里没有 node 也能工作。以后换了 Node.js 版本，重新运行一次 `./install.sh` 即可。

## 6. 多台机器（可选）

每台机器各装一个归档节点和一个浏览器，彼此不通信，前面用 nginx 和 Cloudflare 分流。

- nginx 配置参考 [deploy/nginx.conf](../deploy/nginx.conf)：按用户 IP 固定到同一台机器；某台的 `/api/health` 返回 503（还在同步）时自动转到下一台；按真实 IP 限流。
- 已验证合约只保存在收到请求的那台机器上，需要定时同步 `data/verified/`，例如 `rsync -a ~/pqexplorer/data/verified/ other-host:pqexplorer/data/verified/`。
- 已确认的区块和交易返回长期缓存头，可以在 Cloudflare 边缘缓存。
- 想用 systemd 管理的话，可以参考 [deploy/pqexplorer.service](../deploy/pqexplorer.service) 和 [deploy/pqnode.service](../deploy/pqnode.service)，不是必需的。

## 7. 常见问题

| 现象 | 原因和处理 |
| --- | --- |
| `start` 显示启动失败，日志里有 `read genesis from node: ... connection refused` | 节点没启动，或 RPC 地址不对。启动节点，或重新运行 `install.sh` 改地址 |
| 启动失败：`database was built for genesis ... but the node's genesis is ...` | 数据库属于另一条链。确认节点连的链没错；确实换了链就重建索引 |
| 日志反复出现 `the explorer needs an archive node` | 节点是裁剪模式，缺少历史块。改用 `--mode archive` 重新同步 |
| 日志出现 `indexing paused`（其他原因） | 节点暂时不可用，恢复后自动继续 |
| `status` 里 `lag` 一直很大 | 首次同步还没完成；如果一直在增大，检查磁盘和 CPU |
| 用户反复被要求验证 | 多台机器的 `session-key` 不一致 |
| 合约验证返回 `compiler failed` | `verifier/` 不完整或 Node.js 被删了，重新运行 `install.sh` |
| 合约验证返回 501 | 安装时关闭了合约验证 |
| `install.sh` 报找不到 go 或 npm | 先安装 Go 和 Node.js；用 nvm 装的 Node.js 需要在当前终端里能执行 `node` |

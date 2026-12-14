# 浏览器部署文档

PQ-Chain 区块浏览器 `pqexplorer` 和给它提供数据的归档节点 `pqnode` 用一个脚本完成部署。两者都以当前登录用户运行，不创建系统用户，也不用 systemd，所有文件都放在一个目录里。

安装时要选网络：devnet（chainId 7777）、testnet（9999）或 mainnet（8888）。每个网络在安装目录下有自己的子目录，配置、节点数据、索引数据库、日志都放在里面，不同 chainId 的数据互不混用。几个网络可以装在同一台机器上同时运行。

## 1. 准备

| 项目 | 要求 |
| --- | --- |
| 系统 | Linux x86_64 |
| 工具 | Go 1.25 或更新、Node.js 18 或更新（含 npm）、make、curl、git |
| 节点程序 | 不用准备。本仓库旁边没有 `../pure-pq-chain` 时，脚本会从 GitHub 把它克隆到那里再编译 pqnode |
| 链的信息 | 所选网络的创世文件 `genesis.json` 和种子节点地址（`host:port`），由链的运营方提供 |
| 网络连接 | 能连到种子节点的 P2P 端口 |

脚本装的节点只同步、不出块：它是归档模式（保留全部历史，浏览器需要），不需要验证者密钥和 PSK，RPC 只监听 127.0.0.1。启动时带 `--network <网络>`，创世文件的 chainId 和网络对不上时节点拒绝启动。

已经有归档节点的话，安装时"在本机安装并运行归档节点"选 `n`，再填那个节点的 RPC 地址即可。

## 2. 一键安装

```bash
git clone https://github.com/13552128609/pure-pq-explorer.git
cd pure-pq-explorer
./install.sh
```

脚本会逐项询问，直接回车就使用括号里的默认值：

| 问题 | 默认 | 说明 |
| --- | --- | --- |
| 安装目录 | `~/pqexplorer` | 所有网络共用这个目录。路径不能有空格 |
| 网络 | 上次装的网络，第一次是 `devnet` | `devnet`、`testnet` 或 `mainnet`。这个网络的数据放在 `<安装目录>/<网络>/` |
| 在本机安装并运行归档节点 | 是 | 选是会接着问下面五项；选否只问已有节点的 RPC 地址（默认 `http://127.0.0.1:8545`，pqnode 的默认端口），脚本会核对那个节点的 chainId |
| pqnode 来源 | `../pure-pq-chain` 已存在时是这个目录，否则是 `https://github.com/13552128609/pure-pq-chain.git` | 填 git 地址会克隆到 `../pure-pq-chain` 再编译；填源码目录直接编译；也可以填编译好的 pqnode 程序路径；重新安装时填 `keep` 保留已装的 pqnode |
| 创世文件 | 无 | 所选网络的 `genesis.json`。chainId 必须和网络一致，否则脚本停下来提示 |
| 种子节点 | 无 | `host:port`，多个用逗号分隔 |
| 节点 RPC 端口 | devnet `18545`，testnet `18546`，mainnet `18547` | 只监听 127.0.0.1。端口已被占用时脚本会停下来提示 |
| 节点 P2P 端口 | devnet `32333`，testnet `32334`，mainnet `32335` | 节点之间互连用的端口 |
| 浏览器监听地址 | devnet `0.0.0.0:8080`，testnet `:8081`，mainnet `:8082` | 只允许本机访问（前面有 nginx）就把 `0.0.0.0` 换成 `127.0.0.1` |
| 启用 Turnstile 人机验证 | 否 | 选是会再问 Site Key 和 Secret Key（输入时不显示），见第 4 节 |
| 启用合约源码验证 | 是 | 需要 Node.js，见第 5 节 |
| 开机自动启动 | 否 | 选是会在当前用户的 crontab 里为这个网络加一行 `@reboot … start` |

三个网络的默认端口互不相同，所以同一台机器上装第二个网络时直接回车即可，不会冲突。节点的默认端口特意避开了 pqnode 自己的默认值（RPC 8545、P2P 30333）和 `scripts/devnet.sh` 用的端口（RPC 8545 起、P2P 30300 起），在已经跑着 devnet 的机器上也能直接装。

确认后脚本会构建网页和浏览器，需要时克隆 pure-pq-chain 并编译 pqnode，把文件装进安装目录，然后先启动节点、等它的 RPC 可用，再启动浏览器，最后显示状态。看到类似下面的输出就说明成功了：

```
[devnet]
pqnode     运行中 (pid 12345)，高度 120
pqexplorer 运行中 (pid 12346) {"indexedHeight":120,"lag":0,"nodeHeight":120,"ok":true}
```

然后在浏览器里打开 `http://<本机地址>:8080/`（testnet 是 8081，mainnet 是 8082）。

要再装一个网络，再运行一次 `./install.sh`，在"网络"一项填另一个网络即可，已经装好的网络不受影响。

不想回答问题时用 `./install.sh -y`，全部使用默认值。默认值也可以用环境变量预先指定，例如 `PQX_NETWORK=testnet PQX_GENESIS=/path/genesis.json PQX_PEERS=seed1.example.org:30333 ./install.sh -y`。可用的变量：`PQX_DIR`、`PQX_NETWORK`、`PQX_NODE`（1 或 0）、`PQX_PQNODE`、`PQX_CHAIN_REPO`（克隆用的地址）、`PQX_GENESIS`、`PQX_PEERS`、`PQX_RPC`、`PQX_HTTP`。

## 3. 安装后的目录和日常操作

```
~/pqexplorer/
├── bin/pqexplorer         浏览器程序（网页已嵌入），各网络共用
├── bin/pqnode             节点程序，各网络共用
├── verifier/              合约验证用的 solc 编译器，各网络共用
├── devnet/                devnet（chainId 7777）的全部数据
│   ├── pqexplorer.sh      管理脚本（这个网络的节点和浏览器一起管理）
│   ├── config/            权限 700
│   │   ├── explorer.env   这个网络的全部设置
│   │   ├── turnstile-secret   开启人机验证时才有
│   │   └── session-key        开启人机验证时自动生成
│   ├── node/
│   │   ├── genesis.json   创世文件
│   │   └── data/          节点的链数据
│   ├── data/
│   │   ├── explorer.db    索引数据库（旁边的 -wal、-shm 属于同一个库）
│   │   └── verified/      已验证合约的源码
│   ├── logs/              pqnode.log、pqexplorer.log，超过 100 MB 时启动会转存为 .1
│   └── run/               进程号文件
└── testnet/               装了 testnet 才有，结构和 devnet/ 相同
```

每个网络用自己目录下的 `pqexplorer.sh` 管理，以 devnet 为例：

```bash
~/pqexplorer/devnet/pqexplorer.sh status     # 两个程序是否在运行、节点高度、索引进度
~/pqexplorer/devnet/pqexplorer.sh log        # 浏览器实时日志
~/pqexplorer/devnet/pqexplorer.sh log node   # 节点实时日志
~/pqexplorer/devnet/pqexplorer.sh restart
~/pqexplorer/devnet/pqexplorer.sh stop       # 先停浏览器，再停节点
~/pqexplorer/devnet/pqexplorer.sh start      # 先启动节点，再启动浏览器
```

**修改设置**：重新运行 `./install.sh`，选同一个网络，上次的答案就是默认值，只改需要改的那一项；或者直接编辑这个网络的 `config/explorer.env` 后执行 `restart`。`explorer.env` 里还有几个不常用的设置：`NODE_EXTRA_ARGS`（其他 pqnode 参数）、`MAX_LAG`（索引落后多少块时 `/api/health` 返回 503，默认 10）、`LOG_LEVEL`（默认 info）、`EXTRA_ARGS`（其他浏览器命令行参数，例如 `--session-ttl 1h`）。

**只更新浏览器**：运行 `./update.sh`（默认 `~/pqexplorer`；也可以 `./update.sh 目录`，`-y` 不询问）。它先对本仓库 `git pull --ff-only`，编译新版 pqexplorer（含网页界面），编译成功后才停掉这个目录下各网络正在运行的浏览器，换上新程序、更新各网络的 `pqexplorer.sh` 和合约验证编译器，再把刚才在运行的浏览器重新启动。节点不停也不动；数据库、已验证的源码、设置、密钥和日志都不碰，数据库表结构在启动时自动升级。旧程序保存为 `bin/pqexplorer.old`，新版启动失败时脚本自动换回旧版并启动，再报错退出。只停浏览器、不停节点也可以手动做：`pqexplorer.sh restart explorer`（`start`、`stop` 同样可以加 `explorer`）。

**升级节点或全部升级**：重新运行 `./install.sh`（或 `./install.sh -y`），选要升级的网络即可。脚本一开始先对本仓库执行 `git pull --ff-only`，拉到新代码就用新的 `install.sh` 重新开始；编译 pqnode 前再对它的源码目录（通常是 `../pure-pq-chain`）执行一次 `git pull --ff-only`；然后停掉这个网络的旧进程、重新编译并装上新程序后启动。仓库有本地提交、和远端分叉，或者当前分支没有上游时，脚本会提示并按现有代码继续，不会覆盖本地改动。升级时节点数据、数据库和密钥都保留，数据库表结构在启动时自动升级。程序是各网络共用的，其他还在运行的网络会继续用旧版，脚本最后会提示对它们执行 `restart`。

**首次同步**：节点先从种子节点同步区块，浏览器跟在后面从第 0 块开始逐块索引。`status` 里节点高度追上链、浏览器的 `lag` 为 0 即同步完成。同步期间网页可以正常访问，还没索引到的内容显示"同步中"。随时停止都安全，重启后从已索引的高度继续。

**备份**：节点数据可以从网络重新同步，索引数据库可以从节点完整重建，这两样不备份也行。需要备份的是各网络的 `data/verified/`（用户提交的合约源码无法从链上恢复）和 `config/`。在线备份数据库用 `sqlite3 ~/pqexplorer/devnet/data/explorer.db ".backup explorer-backup.db"`。

**重建索引**（数据库损坏）：

```bash
~/pqexplorer/devnet/pqexplorer.sh stop
rm ~/pqexplorer/devnet/data/explorer.db*
~/pqexplorer/devnet/pqexplorer.sh start
```

**重置一个网络**（比如这个网络重新发布了创世文件）：停止后删除这个网络的 `node/data/` 和 `data/explorer.db*`，再运行 `./install.sh` 填新的创世文件。新创世文件和已有节点数据不一致时，脚本会拒绝安装，避免新旧两条链的数据混在一起。

**卸载**：停止要卸载的网络，删除它的目录（全部卸载就删除整个安装目录）；开过开机自启的话再用 `crontab -e` 删掉对应的那一行。

## 4. 人机验证（Cloudflare Turnstile）

对公网开放的站点建议开启，用来防止 API 被脚本刷。

1. 在 Cloudflare 控制台创建 Turnstile 组件，域名填浏览器的域名，得到 Site Key 和 Secret Key。
2. 运行 `./install.sh`，选对应的网络，在"启用 Cloudflare Turnstile"一项选 `y`，填入这两个值。脚本会把 Secret Key 保存到这个网络的 `config/`，并自动生成会话签名密钥 `config/session-key`。

开启后，网页会先让用户完成一次验证，之后 30 分钟内访问 API 不再需要验证。`/api/health` 不受影响。

- 浏览器从 `CF-Connecting-IP` 请求头读取用户 IP，所以开启后源站应该只允许 Cloudflare 访问，否则这个请求头可以被伪造。
- 多台机器时，把同一个网络的 `config/session-key` 复制到每台机器的同一个网络目录下，否则用户会被反复要求验证。

## 5. 合约验证

用户在合约页提交 Solidity 源码，浏览器用 solc 0.8.28 编译，和链上代码逐字节比对，一致才保存到这个网络的 `data/verified/`。同一时间只编译一个合约，单次最长 2 分钟。

安装时记录了 `node` 的绝对路径（`explorer.env` 里的 `NODE_BIN`），所以开机自启时即使 PATH 里没有 node 也能工作。以后换了 Node.js 版本，重新运行一次 `./install.sh` 即可。

## 6. 多台机器（可选）

每台机器都运行一次 `install.sh`（各自带节点），彼此不通信，前面用 nginx 和 Cloudflare 分流。不同网络用不同的域名或端口。

- nginx 配置参考 [deploy/nginx.conf](../deploy/nginx.conf)：按用户 IP 固定到同一台机器；某台的 `/api/health` 返回 503（还在同步）时自动转到下一台；按真实 IP 限流。
- 已验证合约只保存在收到请求的那台机器上，需要定时同步，例如 `rsync -a ~/pqexplorer/devnet/data/verified/ other-host:pqexplorer/devnet/data/verified/`。
- 已确认的区块和交易返回长期缓存头，可以在 Cloudflare 边缘缓存。
- 想用 systemd 管理的话，可以参考 [deploy/pqexplorer.service](../deploy/pqexplorer.service) 和 [deploy/pqnode.service](../deploy/pqnode.service)，不是必需的。

## 7. 常见问题

| 现象 | 原因和处理 |
| --- | --- |
| 安装时提示"创世文件的 chainId 是 …，不是 …" | 创世文件和所选网络不是同一条链。选对网络，或者换成这个网络的创世文件 |
| 安装时提示"这个节点的 chainId 是 …，不是 …" | 使用已有节点时，那个节点属于另一个网络。选对网络，或者换节点 |
| 安装时提示 pqnode 不支持 `--network` | pqnode 版本太旧。更新 pure-pq-chain 后重新运行 `install.sh` |
| 安装时提示"旧版的单网络目录结构" | 安装目录是旧版脚本装的。换一个安装目录，或者停止旧程序后删除它 |
| `start` 显示"节点 … 没有响应，浏览器未启动" | 节点没启动成功（看 `log node`），或者使用已有节点时 RPC 地址不对 |
| 节点高度一直是 0 | 连不上种子节点。检查 `NODE_PEERS` 和网络连接，`log node` 里应该有 `peer connected` |
| 安装时提示端口已经有程序在监听 | 本机已有别的节点占用了这个 RPC 端口。换一个端口，或者选择使用已有节点 |
| 启动失败：`database was built for genesis ... but the node's genesis is ...` | 数据库属于另一条链。确认节点连的链没错；确实换了链就重建索引 |
| 日志反复出现 `the explorer needs an archive node` | 节点是裁剪模式，缺少历史块。改用 `--mode archive` 重新同步 |
| 日志出现 `indexing paused`（其他原因） | 节点暂时不可用，恢复后自动继续 |
| `status` 里 `lag` 一直很大 | 首次同步还没完成；如果一直在增大，检查磁盘和 CPU |
| 用户反复被要求验证 | 多台机器的 `session-key` 不一致 |
| 合约验证返回 `compiler failed` | `verifier/` 不完整或 Node.js 被删了，重新运行 `install.sh` |
| 合约验证返回 501 | 安装时关闭了合约验证 |
| `install.sh` 报找不到 go 或 npm | 先安装 Go 和 Node.js；用 nvm 装的 Node.js 需要在当前终端里能执行 `node` |

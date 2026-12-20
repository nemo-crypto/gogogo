# 本地运行手册

命令从仓库根目录执行。需要 Go 1.22+；示例中的 Shell 命令可在 macOS 或 Linux 上运行。Go 首次构建需要能下载依赖，项目的离线体验只使用本地 SQLite 和 HTTP。

## 离线体验

用新的临时数据库记录两笔审计演练。一笔通过风控，一笔被拒绝，示例输入是固定测试参数。

```bash
demo_dir="$(mktemp -d)"
demo_db="$demo_dir/demo.db"

DATABASE_DSN="$demo_db" go run ./cmd/quantdb

go run ./cmd/dryrunorder -dsn "$demo_db" \
  -account demo-book -client-order-id offline-ok -submit-exchange=false \
  -symbol BTCUSDT -side buy -price 60000 -quantity 0.02 \
  -stop-price 58000 -leverage 2 -equity 10000

go run ./cmd/dryrunorder -dsn "$demo_db" \
  -account demo-book -client-order-id offline-reject -submit-exchange=false \
  -symbol BTCUSDT -side buy -price 60000 -quantity 0.02 \
  -stop-price 58000 -leverage 5 -equity 10000

go run ./cmd/dailyreport -dsn "$demo_db"
DATABASE_DSN="$demo_db" go run ./cmd/dashboard
```

看终端的 `risk_decision` 和 `risk_reason`。报告应显示 `orders=2` 且有拒绝事件。保持 Dashboard 运行，在另一个终端查询：

```bash
curl -fsS http://127.0.0.1:8081/health
curl -fsS 'http://127.0.0.1:8081/api/table?name=orders&limit=10'
```

浏览器打开 <http://127.0.0.1:8081>。模拟演练只写入订单审计，所以行情曲线和真实账户区域会为空。按 `Ctrl+C` 结束看板。

## 启动模拟交易

一键栈通过 OneBullEx **公开行情**驱动本地仓位。示例使用仓库的 `.runtime/paper.db`，便于与仓库原有 `data.db` 分开。

```bash
mkdir -p .runtime
DATABASE_DSN="$PWD/.runtime/paper.db" \
ONEBULLEX_LIVE_TRADING=false SUBMIT_EXCHANGE=false \
SYMBOL=BTCUSDT PROFILE=micro-trend-1m \
./scripts/start-paper-local.sh

./scripts/status-paper-local.sh
```

浏览器打开 <http://127.0.0.1:8082>。先看执行周期和趋势周期的最新 K 线，再看信号与模拟仓位。更换模式、交易对或 profile 时，先执行 `./scripts/stop-paper-local.sh`，再重新启动。

### 启动脚本运行哪些服务

| 服务 | 作用 | 默认日志 |
| --- | --- | --- |
| `quantdb` | 初始化数据库结构 | `.runtime/logs/quantdb.log` |
| `marketsync` | 同步执行/趋势 K 线、标记价和资金费率 | `marketsync-klines-1m.log`、`marketsync-klines-5m.log`、`marketsync-mark-price.log`、`marketsync-funding.log` |
| `papertrade` | 定期评估信号、模拟开平仓和写入审计记录 | `papertrade.log` |
| `accountsnapshot` | 开启私有只读同步时，读取账户余额、仓位等 | `accountsnapshot.log` |
| `dashboard` | 展示当前数据库 | `dashboard.log` |
| supervisor | 构建、启动、监看子进程 | `supervisor.log` |

一键启动的就绪标记是 `.runtime/paper-local-stack.ready`。可执行文件放在 `.runtime/bin/`，PID 放在 `.runtime/pids/`。默认启动时会把旧日志归档到 `.runtime/logs/archive/`。

### 常用配置

| 配置 | 一键脚本默认值 | 含义 |
| --- | --- | --- |
| `DATABASE_DSN` | 仓库根目录的 `data.db` | 本地 SQLite 路径 |
| `SYMBOL` / `EQUITY` | `BTCUSDT` / `1000` | 交易对与模拟初始权益 |
| `PROFILE` | `micro-trend-1m` | 以 `1m` 生成执行信号，使用 `5m EMA8/21` 趋势过滤 |
| `TREND_FILTER` | `true` | 开启趋势过滤。基础档采用 `15m` 与 `1h`，`small-scalp` 和 `small-scalp-fast` 默认使用 `15m` |
| `POLL_INTERVAL` | `15s` | 策略及标记价默认轮询间隔 |
| `PERSIST_INTERVAL` / `BACKTEST_INTERVAL` | `1m` / `5m` | 观望记录与回测记录的写入节流 |
| `FUNDING_POLL_INTERVAL` / `MARK_PRICE_RETENTION` | `30m` / `168h` | 资金费率更新间隔和标记价保留时长 |
| `BREAKEVEN_STOP` / `TRAILING_STOP` | `true` / `true` | 模拟仓位保本和追踪止损。默认保本触发为 `1R`，追踪触发为 `1.5R`，追踪距离为 `1.2 × ATR` |
| `HTTP_ADDR` | `127.0.0.1:8082` | 一键看板地址。单独运行 Dashboard 默认使用 `127.0.0.1:8081` |
| `POSITION_MODEL` | 留空 | 可显式设为 `AGGREGATION`（单向）或 `DISAGGREGATION`（双向） |

直接运行 Go 命令时，读取顺序为非空进程环境、`.env.local`、`.env`、程序默认值。用 `go run ./cmd/<命令> -h` 查看各命令支持的参数。一键脚本从环境读取运行参数，可在项目目录的 `.env.local` 配置交易所连接环境；交易对、profile、模式、数据库路径等栈参数在启动命令前传入。示例变量见 [`.env.example`](../.env.example)。

调试可在前台运行 `./scripts/run-paper-local-stack.sh`；也支持 `./scripts/start-paper-screen.sh`。macOS 托管入口是 `./scripts/install-paper-launchd.sh`，可用 `./scripts/uninstall-paper-launchd.sh` 卸载。选择一种启动方式，避免多套进程共用 `.runtime` 和账户状态。

## 运行模式

| 模式 | `ONEBULLEX_LIVE_TRADING` | `SUBMIT_EXCHANGE` | 默认账户和行为 |
| --- | --- | --- | --- |
| 公开行情模拟 | `false` | `false` | 用公开行情驱动本地账户 `paper` |
| 私有账户只读同步 + 模拟 | `true` | `false` | 读取真实账户 `LIVE_ACCOUNT`（默认 `live-main`），模拟使用 `paper-live-main` |
| 实盘提交 | `true` | `true` | 允许风控通过的订单提交到交易所，默认使用 `live-main` |

调用私有 API 需要有效的 `ONEBULLEX_API_KEY` 与 `ONEBULLEX_SECRET_KEY`。直接运行 `papertrade` 或 `dryrunorder` 时，入口开关对应 CLI 参数 `-submit-exchange`；只有同时开启交易所客户端的开关才会发送订单。实盘模式的风控资金优先取最新的真实余额快照。模拟 `EQUITY` 与实盘余额分别核对。

## 定位问题

| 现象 | 先看什么 |
| --- | --- |
| 首次构建提示找不到 Go 或依赖下载超时 | 查 `go version` 和 `go env GOPROXY GOSUMDB`。一键脚本支持用 `GOPROXY` 或 `GOPROXY_OVERRIDE` 指定依赖源 |
| 看板打不开 | 查端口、`status-paper-local.sh`、`supervisor.log` 与 `dashboard.log`。确认单独入口用 `8081`，一键入口用 `8082` |
| 公开行情启动超时 | 查执行周期的 `marketsync-klines-*.log`，核对网络、交易对和周期支持情况 |
| 页面有行情，策略没有新订单 | 看行情时间、已闭合 K 线数量、`papertrade.log` 与 `signals.raw_features_json`，再查 `risk_events` |
| 看板显示的数据与命令输出不一致 | 核对两边的 `DATABASE_DSN`、交易对、周期和账户 ID。看板聚合数据默认有 2 秒缓存 |
| 改了设置但旧行为还在 | 用 `status-paper-local.sh` 确认进程，停掉旧栈后带新参数启动 |

## 备份和恢复

SQLite 正在用 WAL 时，使用内置命令生成一致性快照。它会包含备份开始前已提交的 WAL 数据，并在成功后生成 `data-<UTC时间>.db`。同名目标留在原处，重复运行请使用不同时间或备份目录。备份目录应位于支持硬链接的本地文件系统。

```bash
DATABASE_DSN="$PWD/.runtime/paper.db" \
BACKUP_PATH="$PWD/.runtime/backups" \
go run ./cmd/backupdb
```

把命令输出的 `target=` 路径填到 `backup_db`，先用报告检查。需要打开看板验证时，复制到另一个临时目录，避免用于验证的进程写入备份原件。

```bash
backup_db=/absolute/path/to/data-YYYYMMDDTHHMMSSZ.db
restore_dir="$(mktemp -d)"
cp "$backup_db" "$restore_dir/restored.db"
go run ./cmd/dailyreport -dsn "$restore_dir/restored.db"
DATABASE_DSN="$restore_dir/restored.db" go run ./cmd/dashboard
```

确认数据后，可停掉旧栈，将 `DATABASE_DSN` 指向已验证的恢复副本再启动。仓库已经跟踪的数据库、WAL 和历史备份仍属于 Git 版本内容，新备份请写入本地数据目录。

## 人工急停

```bash
go run ./cmd/emergency -action status
go run ./cmd/emergency -action halt
go run ./cmd/emergency -action resume
```

当前实现通过 `.runtime/halt` 记录人工状态，看板会读取这个标记。**交易执行链路尚未接入该标记**。需要停止自动提交时，停止运行栈；交易所中的存量委托和仓位仍需在交易所核对。

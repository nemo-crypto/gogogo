# 架构与数据流

## 一条行情如何走到看板

```mermaid
flowchart LR
    API["OneBullEx 公开 API"] --> SYNC["marketsync"]
    SYNC --> DB[("SQLite")]
    DB --> BT["backtest"]
    DB --> PAPER["papertrade"]
    PAPER --> RISK["internal/risk"]
    RISK --> AUDIT["订单审计 / 模拟持仓"]
    BT --> DB
    AUDIT --> DB
    DB --> DASH["dashboard / dailyreport"]
```

| 环节 | 从哪里读 | 输入和输出 |
| --- | --- | --- |
| 采集 | [cmd/marketsync](../cmd/marketsync) · [OneBullEx 客户端](../internal/exchange/onebullex) | 拉取公开 K 线、资金费率、标记价等数据，交给行情仓库入库 |
| 数据质量 | [cmd/datasnapshot](../cmd/datasnapshot) · [覆盖率检查](../internal/marketdata/quality.go) | 按交易对、周期和 `[start, end)` 核对缺口，记录数量、范围和数据哈希 |
| 历史回测 | [cmd/backtest](../cmd/backtest) · [回测模型](../internal/backtest) | 读取 `candles`，运行 `scalp-tpsl` 或 `sma`，写入 `backtest_runs` |
| 模拟运行 | [cmd/papertrade](../cmd/papertrade) | 读取最新市场数据和本地状态，计算信号、判断是否入场、更新模拟仓位 |
| 风控与订单审计 | [internal/risk](../internal/risk) · [internal/execution](../internal/execution) | 比较下单意图和账户限制，写入 `orders` 与相关 `risk_events` |
| 观察 | [Dashboard](../internal/dashboard) · [dailyreport](../cmd/dailyreport) | 汇总价格、信号、订单、余额、仓位和风控记录 |

`datasnapshot` 保存的是数据核对记录。回测会直接按时间范围重新读取 K 线，后续补洞或修订可能改变结果。需要严格复现时，保存数据库备份、运行参数和对应的数据哈希。

## 模拟交易的一轮

1. [runner.go](../cmd/papertrade/runner.go) 组织单轮运行。它读取可用行情、已有状态和策略配置，串起信号评估、仓位结算与记录写入。
2. [market.go](../cmd/papertrade/market.go) 处理已闭合 K 线、最新标记价与资金费率，并在启用时校验行情新鲜度。
3. [signals.go](../cmd/papertrade/signals.go) 生成候选动作并评估趋势等过滤条件。看板有信号却没有订单时，先查 `signals.raw_features_json` 里的候选动作和入场阻断原因。
4. [positions.go](../cmd/papertrade/positions.go) 管理模拟仓位、止盈止损、仓位尺寸和账户快照。实际通过风险检查的订单意图会写入执行仓库。
5. 在 `-watch` 模式下，运行循环按频率轮询，观望记录和回测结果有独立入库节流。用 `generated_at`、行情最后更新时间与策略日志区分看板刷新、数据更新和信号生成。

## 关键数据表

| 想核对 | 查这些表 |
| --- | --- |
| 行情覆盖和最新价格 | `candles`、`mark_prices`、`funding_rates` |
| 回测样本与结果 | `candle_snapshots`、`backtest_runs` |
| 策略在什么时间做了什么判断 | `strategy_runs`、`signals`、`performance_snapshots` |
| 订单有没有被允许或拒绝 | `orders`、`risk_events` |
| 当前模拟仓位和账户状态 | `paper_positions`、`balances`、`positions`、`margin_snapshots` |
| OneBullEx 合约和账户模式 | `contract_specs`、`leverage_brackets`、`account_modes` |

应用通过 [storage.InitSQLiteSchema](../internal/storage/schema.go) 调用各模块的 schema 初始化函数。程序使用 WAL 模式，让读操作和写操作可以在不同连接上重叠；运行中请使用[在线备份命令](local-startup.md#备份和恢复)保存一致性副本。

## 看板接口

| 请求 | 用途 |
| --- | --- |
| `GET /` | 浏览器界面 |
| `GET /health` | 检查 HTTP 服务是否响应 |
| `GET /api/dashboard?symbol=BTCUSDT&interval=5m` | 聚合行情、策略、账户和执行信息 |
| `GET /api/table?name=orders&limit=10` | 预览允许公开给看板的本地表 |

`/health` 只说明 HTTP 服务存活。行情和策略是否在更新，要看 `/api/dashboard` 的数据时间及对应日志。聚合查询默认缓存 2 秒，最多保留 32 组查询。设置 `DASHBOARD_CACHE_TTL=0` 可以关闭缓存，方便逐次比对调试结果。

看板默认监听本机回环地址。接口没有用户鉴权，可能显示本地的订单和账户快照。

## 阅读与验证

- 先对照[离线示例](local-startup.md#离线体验)中的通过或拒绝结果，再读 [internal/risk/model.go](../internal/risk/model.go) 与[风控测试](../internal/risk/model_test.go)。
- 对照 [papertrade 测试](../cmd/papertrade/main_test.go) 阅读信号过滤和模拟仓位逻辑。
- 改动时先运行对应包测试，再执行 `go test ./...` 和 `go vet ./...`。

# 命令参考

从仓库根目录执行。按需将示例里的 `data.db` 换成自己的 SQLite 路径，历史日期只是固定示例。首次运行先看 [本地运行手册](local-startup.md)，理解表和调用关系可看 [架构与数据流](architecture.md)。

## 初始化数据库

```bash
DATABASE_DSN=data.db go run ./cmd/quantdb
```

## 同步行情

同步近 1 个月 BTCUSDT 永续合约 5m K 线：

```bash
go run ./cmd/marketsync \
  -dsn data.db \
  -dataset klines \
  -exchange onebullex \
  -market perpetual \
  -symbols BTCUSDT \
  -interval 5m \
  -start 2026-06-12T00:00:00Z \
  -end 2026-07-12T00:00:00Z \
  -limit 1500
```

同步半年 1h K 线时使用同一个命令，`marketsync` 已支持分页：

```bash
go run ./cmd/marketsync \
  -dsn data.db \
  -dataset klines \
  -exchange onebullex \
  -market perpetual \
  -symbols BTCUSDT \
  -interval 1h \
  -start 2026-01-12T00:00:00Z \
  -end 2026-07-12T00:00:00Z \
  -limit 1500
```

同步永续合约资金费率：

```bash
go run ./cmd/marketsync \
  -dsn data.db \
  -dataset funding \
  -exchange onebullex \
  -market perpetual \
  -symbols BTCUSDT \
  -start 2026-07-10T00:00:00Z \
  -end 2026-07-12T00:00:00Z
```

同步永续合约最新标记价格：

```bash
go run ./cmd/marketsync \
  -dsn data.db \
  -dataset mark-price \
  -exchange onebullex \
  -market perpetual \
  -symbols BTCUSDT
```

持续同步公开行情时开启 `-watch`。例如每 15 秒刷新 BTCUSDT 永续合约 5m K 线：

```bash
go run ./cmd/marketsync \
  -dsn data.db \
  -dataset klines \
  -exchange onebullex \
  -market perpetual \
  -symbols BTCUSDT \
  -interval 5m \
  -limit 20 \
  -watch \
  -poll-interval 15s
```

每 15 秒刷新 BTCUSDT 永续合约标记价格：

```bash
go run ./cmd/marketsync \
  -dsn data.db \
  -dataset mark-price \
  -exchange onebullex \
  -market perpetual \
  -symbols BTCUSDT \
  -watch \
  -poll-interval 15s
```

## 数据质量与快照

快照记录范围、完整性与哈希。回测按查询参数重新读取 `candles`，不会按快照 ID 重放。固定周期请将开始时间对齐到 K 线开盘，结束时间使用右开区间。


记录永续合约近 1 个月 5m K 线快照。默认发现缺口会失败，不会写入快照：

```bash
go run ./cmd/datasnapshot \
  -dsn data.db \
  -exchange onebullex \
  -market perpetual \
  -symbols BTCUSDT \
  -interval 5m \
  -start 2026-06-12T00:00:00Z \
  -end 2026-07-12T00:00:00Z \
  -name onebullex-perpetual-btc-5m-20260612-20260712
```

记录永续合约 1h K 线快照：

```bash
go run ./cmd/datasnapshot \
  -dsn data.db \
  -exchange onebullex \
  -market perpetual \
  -symbols BTCUSDT \
  -interval 1h \
  -start 2026-06-12T00:00:00Z \
  -end 2026-07-12T00:00:00Z \
  -name onebullex-perpetual-btc-1h-20260612-20260712
```

## 回测

当前命令每个交易对最多读取 10,000 根 K 线。较长区间请按合适的周期或时间范围拆分，并核对输出的样本数量。

运行当前 Scalp TPSL 单组参数回测，并写入 `backtest_runs`：

```bash
go run ./cmd/backtest \
  -dsn data.db \
  -exchange onebullex \
  -market perpetual \
  -symbol BTCUSDT \
  -interval 5m \
  -start 2026-06-12T00:00:00Z \
  -end 2026-07-12T00:00:00Z \
  -strategy-type scalp-tpsl \
  -fast 3 \
  -slow 9 \
  -dynamic-tpsl=true \
  -take-profit-atr-mult 1.6 \
  -stop-loss-atr-mult 1.0 \
  -min-take-profit-pct 0.55 \
  -max-take-profit-pct 1.40 \
  -min-stop-loss-pct 0.30 \
  -max-stop-loss-pct 0.75 \
  -fee-rate 0.0005
```

运行当前策略单币对、多参数扫描：

```bash
go run ./cmd/backtest \
  -dsn data.db \
  -exchange onebullex \
  -market perpetual \
  -symbol BTCUSDT \
  -interval 5m \
  -start 2026-06-12T00:00:00Z \
  -end 2026-07-12T00:00:00Z \
  -strategy-type scalp-tpsl \
  -fast 3,4,5 \
  -slow 9,12,15 \
  -dynamic-tpsl=true \
  -take-profit-atr-mult 1.6 \
  -stop-loss-atr-mult 1.0 \
  -fee-rate 0.0005
```

## 回测报告

按超额收益排序：

```bash
go run ./cmd/backtestreport \
  -dsn data.db \
  -sort excess \
  -limit 10
```

按绝对收益排序：

```bash
go run ./cmd/backtestreport \
  -dsn data.db \
  -sort total \
  -limit 10
```

## Dashboard 看板

启动本地网页看板：

```bash
HTTP_ADDR=127.0.0.1:8081 DATABASE_DSN=data.db go run ./cmd/dashboard
```

浏览器访问：

```text
http://127.0.0.1:8081
```

看板当前读取 `data.db` 中的行情覆盖、价格曲线、回测结果、dry-run 订单、风险事件、策略信号、paper trading 绩效、资金费率、标记价格、余额和当前持仓。默认交易所筛选为 `onebullex`。

当前 `paper` 是本地模拟账户：开仓、持仓、止盈止损、盈亏由 `papertrade` 写入；标记价优先使用最新真实 OneBullEx 标记价格。`research`、`demo`、`test`、`manual` 等手工演示账户会被隐藏；历史里旧的 `paper` 手工假仓不会作为当前 paper 持仓展示。真实交易所账户余额和真实持仓只会在显式运行 `accountsnapshot -sync-live` 后写入。

接口为只读：

```text
GET /api/dashboard?exchange=onebullex&market=perpetual&symbol=BTCUSDT&interval=5m
```

## 风控检查

通过风控的固定测试输入：

```bash
go run ./cmd/riskcheck \
  -market perpetual \
  -symbol BTCUSDT \
  -side buy \
  -price 60000 \
  -quantity 0.02 \
  -stop-price 58000 \
  -leverage 2 \
  -equity 10000 \
  -total-exposure 2000 \
  -symbol-exposure 1000
```

触发风控拒绝的固定测试输入：

```bash
go run ./cmd/riskcheck \
  -market perpetual \
  -symbol SOLUSDT \
  -side buy \
  -price 150 \
  -quantity 10 \
  -stop-price 148 \
  -leverage 5 \
  -liquidation-price 140 \
  -funding-rate-pct 0.08 \
  -equity 10000
```

## Dry-run 下单日志

允许通过风控的 dry-run 订单会写入 `orders`。如需真正提交到 OneBullEx，必须同时传 `-submit-exchange=true` 且环境变量 `ONEBULLEX_LIVE_TRADING=true`；默认不会实盘下单：

```bash
go run ./cmd/dryrunorder \
  -dsn data.db \
  -account research \
  -strategy manual-dry-run \
  -client-order-id dryrun-btc-perp-allow-20260712 \
  -market perpetual \
  -symbol BTCUSDT \
  -side buy \
  -price 60000 \
  -quantity 0.02 \
  -stop-price 58000 \
  -leverage 2 \
  -equity 10000 \
  -total-exposure 2000 \
  -symbol-exposure 1000
```

被风控拒绝的 dry-run 订单会写入 `orders` 和 `risk_events`：

```bash
go run ./cmd/dryrunorder \
  -dsn data.db \
  -account research \
  -strategy manual-dry-run \
  -client-order-id dryrun-sol-perp-reject-20260712 \
  -market perpetual \
  -symbol SOLUSDT \
  -side buy \
  -price 150 \
  -quantity 10 \
  -stop-price 148 \
  -leverage 5 \
  -liquidation-price 140 \
  -funding-rate-pct 0.08 \
  -equity 10000
```

## 账户快照

写入本地 paper 账户余额、仓位和保证金快照：

```bash
go run ./cmd/accountsnapshot \
  -dsn data.db \
  -account paper \
  -exchange onebullex \
  -market perpetual \
  -asset USDT \
  -equity 10000 \
  -free 9000 \
  -locked 1000 \
  -symbol BTCUSDT \
  -quantity 0.01 \
  -entry-price 60000 \
  -mark-price 61000 \
  -liquidation-price 45000 \
  -leverage 1 \
  -margin-balance 10000
```

从 OneBullEx 私有 API 只读同步真实余额和真实合约持仓，需要先在环境变量里配置密钥。该命令只读取并入库，不会下单：

```bash
ONEBULLEX_API_KEY=... ONEBULLEX_SECRET_KEY=... \
go run ./cmd/accountsnapshot \
  -dsn data.db \
  -account live-readonly \
  -exchange onebullex \
  -market perpetual \
  -sync-live
```

## Paper Trading

基于已同步的 OneBullEx 本地 K 线运行 paper trading，并写入 `backtest_runs`、`strategy_runs`、`signals`、`performance_snapshots`。如果最新信号是开多或开空，会额外写入订单审计和 `paper_positions`；之后每轮用最新真实行情结算当前持仓、未实现盈亏、止盈和止损，并同步更新 `balances`、`positions`、`margin_snapshots`。

`-watch` 模式下会继续每轮结算持仓和止盈止损，但观望信号/账户快照默认按 `-persist-interval` 节流入库，完整回测记录默认按 `-backtest-interval` 节流入库，避免每 15 秒写一组重复 run/signal/backtest。

直接运行 `papertrade` 且不传 `-profile` 时，使用当前短线 `scalp-tpsl` 基础参数：周期为 `5m`，止盈止损按 ATR 动态计算，高周期趋势过滤要求 `15m EMA20/60` 与 `1h EMA20/60` 同向才允许新开仓。一键启动脚本默认传 `PROFILE=micro-trend-1m`，使用 1 分钟执行周期；如需只跑基线对比，可显式传 `-strategy-type sma`。

```bash
go run ./cmd/papertrade \
  -dsn data.db \
  -account paper \
  -strategy perp-trend-scalp-v2-paper \
  -exchange onebullex \
  -market perpetual \
  -symbol BTCUSDT \
  -interval 5m \
  -start 2026-06-12T00:00:00Z \
  -end 2026-07-12T00:00:00Z \
  -fast 3 \
  -slow 9 \
  -dynamic-tpsl=true \
  -take-profit-atr-mult 1.6 \
  -stop-loss-atr-mult 1.0 \
  -min-take-profit-pct 0.55 \
  -max-take-profit-pct 1.40 \
  -min-stop-loss-pct 0.30 \
  -max-stop-loss-pct 0.75 \
  -signal-filter=true \
  -min-signal-score 0.55 \
  -trend-filter=true \
  -trend-interval 15m \
  -macro-trend-interval 1h \
  -equity 10000 \
  -quantity 0.01
```

启用趋势过滤前需同步对应的趋势周期 K 线；一键启动脚本会按 profile 自动完成同步。`micro-trend-1m` 会同步 `1m` 执行 K 线和 `5m` 趋势 K 线；`small-scalp-fast` / `small-scalp` 只需要 `15m`，基础/`aggressive` 档默认需要 `15m` 和 `1h`。单独调试且尚无高周期数据时，可临时传 `-trend-filter=false`。

短线 TP/SL 版本会用更短均线窗口提高交易频次，并把按 ATR 计算的止盈价、止损价写入 `orders`。开仓前还会计算 `signal_score`，低于 `-min-signal-score` 的候选开仓会被过滤成观望，并把候选动作、特征和过滤原因写入 `signals.raw_features_json`。`-profile micro-trend-1m`在保留 `5m EMA8/21` 趋势硬过滤的前提下，使用 `1m` 执行信号、`fast=2/slow=5`、`min_signal_score=0.35`、`min_volume_ratio=0.50` 和更低 TP/SL 区间来提高短线触发频率：

```bash
go run ./cmd/papertrade \
  -dsn data.db \
  -account paper \
  -strategy-type scalp-tpsl \
  -exchange onebullex \
  -market perpetual \
  -symbol BTCUSDT \
  -profile micro-trend-1m \
  -start 2026-07-11T00:00:00Z \
  -end 2026-07-12T00:00:00Z \
  -equity 10000 \
  -quantity 0.01
```

持续运行短线 paper 策略时开启 `-watch`。默认不会向交易所提交真实订单，只会用真实行情驱动本地模拟下单和结算。只有显式增加 `-submit-exchange=true` 且 `ONEBULLEX_LIVE_TRADING=true` 时，风控通过的开仓/平仓订单才会调用 OneBullEx 下单 API，并把交易所订单号回写到 `orders.exchange_order_id`；开仓单会同步提交 `triggerProfitPrice` 和 `triggerStopPrice` 作为交易所原生保护字段。下面使用 `-profile micro-trend-1m`。显式传入的参数可以覆盖 profile 默认值：

```bash
go run ./cmd/papertrade \
  -dsn data.db \
  -account paper \
  -profile micro-trend-1m \
  -symbol BTCUSDT \
  -equity 1000 \
  -watch \
  -poll-interval 15s \
  -persist-interval 1m \
  -backtest-interval 5m
```

## 每日报告

统计指定时间之后的订单、风险事件、信号、策略运行、账户快照和仓位快照：

```bash
go run ./cmd/dailyreport \
  -dsn data.db \
  -since 2026-07-12T00:00:00Z
```

## 备份和急停

参见运行手册的 [备份和恢复](local-startup.md#备份和恢复) 与 [人工急停](local-startup.md#人工急停)。

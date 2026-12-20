# gogogo

gogogo 是一个用 Go 和 SQLite 编写的 OneBullEx 永续合约量化研究项目。可以用它同步公开行情、检查 K 线、运行历史回测、用实时行情做本地模拟，并从 Dashboard 回查信号、订单和风控结果。

默认运行本地模拟。实盘提交需要在运行入口和交易所客户端同时显式开启，具体模式和配置见[运行手册](docs/local-startup.md#运行模式)。

## 从哪里开始

| 想做什么 | 推荐入口 |
| --- | --- |
| 刚克隆，想先跑通一条链路 | [离线体验](docs/local-startup.md#离线体验)，用临时数据库记录一笔模拟订单，再打开看板 |
| 想看实时行情和模拟仓位 | [启动模拟交易](docs/local-startup.md#启动模拟交易) |
| 想理解信号如何走到订单 | [架构与数据流](docs/architecture.md) |
| 想回测、同步数据或查 CLI 参数 | [命令参考](docs/commands.md) |
| 想排错、备份或恢复数据库 | [本地运行手册](docs/local-startup.md) |
| 想了解策略设计和后续计划 | [Scalp TPSL 设计](docs/perpetual-scalp-tpsl-strategy.md) · [趋势和风控计划](docs/perpetual-trend-risk-enhancement-plan.md) · [研究路线图](docs/quant-trading-strategy-todo.md) |

## 最短启动路径

需要 Go 1.22 或更高版本。从仓库根目录运行以下命令，创建独立的空数据库并启动本机看板。终端保持运行，按 `Ctrl+C` 停止。

```bash
demo_dir="$(mktemp -d)"
DATABASE_DSN="$demo_dir/demo.db" go run ./cmd/quantdb
DATABASE_DSN="$demo_dir/demo.db" go run ./cmd/dashboard
```

打开 <http://127.0.0.1:8081>。此时页面没有行情和订单，属于预期结果。[离线体验](docs/local-startup.md#离线体验)提供了完整示例，可以看到订单和风控记录如何产生。

## 代码入口

| 路径 | 职责 |
| --- | --- |
| [cmd/](cmd) | 行情同步、回测、模拟交易、看板、报告与运维命令 |
| [internal/](internal) | 行情和存储、策略模型、风控、执行审计、账户快照、交易所适配 |
| [scripts/](scripts) | 本地模拟栈的启动、状态查看、停止和 macOS 托管 |
| [docs/](docs) | 运行手册、命令参考、架构、策略设计与 OneBullEx 接口笔记 |

```bash
go test ./...
go vet ./...
```

仓库历史已经跟踪部分数据库及备份。日常开发使用独立数据目录，提交前检查 Git diff；`.gitignore` 只对未跟踪文件生效。

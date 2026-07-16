# quick_match

语言：[English](README.md)

`quick_match` 是一个 Go 语言交易撮合系统，当前更贴近连续竞价资产的撮合和账户余额结算场景。项目按 `order`、`match`、`settle`
三类进程拆分：下单入口统一接入，撮合按 symbol 拆进程，结算异步消费成交结果。

## 适用边界

当前实现可以作为连续竞价撮合、撮合引擎学习或内部撮合服务原型使用。它已经覆盖单 symbol 内存订单簿、价格优先/时间优先撮合、限价/市价单、常见
time-in-force、订单资金冻结、成交资金 mutation、手续费计算、Kafka outbox 和幂等结算。

它不应直接描述为完整证券或股票市场系统。代码中尚未实现证券市场通常需要的交易日历、开盘/收盘完整交易阶段、集合竞价正式撮合流程、涨跌停规则来源、证券持仓和可卖数量校验、T+1/T+2
交收、公司行为、监管报送、经纪商/交易所席位和清算会员等业务语义。若用于股票或证券场景，需要在现有撮合核心之外补齐这些市场规则、风控、清算和合规模块。

## 主要功能

- **统一下单入口**：`quick_match order` 通过 gRPC 暴露下单、撤单、改单接口。
- **异步订单流**：订单校验后优先写入 Kafka，再由异步路径持久化到 PostgreSQL。
- **单 symbol 撮合**：每个 `quick_match match --symbol` 进程只维护一个内存 order book。
- **价格优先、时间优先**：买盘高价优先、卖盘低价优先；同价位当前按订单 ID 升序保持确定性。
- **纯内存撮合核心**：`internal/matchcore` 不依赖数据库、网络、日志或墙钟时间。
- **可靠成交交付**：match result 写入 outbox，并通过 Kafka 发布；发布失败可重试。
- **异步资金结算**：`quick_match settle --symbol` 消费成交结果，按 deal ID 幂等执行资金 mutation。
- **整数定点数**：价格、数量、成交金额计算不使用浮点数；成交金额使用大整数边界。
- **运行时健壮性**：命令入口带 panic recovery、优雅关闭、稳定日志字段和外部依赖失败处理。
- **容器化部署**：提供 Dockerfile、Compose 和 `deploy.sh`，支持一次部署多个 symbol 的 match/settle。

## 架构概览

![quick_match 架构图](architecture.png)

运行约束：

- `order` 是所有 symbol 的统一入口，不按 symbol 拆进程。
- `match` 每个进程只处理一个 symbol；同一个 symbol 不应有多个 active match 进程同时处理订单流。
- `settle` 每个进程只处理一个 symbol；资金变更通过 `processed_settlements.deal_id` 幂等。
- PostgreSQL 是订单、成交、资金最终状态的 source of truth。
- Kafka 消息允许重复，不允许静默丢失；consumer 只能在业务处理成功后提交 offset。
- Redis 只用于限频、缓存和可重建辅助状态，不作为最终账务依据。

## 目录说明

| 路径                                        | 说明                                                  |
|-------------------------------------------|-----------------------------------------------------|
| `api/`                                    | protobuf 定义和生成的 Go gRPC 绑定代码。修改 API 以 `.proto` 为源头。 |
| `cmd/`                                    | Cobra 命令和运行时依赖组装。                                   |
| `config/`                                 | 基于 Viper 的配置加载。                                     |
| `internal/matchcore/`                     | 纯内存撮合引擎和订单簿逻辑。                                      |
| `internal/order/`                         | 下单校验、标准化和消息提交核心。                                    |
| `internal/matchservice/`                  | Kafka 订单消费、撮合处理、outbox 和发布流程。                       |
| `internal/settle/`                        | 纯结算计划生成。                                            |
| `internal/settlepersist/`                 | 资金变更和结算幂等持久化。                                       |
| `internal/kafkamq/`、`internal/messaging/` | Kafka 适配器和消息契约。                                     |
| `model/`                                  | GORM 持久化模型和迁移入口。                                    |
| `deploy/`                                 | 本地压测和部署辅助文件。                                        |

## 环境要求

- Go `1.24` 或兼容工具链。
- Docker 和 Docker Compose，用于本地依赖和容器部署。
- PostgreSQL、Kafka、Redis。使用 `deploy.sh` 时会由 Compose 启动本地依赖。

## 配置文件

仓库提供两个样例文件：

- [config/config.example.yaml](config/config.example.yaml)：`quick_match --config` 使用的 CLI 配置样例。当前只读取全局
  `log_level`。
- [.env.example](.env.example)：Docker Compose 和 `deploy.sh` 使用的环境变量样例。

本地部署可复制 `.env.example` 为 `.env` 后调整：

```sh
cp .env.example .env
```

服务运行参数，例如 DB、Kafka、Redis、symbol 和端口，目前通过命令行 flags 或 Compose 环境变量传入，不从 `config.yaml` 读取。

## 快速开始

查看命令：

```sh
go run . --help
go run . order --help
go run . match --help
go run . settle --help
go run . migrate --help
```

运行测试：

```sh
go test ./...
go test ./internal/matchcore -bench=.
go test ./internal/order -bench=.
go test ./internal/settle ./internal/settlepersist -bench=.
```

已有 symbol 配置的数据库可以直接部署，`deploy.sh` 会从 `symbols` 表读取 symbol 列表：

```sh
./deploy.sh up
./deploy.sh ps
./deploy.sh logs
./deploy.sh down
```

`deploy.sh` 会生成 `.deploy/docker-compose.symbols.yaml`，并和 `docker_compose.yaml` 合并运行。默认部署内容：

- `postgres`
- `redis`
- `kafka`
- `migrate`
- `order`
- 每个 symbol 一组 `match_<symbol>` 和 `settle_<symbol>`
- 可选 `symbol_seed`，仅在 `SEED_SYMBOLS=true` 时生成

默认情况下，`deploy.sh` 会先启动 PostgreSQL/Kafka/Redis，运行 `migrate`，再从数据库 `symbols` 表查询 `status = 'TRADING'` 的
symbol 列表，并据此生成 match/settle 服务。

如果是本地空库 bootstrap，可以显式覆盖 `SYMBOLS` 并开启 seed；seed 只插入缺失 symbol，已有配置不覆盖：

```sh
SYMBOLS=ABC-USD,XYZ-USD SEED_SYMBOLS=true ./deploy.sh up
```

## 命令手册

### 数据库迁移

```sh
quick_match migrate \
  --db-driver postgres \
  --db-dsn "host=postgres user=quick_match password=quick_match dbname=quick_match port=5432 sslmode=disable TimeZone=UTC"
```

`migrate` 执行 `model.AutoMigrate`，Compose 中业务服务会等待该命令成功后再启动。

### Order 服务

```sh
quick_match order \
  --grpc-addr 0.0.0.0:50051 \
  --kafka-brokers kafka:9092 \
  --db-driver postgres \
  --db-dsn "host=postgres user=quick_match password=quick_match dbname=quick_match port=5432 sslmode=disable TimeZone=UTC" \
  --redis-addr redis:6379 \
  --rate-limit-tps 0 \
  --snowflake-node-id 1
```

常用参数：

| 参数                    | 说明                                 |
|-----------------------|------------------------------------|
| `--grpc-addr`         | gRPC 监听地址。为空时只运行 skeleton。         |
| `--kafka-brokers`     | Kafka broker 列表，逗号分隔。              |
| `--db-driver`         | `postgres` 或 `sqlite`。             |
| `--db-dsn`            | 数据库 DSN。                           |
| `--redis-addr`        | Redis 地址，启用限频时必填。                  |
| `--rate-limit-tps`    | 全局 order TPS 限制；`0` 表示关闭 Redis 限频。 |
| `--snowflake-node-id` | 订单 ID 节点 ID。                       |

gRPC API 定义在 [api/order/v1/order.proto](api/order/v1/order.proto)，当前包含：

- `SubmitLimitOrder`
- `CancelOrder`
- `AmendLimitOrder`

### Match 服务

```sh
quick_match match \
  --symbol ABC-USD \
  --kafka-brokers kafka:9092 \
  --db-driver postgres \
  --db-dsn "host=postgres user=quick_match password=quick_match dbname=quick_match port=5432 sslmode=disable TimeZone=UTC" \
  --snowflake-node-id 1000
```

注意：

- `--symbol` 必填。
- 一个进程只维护一个 symbol 的 order book。
- 多 symbol 部署时启动多个进程或容器。
- `--snowflake-node-id` 应避免和其他生成成交 ID 的 match 进程冲突。

### Settle 服务

```sh
quick_match settle \
  --symbol ABC-USD \
  --kafka-brokers kafka:9092 \
  --db-driver postgres \
  --db-dsn "host=postgres user=quick_match password=quick_match dbname=quick_match port=5432 sslmode=disable TimeZone=UTC"
```

注意：

- `--symbol` 必填。
- 每个 settle 进程只应用当前 symbol 的成交结果。
- 重复消费依赖 DB 幂等记录防止重复扣款或入账。

## Docker 和 Compose

构建镜像：

```sh
VERSION="$(date -u +%Y%m%d%H%M%S)"
docker build -t "quick_match:${VERSION}" .
```

指定版本部署：

```sh
./deploy.sh --version "${VERSION}" up
./deploy.sh --version 20260716184630 --no-build up
VERSION=20260716184630 ./deploy.sh up
```

渲染部署配置：

```sh
./deploy.sh render
./deploy.sh config
SYMBOLS=ABC-USD,XYZ-USD,DEF-USD ./deploy.sh config
```

`render` 和 `config` 默认也会查询数据库。没有可用数据库时，可以像上面一样临时设置 `SYMBOLS` 做离线渲染。

常用环境变量：

| 变量                     | 默认值                     | 说明                                                                 |
|------------------------|-------------------------|--------------------------------------------------------------------|
| `SYMBOLS`              | 空                       | 可选 symbol 覆盖；为空时从数据库 `symbols` 表查询。                                |
| `SYMBOL_STATUS_FILTER` | `TRADING`               | 从数据库查询 symbol 时使用的状态过滤，逗号分隔；`all` 表示不过滤。                           |
| `IMAGE_NAME`           | `quick_match`           | 未显式设置 `QUICK_MATCH_IMAGE` 时使用的镜像名。                                 |
| `VERSION`              | `local`                 | 未显式设置 `QUICK_MATCH_IMAGE` 时使用的镜像 tag；CI 默认使用 UTC 时间戳。              |
| `QUICK_MATCH_IMAGE`    | 空                       | 精确指定业务服务镜像；设置后优先于 `IMAGE_NAME:VERSION`。                            |
| `BUILD_IMAGE`          | `true`                  | `up`/`restart` 时是否构建业务镜像；部署已有镜像 tag 时可设为 `false` 或使用 `--no-build`。 |
| `KAFKA_BROKERS`        | `kafka:9092`            | 容器内 Kafka broker 地址。                                               |
| `DB_DRIVER`            | `postgres`              | 数据库驱动。                                                             |
| `DB_DSN`               | 本地 Compose Postgres DSN | 数据库连接串。                                                            |
| `LOG_LEVEL`            | `info`                  | 日志级别。                                                              |
| `MATCH_NODE_ID_START`  | `1000`                  | 多 symbol match 节点 ID 起始值。                                          |
| `SEED_SYMBOLS`         | `false`                 | 是否为显式 `SYMBOLS` 覆盖生成并执行 symbol seed SQL。                           |
| `SYMBOL_PRICE_SCALE`   | `2`                     | seed symbol 价格精度。                                                  |
| `SYMBOL_QTY_SCALE`     | `8`                     | seed symbol 数量精度。                                                  |
| `SYMBOL_TICK_SIZE`     | `1`                     | seed symbol tick size。                                             |
| `SYMBOL_LOT_SIZE`      | `1`                     | seed symbol lot size。                                              |

## 订单行为

支持的 time-in-force：

- `GTC`：默认策略。未完全成交的限价单剩余数量进入 order book。
- `IOC`：立即成交可成交部分，剩余数量过期。
- `FOK`：必须全量成交，否则整单过期且不修改 order book。
- `GTD`：需要 `expires_at_millis`，过期订单直接过期。

其他规则：

- `post_only=true` 只能用于限价单；如果会立即成交，订单直接过期。
- symbol 规则控制价格精度、数量精度、tick size、lot size、数量上下限和 notional 上下限。
- 金额、价格和数量使用整数定点数，不使用浮点数。
- 自成交防护支持 cancel taker、cancel maker、cancel both。

## 可靠性原则

- match result 必须先进入可靠发布或重试路径，再认为撮合输出已交付。
- Kafka producer 使用 all replicas ack 和重试策略。
- Kafka consumer 禁用自动提交，业务成功后再提交 offset。
- 无法处理的毒消息写入 dead letter。
- order 以 `order_id` 幂等，match result 和 settlement 以 `deal_id` 幂等。
- PostgreSQL 失败时不能确认最终业务状态。
- Redis 失败只能影响缓存或限频，不能影响最终订单、成交、资金正确性。

## 性能基线

核心 benchmark 当前满足第一阶段目标：

| 模块             |            目标 | 当前核心 benchmark 结论            |
|----------------|--------------:|------------------------------|
| match core     | `100000 TPS+` | 纯内存主要实时路径高于目标。               |
| order core     |  `50000 TPS+` | 纯内存下单核心路径高于目标。               |
| settle persist |   `2000 TPS+` | SQLite 内存事务资金 mutation 高于目标。 |

这些结果不代表真实 Kafka、PostgreSQL、Redis 和 gRPC 端到端吞吐。复测时可运行：

```sh
go test ./internal/matchcore -bench=. -benchmem
go test ./internal/order -bench=. -benchmem
go test ./internal/settle ./internal/settlepersist -bench=. -benchmem
```

## 文档导航

- [deploy/loadtest/README.md](deploy/loadtest/README.md)：本地端到端压测环境。

## 许可证

本项目使用 [Apache License 2.0](LICENSE) 开源许可证。

## 开发约定

- `internal/matchcore` 保持纯净、确定性，不引入 I/O、日志、持久化或墙钟时间。
- 修改价格优先、时间优先行为时，需要同步更新同价插入、恢复排序、crossing orders 的测试和 benchmark。
- Kafka、PostgreSQL、Redis 都按可能失败处理，服务层改动必须保留幂等、重试和 outbox 语义。
- API 变更以 `.proto` 为源头，不手写生成的 `*.pb.go`。
- 不新增全局可变状态，除非它属于运行时组装并有清晰生命周期。

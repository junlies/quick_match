# 压测报告

## 目标判定

| 模块 | 目标 TPS | 实测 TPS | 是否达标 |
| --- | ---: | ---: | --- |
| order | 50000 | | |
| match | 100000 | | |
| settle | 2000 | | |

## 延迟

| 模块 | P50 | P95 | P99 |
| --- | ---: | ---: | ---: |
| order | | | |
| match | | | |
| settle | | | |

## 错误和拒绝

| 类型 | 数量 | 占比 |
| --- | ---: | ---: |
| error | | |
| validation_reject | | |
| risk_reject | | |
| rate_limited | | |

## Kafka、DB、Redis

| 指标 | 数值 |
| --- | ---: |
| Kafka lag | |
| DB write latency P99 | |
| Redis limit hits | |

## 运行时资源

| 模块 | CPU | RSS | goroutine | GC P99 |
| --- | ---: | ---: | ---: | ---: |
| order | | | | |
| match | | | | |
| settle | | | | |

## 历史基线对比

| 指标 | 当前 | 基线 | 回退 |
| --- | ---: | ---: | --- |
| order TPS | | | |
| match TPS | | | |
| settle TPS | | | |
| P99 latency | | | |

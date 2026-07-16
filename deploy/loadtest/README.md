# 本地端到端压测环境

启动依赖并运行当前基准：

```sh
sh deploy/loadtest/run.sh
```

环境包含 Kafka、PostgreSQL 和 Redis。`loadtest.yaml` 定义多用户、多 symbol 以及下单、撤单、改单比例。

后续 gRPC 压测 client 应读取该配置，输出标准压测报告并采集 metrics、Kafka lag、DB 延迟和运行时资源。

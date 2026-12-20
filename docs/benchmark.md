# FlashBuy · 压测与核账

以下记录来自开发期间的单机历史实验。Go 压测客户端通过本机 httptest 访问 Gin，使用隔离的 MySQL、Redis 和 RabbitMQ。没有经过公网、浏览器或模型。不同实验对应不同开发阶段，不能拼接为一次端到端性能承诺。

## 突发流量

[关键日志摘录](reports/peak-summary.txt) · [测试代码](../internal/app/peak_test.go)

| 并发客户端 | 总请求 | 库存 | HTTP 请求/s | P99 | 核对订单 | 售罄 |
|---:|---:|---:|---:|---:|---:|---:|
|100|50,000|500|18,050|10.00 ms|500|49,500|
|300|50,000|500|22,178|29.00 ms|500|49,500|
|500|50,000|500|22,187|39.00 ms|500|49,500|

实验放开手动入口限流，500 个并发客户端循环完成 50,000 次请求。最后一轮 HTTP 阶段耗时 2.2536 秒，响应结束时还有 453 条 pending，直到完成核账共 7.283 秒。核对不同用户订单数、Redis 与 MySQL 剩余库存。大多数请求快速售罄，不能将请求速率当作订单写入速率。

## 同步与异步

固定 100 并发、2,000 次请求、2,000 件库存。实验专用 /control 在请求内提交事务，业务接口返回排队结果后由后台完成落单。各三轮 HTTP P99 的中位数分别为 2,630.022 ms 与 11.000 ms。异步组核账完成约需 23 秒，同步组约 16–17 秒。此阶段换来了较短的请求等待时间，同时留下了消费积压。

## 消费积压

[逐条消费日志](reports/consume-single.txt) · [批量消费日志](reports/consume-batch.txt) · [测试代码](../internal/app/steady_test.go)

| 150 笔/s × 12 秒 | 停压时 Redis pending | 停压后清空耗时 | 核对订单 |
|---|---:|---:|---:|
| 单条处理 |640|6.506 s|1,800|
| 最多 50 条聚合 |16|0.216 s|1,800|

pending 降幅为 (640 − 16) / 640 = 97.5%。它统计尚未完成处理的记录，包含可能等待投递、消费或清理的数据，与 RabbitMQ ready 数量不同。只覆盖短时负载，不能据此确定长期稳定容量。

## 本地复现

需要 Go 1.27、Docker Compose v2。在空闲的实验环境中依次执行。实验会写入隔离卷，勿使用业务数据库。当前代码已包含批量消费，重跑早期突发实验的结果可能变化。

```powershell
docker compose -f compose.lab.yaml up -d --wait
go test -tags lab -count=1 -v -run '^TestPeak$' ./internal/app
$env:FLASHBUY_LAB_SINGLE='1'
go test -tags lab -count=1 -v -run '^TestSustained$' ./internal/app
Remove-Item Env:FLASHBUY_LAB_SINGLE
go test -tags lab -count=1 -v -run '^TestSustained$' ./internal/app
docker compose -f compose.lab.yaml stop
```

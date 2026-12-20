<div align="center">

# FlashBuy

**用一句话预约，或在开场时手动抢购。两种入口竞争同一份库存。**

![Go](https://img.shields.io/badge/Go-1.27-007D9C?logo=go&logoColor=white)
![Vue](https://img.shields.io/badge/Vue-3-247B58?logo=vuedotjs&logoColor=white)
![Redis](https://img.shields.io/badge/Redis-7.4-A62D22?logo=redis&logoColor=white)
![MySQL](https://img.shields.io/badge/MySQL-8.4-275875?logo=mysql&logoColor=white)
![RabbitMQ](https://img.shields.io/badge/RabbitMQ-4.1-B74A00?logo=rabbitmq&logoColor=white)

[快速运行](#快速运行) · [双窗口演示](docs/quickstart.md) · [架构设计](docs/design.md) · [接口手册](docs/api.md) · [压测记录](docs/benchmark.md)

</div>

![FlashBuy 商品广场，展示商品、活动价格和开抢状态](docs/images/store.jpg)

## 快速运行

安装 Docker 和 Compose v2，在项目根目录执行以下命令。镜像构建会编译 Go 服务并嵌入仓库中的 Vue 构建产物。

```bash
docker compose up -d --build --wait
```

打开 [本机商城](http://127.0.0.1:8090)，注册账号，选择在售商品手动抢购。首次启动自动建表并初始化 18 款商品及示例场次。使用 `docker compose stop` 停止，数据卷保留。

**Windows 快速演示**　在 PowerShell 执行 `./demo.ps1` 即可启动服务、生成两个随机账号和两场活动。无需自行建场。详见[一分钟上手](docs/quickstart.md)。

**可选 AI 预约**　在启动前设置环境变量 `OPENCODE_API_KEY`。未配置时手动交易仍可用。模型会收到用户输入和候选商品、场次信息，请勿输入敏感信息。仅供本地演示，Compose 使用开发凭证，支付为模拟。

## 两个入口，一条交易链路

> “办公室用，帮我看看 300 元以内的静音无线键盘，明晚有场次吗？”

模型通过 Function Calling 提取品类、价格和时间。Go 校验参数并按需构建 MySQL 查询，用户核对场次后才生成任务。到点执行时不再等待模型。

```mermaid
flowchart LR
  A[自然语言] --> B[工具查询与用户确认]
  B --> C[MySQL 预约任务]
  C --> D[Redis ZSet 调度]
  D --> E[Go Worker Pool]
  E --> F[Lua 查重与预扣]
  G[手动抢购] --> F
  F --> H[Redis pending]
  H --> I[RabbitMQ]
  I --> J[MySQL 批量落单]
  J --> K[模拟支付]
  J --> L[取消或超时关闭]
  L --> M[事务回补与 Redis 去重]
```

| 设计问题 | 实现与边界 |
| --- | --- |
| 模型给错参数怎么办 | 工具参数白名单、候选场次校验、二次确认。每用户 Redis 令牌桶，每次请求最多 4 轮，整体限时 35 秒 |
| 领取预约后进程退出怎么办 | Lua 原子领取，处理租约与 MySQL 补偿扫描恢复任务。调度不承诺严格先到先得 |
| 如何防超卖和重复下单 | Redis 原子预扣与用户集合查重，MySQL 条件扣减与用户、场次联合唯一索引兜底 |
| 如何处理写入积压 | RabbitMQ 异步投递，最多 50 条或 50 ms 聚合，按场次提交事务。未完成记录指数退避重投 |
| 关单时如何避免多补库存 | 条件更新裁决订单状态，事务恢复数据库库存并登记回补，Redis 按订单号幂等处理 |

<details><summary>查看商品详情与场次选择截图</summary>

![商品详情与场次入口](docs/images/sale.jpg)

</details>

## 本机实验结果

| 历史实验 | 观测值 | 口径 |
| --- | ---: | --- |
| 500 并发，50,000 次请求竞争 500 件 | **22,187 请求/s · P99 39 ms** | 500 单，49,500 次售罄，实验关闭手动入口限流 |
| 100 并发，2,000 件全部成交 | **P99 2.63 s → 11 ms** | 同步落库与异步受理各三轮的中位数 |
| 150 笔/s 持续 12 秒 | **640 → 16** | 停止施压时的 Redis 待处理记录，减少 97.5% |

接口响应包含售罄或排队结果，不能据此推算每秒成功落库订单数。三组数据来自不同历史实验。默认手动入口限流 300 次/s，突发 100。[查看实验条件、原始记录与复现方法](docs/benchmark.md)。

## 开发导航

| 路径 | 内容 |
| --- | --- |
| [cmd/server](cmd/server) · [internal/app](internal/app) | Gin 路由、助手工作流、调度与交易 |
| [internal/catalog](internal/catalog) · [internal/model](internal/model) · [internal/account](internal/account) | 商品与场次、数据模型、认证 |
| [frontend/src](frontend/src) | Vue 3 商城、预约、订单和管理界面 |
| [scripts](scripts) | 授权、隔离实验和浏览器验收 |

本地运行单元测试用 `go test ./...`。改动 Vue 源码后执行 `npm --prefix frontend ci` 和 `npm --prefix frontend run build`，将更新的 `internal/app/web` 一起提交，再重新构建镜像。

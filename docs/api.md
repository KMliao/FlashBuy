# HTTP 接口

本机地址为 `http://127.0.0.1:8090`。POST 使用 `application/x-www-form-urlencoded`，响应为 JSON。登录态使用 `Authorization: Bearer <token>`。金额单位分，场次时间为 Unix 毫秒。

| 方法 | 路径 | 权限 | 表单或路径参数 | 结果 |
|---|---|---|---|---|
| GET | /catalog | 公开 | 无 | 商品、有效场次、库存快照 |
| GET | /products/:sku | 公开 | 例如 buds | 商品详情 |
| POST | /register | 公开 | name、password | 注册并返回 token 和 user |
| POST | /login | 公开 | name、password | 返回 token 和 user |
| GET | /api/state | 登录 | 无 | 当前用户、任务、订单、活动、库存 |
| POST | /api/logout | 登录 | 无 | 撤销当前令牌 |
| POST | /api/create | 管理员 | product 为 SKU、stock 为 1–10000、delay 为 0–86400 秒 | 发布场次 |
| POST | /api/chat | 登录 | text，可选 reset=1 | 追问或返回待确认 draft |
| POST | /api/confirm | 登录 | draft 原始字符串 | 确认预约 |
| POST | /api/cancel | 登录 | id 为任务 ID | 取消未领取预约 |
| POST | /api/buy | 登录 | id 为场次 ID | 抢购受理或业务提示 |
| POST | /api/pay | 登录 | id 为订单 ID | 模拟支付 |
| POST | /api/close | 登录 | id 为订单 ID | 关闭本人待支付订单 |

## 从抢购到查单

```bash
curl -s http://127.0.0.1:8090/catalog
curl -s -X POST http://127.0.0.1:8090/api/buy -H "Authorization: Bearer $TOKEN" -d "id=$SALE_ID"
curl -s http://127.0.0.1:8090/api/state -H "Authorization: Bearer $TOKEN"
```

将登录响应的 token 和正在售卖的活动 ID 分别放入 TOKEN、SALE_ID。抢购 HTTP 200 可能返回「排队处理中」「尚未开始」或售罄等业务消息。请在 state 的 orders 中按 Aid 核查最终订单。

错误响应使用 `{"error":"说明"}`。常见状态码包括 400 参数或状态冲突、401 登录失效、403 无权限、404 未找到商品、429 请求过快、503 服务不可用。

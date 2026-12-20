package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"io"
	"net/http"
	"os"

	"strings"
	"time"
)

type M = map[string]any

const zenEndpoint = "https://opencode.ai/inference/go/openai/v1/chat/completions"
const zenModel = "deepseek-v4.1-flash"

func mode() string {
	if os.Getenv("OPENCODE_API_KEY") != "" {
		return "OpenCode Go · DeepSeek V4.1 Flash · 中等思考"
	}
	if os.Getenv("LLM_KEY") != "" && os.Getenv("LLM_URL") != "" && os.Getenv("LLM_MODEL") != "" {
		return "大模型 · 工具调用"
	}
	return ""
}
func chat(c *gin.Context) {
	u := uid(c)
	q := strings.TrimSpace(c.PostForm("text"))
	if q == "" || len(q) > 1200 {
		fail(c, "请输入简短的预约需求")
		return
	}
	sk := fmt.Sprintf("dialog:%d", u)
	history, _ := r.Get(ctx, sk).Result()
	if c.PostForm("reset") == "1" {
		history = ""
	}
	input := history + "\n用户：" + q
	if mode() == "" {
		c.JSON(503, M{"error": "预约助手未配置，可在开抢后手动抢购"})
		return
	}
	sessionKey := sk + ":session"
	session, _ := r.Get(ctx, sessionKey).Result()
	if session == "" || history == "" {
		session = rand.Text()
	}
	r.Set(ctx, sessionKey, session, 10*time.Minute)
	d, msg, e := callModel(c.Request.Context(), input, futureActivities, session, u)
	if e != nil {
		switch e.Error() {
		case "model HTTP 402":
			fail(c, "OpenCode Go 未授权本次请求，请核对订阅。")
		case "model HTTP 429":
			fail(c, "模型额度或请求频率受限，请稍后重试。")
		case "model HTTP 401", "model HTTP 403":
			fail(c, "模型密钥无效或无权限。")
		default:
			fail(c, "模型调用失败，请检查网络和模型配置")
		}
		return
	}

	r.Del(ctx, draftKey(u))
	if len([]rune(input)) > 1500 {
		input = "用户：" + q
	}
	if d.Aid == 0 {
		r.Set(ctx, sk, input+"\n助手："+msg, 10*time.Minute)
		c.JSON(200, M{"message": msg})
		return
	}
	var a Activity
	if db.WithContext(c.Request.Context()).Where("id = ? AND `start` > ?", d.Aid, now()).First(&a).Error == nil {
		b, _ := json.Marshal(d)
		if r.Set(ctx, draftKey(u), b, 5*time.Minute).Err() != nil {
			fail(c, "保存方案失败")
			return
		}
		r.Del(ctx, sk)
		c.JSON(200, M{"message": fmt.Sprintf("场次 #%d · %s · %s 开抢 · ¥%.2f，请核对后确认", a.ID, a.Product, time.UnixMilli(a.Start).Format("01-02 15:04:05"), float64(a.Price)/100), "draft": string(b)})
		return
	}
	fail(c, "没有匹配的待开抢活动")
}

func tool(name, desc string, props M, required []string) M {
	return M{"type": "function", "function": M{"name": name, "description": desc, "parameters": M{"type": "object", "properties": props, "required": required}}}
}
func callModel(parent context.Context, input string, lookup func(context.Context, activityFilter) ([]Activity, error), session string, u uint) (Draft, string, error) {
	deadline, cancel := context.WithTimeout(parent, 35*time.Second)
	defer cancel()
	tools := reservationTools()
	msgs := []M{{"role": "system", "content": "你是预约助手。当前时间" + time.Now().Format(time.RFC3339) + "。明确指定场次编号则用 Aid 直查 list_activities，否则先 search_products 提取结构化属性查商品，只有剩余描述才用 terms，不推测品牌或颜色。用户明确要求换一批商品时只传 next=true。再用返回的商品 id 组成 product_ids 调 list_activities。两个工具都按用户要求传价格范围和时间窗口[from,until)，金额均用分。more=true 表示有更多结果，需缩小条件或追问。无结果可放宽关键词，但不能忽略用户要求。场次价格由服务端展示，无需询问用户出价。若场次不明确则用中文追问。仅明确匹配才调用 propose，禁止擅自选场次或宣称已预约。"}, {"role": "user", "content": input}}
	listed := map[uint]bool{}
	for i := 0; i < 4; i++ {
		endpoint, apiKey := os.Getenv("LLM_URL"), os.Getenv("LLM_KEY")
		payload := M{"model": os.Getenv("LLM_MODEL"), "messages": msgs, "tools": tools}
		if k := os.Getenv("OPENCODE_API_KEY"); k != "" {
			endpoint, apiKey = zenEndpoint, k
			payload["model"] = zenModel
			payload["reasoning_effort"] = "medium"
			payload["thinking"] = M{"type": "enabled"}
		}
		body, _ := json.Marshal(payload)
		req, e := http.NewRequestWithContext(deadline, "POST", endpoint, bytes.NewReader(body))
		if e != nil {
			return Draft{}, "", e
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "FlashBuy-Reservation-Assistant/1.0")
		req.Header.Set("x-opencode-session", session)
		req.Header.Set("Authorization", "Bearer "+apiKey)
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			return Draft{}, "", e
		}
		var result struct {
			Choices []struct {
				Message struct {
					Reasoning string `json:"reasoning_content"`
					Content   string
					Calls     []struct {
						ID       string `json:"id"`
						Type     string `json:"type"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				}
			}
		}
		e = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result)
		resp.Body.Close()
		if resp.StatusCode != 200 || e != nil || len(result.Choices) == 0 {
			return Draft{}, "", fmt.Errorf("model HTTP %d", resp.StatusCode)
		}
		m := result.Choices[0].Message
		if len(m.Calls) == 0 {
			return Draft{}, m.Content, nil
		}
		reply := M{"role": "assistant", "content": m.Content, "tool_calls": m.Calls}
		if m.Reasoning != "" {
			reply["reasoning_content"] = m.Reasoning
		}
		msgs = append(msgs, reply)
		if len(m.Calls) > 4 {
			return Draft{}, "请缩小商品或时间范围。", nil
		}
		newIDs := map[uint]bool{}
		for _, call := range m.Calls {
			output := "unsupported"
			switch call.Function.Name {
			case "search_products":
				output = searchProducts(deadline, fmt.Sprintf("search:%d:%s", u, session), call.Function.Arguments)
			case "list_activities":
				var f activityFilter
				if !decodeArgs(call.Function.Arguments, &f) || !f.valid() {
					output = "请检查 商品编号 和时间范围"
					break
				}
				sales, err := lookup(deadline, f)
				if err != nil {
					output = "活动查询失败，请检查 商品编号 或稍后再试"
					break
				}
				rows := []M{}
				for j, a := range sales {
					if j < resultLimit {
						newIDs[a.ID] = true
					}
					rows = append(rows, M{"Aid": a.ID, "product_id": a.ProductID, "product": a.Product, "price": a.Price, "start": time.UnixMilli(a.Start).Format(time.RFC3339)})
				}
				output = candidates(rows)
			case "propose":
				var d Draft
				if json.Unmarshal([]byte(call.Function.Arguments), &d) == nil && d.Aid > 0 && listed[d.Aid] {
					return d, "", nil
				}
				output = "请先查活动并检查参数"
			}
			msgs = append(msgs, M{"role": "tool", "tool_call_id": call.ID, "content": output})
		}
		for id := range newIDs {
			listed[id] = true
		}
	}
	return Draft{}, "调用次数已达上限，请重新描述需求。", nil
}

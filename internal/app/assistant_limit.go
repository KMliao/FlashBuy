package app

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

const (
	chatBurst    = 6
	chatInterval = 3 * time.Second
)

// One millisecond of elapsed Redis time earns one credit. A request costs
// chatInterval milliseconds of credit, so partial refills survive retries.
var takeChatToken = redis.NewScript(`
local key = KEYS[1]
local cost = tonumber(ARGV[1])
local capacity = cost * tonumber(ARGV[2])
local clock = redis.call('TIME')
local now = clock[1] * 1000 + math.floor(clock[2] / 1000)
local state = redis.call('HMGET', key, 'credit_ms', 'updated_ms')
local last = tonumber(state[2]) or now
local credit = math.min(capacity, (tonumber(state[1]) or capacity) + math.max(0, now - last))
if credit < cost then
    return cost - credit + math.max(0, last - now)
end
redis.call('HSET', key, 'credit_ms', credit - cost, 'updated_ms', math.max(last, now))
-- An idle bucket is full by the time its key expires.
redis.call('PEXPIRE', key, capacity + math.max(0, last - now))
return 0
`)

func limitAssistant(c *gin.Context) {
	key := "limit:chat:" + strconv.FormatUint(uint64(uid(c)), 10)
	waitMS, err := takeChatToken.Run(c.Request.Context(), r, []string{key}, chatInterval.Milliseconds(), chatBurst).Int64()
	if err != nil {
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, M{"error": "预约助手暂不可用，请稍后再试"})
		return
	}
	if waitMS > 0 {
		seconds := strconv.FormatInt((waitMS+999)/1000, 10)
		c.Header("Retry-After", seconds)
		c.AbortWithStatusJSON(http.StatusTooManyRequests, M{"error": "发送过于频繁，请在 " + seconds + " 秒后重试"})
	}
}

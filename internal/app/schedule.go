package app

import (
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"strconv"
	"time"
)

type Draft struct {
	Aid uint
}

func draftKey(u uint) string { return fmt.Sprintf("draft:%d", u) }
func confirm(c *gin.Context) {
	u := uid(c)
	var d Draft
	var a Activity
	raw, e := r.Get(ctx, draftKey(u)).Bytes()
	if e != nil || json.Unmarshal(raw, &d) != nil || string(raw) != c.PostForm("draft") || db.First(&a, d.Aid).Error != nil || a.Start <= now() {
		fail(c, "方案过期、已开抢，请重新选择")
		return
	}
	t := Task{UID: u, Aid: a.ID, Due: a.Start, Status: "已预约"}
	if db.Create(&t).Error != nil {
		fail(c, "该场已预约过或暂时无法保存")
		return
	}
	enqueue(t)
	r.Del(ctx, draftKey(u))
	c.JSON(200, gin.H{"message": "已预约，到点自动参与"})
}
func cancel(c *gin.Context) {
	n, e := strconv.ParseUint(c.PostForm("id"), 10, 64)
	if e != nil || n == 0 {
		fail(c, "无效任务")
		return
	}
	id := strconv.FormatUint(n, 10)
	res := db.Model(&Task{}).Where("id=? AND uid=? AND status=?", id, uid(c), "已预约").Update("status", "已取消")
	if res.Error != nil || res.RowsAffected != 1 {
		fail(c, "任务已领取或已取消")
		return
	}
	r.ZRem(ctx, "waiting", id)
	c.JSON(200, gin.H{"message": "已取消"})
}
func zrange(t int64, n int64) *redis.ZRangeBy {
	return &redis.ZRangeBy{Min: "-inf", Max: fmt.Sprint(t), Count: n}
}
func enqueue(t Task) {
	r.Eval(ctx, `if not redis.call('zscore','processing',ARGV[1]) then redis.call('zadd','waiting',ARGV[2],ARGV[1]) end return 1`, nil, t.ID, t.Due)
}

const claim = `
local expired=redis.call('zrangebyscore','processing','-inf',ARGV[1],'LIMIT',0,64)
for _,id in ipairs(expired) do
 redis.call('zrem','processing',id)
 redis.call('zadd','waiting',ARGV[1],id)
end
local ids=redis.call('zrangebyscore','waiting','-inf',ARGV[1],'LIMIT',0,ARGV[3])
for _,id in ipairs(ids) do
 redis.call('zrem','waiting',id)
 redis.call('zadd','processing',ARGV[2],id)
end
return ids`

func scheduler() {
	jobs := make(chan string, 64)
	for i := 0; i < 8; i++ {
		go func() {
			for id := range jobs {
				execute(id)
			}
		}()
	}
	var next int64
	for {
		t := now()
		if t >= next {
			var tasks []Task
			db.Where("status IN ?", []string{"已预约", "执行中"}).Find(&tasks)
			for _, task := range tasks {
				enqueue(task)
			}
			next = t + 5000
		}
		ids, _ := r.Eval(ctx, claim, nil, t, t+30000, cap(jobs)-len(jobs)).StringSlice()
		for _, id := range ids {
			jobs <- id
		}
		time.Sleep(100 * time.Millisecond)
	}
}
func execute(id string) {
	res := db.Model(&Task{}).Where("id=? AND status=? AND due<=?", id, "已预约", now()).Update("status", "执行中")
	if res.Error != nil {
		return
	}
	var t Task
	if db.Where("id=?", id).First(&t).Error != nil {
		return
	}
	if t.Status == "执行中" {
		s, e := buy(t.UID, t.Aid)
		if e != nil {
			return
		}
		if s == "排队处理中" || s == "已参与，请查看订单" {
			s = "已提交，查看订单"
		}
		if db.Model(&t).Where("status=?", "执行中").Update("status", s).Error != nil {
			return
		}
	}
	r.ZRem(ctx, "processing", id)
}

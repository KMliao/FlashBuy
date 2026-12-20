//go:build lab

package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/redis/go-redis/v9"
	"golang.org/x/time/rate"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// Run alone in compose.lab.yaml. The synchronous control reuses the same
// reservation and transaction, with no publisher until all controls finish.
func TestPeak(t *testing.T) {
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	var e error
	db, e = gorm.Open(mysql.Open("flash:flashlocal@tcp(127.0.0.1:23316)/flashbuy?parseTime=true"), dbConfig())
	check(e)
	check(migrateDB())
	pool, e := db.DB()
	check(e)
	pool.SetMaxOpenConns(32)
	pool.SetMaxIdleConns(32)
	r = redis.NewClient(&redis.Options{Addr: "127.0.0.1:26389"})
	brokerURL = "amqp://flash:flashlocal@127.0.0.1:25682/"
	conn, e := amqp.Dial(brokerURL)
	check(e)
	defer conn.Close()
	ch, e := conn.Channel()
	check(e)
	q, e := ch.QueueDeclare(queue, true, false, false, false, nil)
	check(e)
	pending := func() int64 { v, e := r.ZCard(ctx, "pending").Result(); check(e); return v }
	if q.Messages != 0 || q.Consumers != 0 || pending() != 0 {
		t.Fatal("lab not idle")
	}
	limit = rate.NewLimiter(rate.Inf, 1)
	app := router()
	app.POST("/control", auth, func(c *gin.Context) {
		a, e := strconv.Atoi(c.PostForm("id"))
		if e != nil {
			fail(c, "id")
			return
		}
		msg, e := buy(uid(c), uint(a))
		if e == nil && msg == "排队处理中" {
			e = settleBatch([]string{fmt.Sprintf("%d:%d", uid(c), a)})
		}
		if e != nil {
			fail(c, "control error")
			return
		}
		c.JSON(200, M{"message": msg})
	})
	srv := httptest.NewServer(app)
	defer srv.Close()
	client := http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{MaxIdleConns: 512, MaxIdleConnsPerHost: 512}}
	tokens := make([]string, 50000)
	for i := range tokens {
		tokens[i], e = accounts().Issue(User{ID: uint(i + 100000)})
		check(e)
	}
	run := func(path string, n, stock, workers int) {
		sale, e := store().Publish(ctx, "buds", stock, 0)
		check(e)
		activityCache.Store(sale.ID, sale)
		form := fmt.Sprintf("id=%d", sale.ID)
		costs := make([]int64, n)
		accepted := make([]bool, n)
		var wg sync.WaitGroup
		gate := make(chan struct{})
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-gate
				for i := w; i < n; i += workers {
					req, _ := http.NewRequest("POST", srv.URL+path, strings.NewReader(form))
					req.Header.Set("Authorization", "Bearer "+tokens[i])
					req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
					before := time.Now()
					resp, e := client.Do(req)
					if e != nil {
						continue
					}
					var m M
					err := json.NewDecoder(resp.Body).Decode(&m)
					resp.Body.Close()
					if err != nil || resp.StatusCode != 200 {
						continue
					}
					accepted[i] = m["message"] == "排队处理中"
					if accepted[i] || m["message"] == "已售罄" {
						costs[i] = time.Since(before).Microseconds()
					}
				}
			}()
		}
		start := time.Now()
		close(gate)
		wg.Wait()
		elapsed := time.Since(start)
		left := pending()
		t.Logf("path=%s aid=%d n=%d stock=%d clients=%d http=%.4fs rps=%.0f pending_at_http=%d", path, sale.ID, n, stock, workers, elapsed.Seconds(), float64(n)/elapsed.Seconds(), left)
		maxReady := 0
		for {
			q, e := ch.QueueInspect(queue)
			check(e)
			if q.Messages > maxReady {
				maxReady = q.Messages
			}
			p := pending()
			t.Logf("t=%.3f pending=%d ready=%d", time.Since(start).Seconds(), p, q.Messages)
			if p == 0 && q.Messages == 0 {
				break
			}
			if time.Since(start) > 3*time.Minute {
				t.Fatal("drain timeout")
			}
			time.Sleep(500 * time.Millisecond)
		}
		var orders []Order
		check(db.Where("aid=?", sale.ID).Find(&orders).Error)
		var a Activity
		check(db.First(&a, sale.ID).Error)
		stockLeft, e := r.Get(ctx, key(sale.ID)).Int()
		check(e)
		seen := map[uint]bool{}
		for _, o := range orders {
			if seen[o.UID] || o.Status != "待支付" || o.UID < 100000 || int(o.UID)-100000 >= n || !accepted[o.UID-100000] {
				t.Fatal("invalid order", o.ID)
			}
			seen[o.UID] = true
		}
		success := 0
		for i, v := range costs {
			if v <= 0 {
				t.Fatal("unexpected response", i)
			}
			if accepted[i] {
				success++
			}
		}
		if success != stock || len(seen) != stock || stockLeft != 0 || a.Stock != 0 {
			t.Fatal("reconciliation", success, len(seen), stockLeft, a.Stock)
		}
		sort.Slice(costs, func(i, j int) bool { return costs[i] < costs[j] })
		t.Logf("verified=%d soldout=%d p95=%.3fms p99=%.3fms ready_sample_max=%d checked=%.3fs", success, n-success, float64(costs[n*95/100-1])/1000, float64(costs[n*99/100-1])/1000, maxReady, time.Since(start).Seconds())
	}
	for i := 0; i < 3; i++ {
		run("/control", 2000, 2000, 100)
	}
	go broker()
	for i := 0; i < 3; i++ {
		run("/api/buy", 2000, 2000, 100)
	}
	for _, w := range []int{100, 300, 500} {
		run("/api/buy", 50000, 500, w)
	}
}

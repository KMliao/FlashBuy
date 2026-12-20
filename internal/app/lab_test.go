//go:build lab

package app

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/redis/go-redis/v9"
	"golang.org/x/time/rate"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLab(t *testing.T) {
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
	r = redis.NewClient(&redis.Options{Addr: "127.0.0.1:26389"})
	brokerURL = "amqp://flash:flashlocal@127.0.0.1:25682/"
	srv := httptest.NewServer(router())
	defer srv.Close()
	client := &http.Client{Timeout: 8 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: 512}}
	token := func(i int) string {
		s, _ := accounts().Issue(User{ID: uint(i), Admin: i == 1})
		return s
	}
	post := func(path, tok string, data url.Values) M {
		req, _ := http.NewRequest("POST", srv.URL+path, strings.NewReader(data.Encode()))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		resp, e := client.Do(req)
		if e != nil {
			return M{"error": e.Error()}
		}
		defer resp.Body.Close()
		var m M
		if json.NewDecoder(resp.Body).Decode(&m) != nil {
			return M{"error": "bad JSON"}
		}
		return m
	}
	createSale := func(stock, delay int) uint {
		m := post("/api/create", token(1), url.Values{"product": {"黑色手机 256G"}, "stock": {fmt.Sprint(stock)}, "delay": {fmt.Sprint(delay)}})
		if m["ID"] == nil {
			t.Fatal(m)
		}
		return uint(m["ID"].(float64))
	}
	wait := func(f func() bool) {
		t.Helper()
		end := time.Now().Add(65 * time.Second)
		for !f() {
			if time.Now().After(end) {
				t.Fatal("timeout")
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	count := func(a uint) int64 { var n int64; check(db.Model(&Order{}).Where("aid=?", a).Count(&n).Error); return n }
	verify := func(a uint, want int) {
		wait(func() bool { return count(a) == int64(want) && r.ZCard(ctx, "pending").Val() == 0 })
		var sale Activity
		check(db.First(&sale, a).Error)
		var n int64
		check(db.Model(&Order{}).Where("aid=? AND status IN ?", a, []string{"待支付", "已支付"}).Distinct("uid").Count(&n).Error)
		stock, e := r.Get(ctx, key(a)).Int()
		check(e)
		if n != int64(want) || sale.Stock != sale.Total-want || stock != sale.Stock {
			t.Fatalf("aid=%d users=%d db=%d redis=%d", a, n, sale.Stock, stock)
		}
	}
	a := createSale(1, 0)
	_, e = buy(1, a)
	check(e)
	if count(a) != 0 || r.ZCard(ctx, "pending").Val() != 1 {
		t.Fatal("pending before publisher")
	}
	var attempts atomic.Int32
	beforeAck = func() error {
		if attempts.Add(1) == 1 {
			return errors.New("lab: disconnect before ACK")
		}
		return nil
	}
	go broker()
	wait(func() bool { return attempts.Load() >= 2 })
	verify(a, 1)
	t.Log("publisher offline -> pending=1; post-commit disconnect -> redelivery, one order, stock=0")
	go scheduler()
	go expire()
	t.Setenv("LLM_KEY", "")
	t.Setenv("OPENCODE_API_KEY", "")
	if post("/api/chat", token(1), url.Values{"text": {"帮我预约黑色手机"}, "local": {"1"}})["error"] == nil {
		t.Fatal("missing key must not create draft")
	}
	a = createSale(2, 3)
	if post("/api/buy", token(1), url.Values{"id": {fmt.Sprint(a)}})["message"] != "尚未开始" {
		t.Fatal("early buy")
	}
	if post("/api/confirm", token(1), url.Values{"draft": {"invalid"}})["error"] == nil {
		t.Fatal("invalid draft")
	}
	for i := 1; i <= 2; i++ {
		tok := token(i)
		raw, _ := json.Marshal(Draft{Aid: a})
		check(r.Set(ctx, draftKey(uint(i)), raw, time.Minute).Err())
		m := post("/api/confirm", tok, url.Values{"draft": {string(raw)}})
		if m["error"] != nil {
			t.Fatal(m)
		}
		var task Task
		check(db.Where("uid=? and aid=?", i, a).First(&task).Error)
		if i == 2 {
			if post("/api/cancel", tok, url.Values{"id": {fmt.Sprint(task.ID)}})["error"] != nil {
				t.Fatal("cancel")
			}
		} else {
			check(r.ZRem(ctx, "waiting", task.ID).Err())
			check(r.ZAdd(ctx, "processing", redis.Z{Member: task.ID, Score: float64(task.Due + 100)}).Err())
		}
	}
	verify(a, 1)
	id := fmt.Sprintf("1:%d", a)
	if post("/api/pay", token(2), url.Values{"id": {id}})["error"] == nil {
		t.Fatal("ownership")
	}
	if post("/api/pay", token(1), url.Values{"id": {id}})["error"] != nil {
		t.Fatal("payment")
	}
	t.Log("draft, confirm, cancellation, expired lease recovery, payment ownership PASS")
	a = createSale(1, 0)
	_, e = buy(3, a)
	check(e)
	verify(a, 1)
	check(db.Model(&Order{}).Where("aid=?", a).Update("expires", now()-1).Error)
	wait(func() bool { return r.Get(ctx, key(a)).Val() == "1" })
	check(db.Model(&Order{}).Where("aid=?", a).Update("refund", true).Error)
	wait(func() bool {
		var o Order
		return db.Where("aid=?", a).First(&o).Error == nil && !o.Refund && o.Status == "已关闭"
	})
	if r.Get(ctx, key(a)).Val() != "1" {
		t.Fatal("duplicate refund")
	}
	t.Log("expiry + repeated refund PASS")

	a = createSale(20, 0)
	for i := 1; i <= 20; i++ {
		_, e = buy(uint(i), a)
		check(e)
	}
	verify(a, 20)
	deadline := now() + 200
	check(db.Model(&Order{}).Where("aid=?", a).Update("expires", deadline).Error)
	var race sync.WaitGroup
	for i := 1; i <= 20; i++ {
		race.Add(1)
		go func() {
			defer race.Done()
			time.Sleep(time.Until(time.UnixMilli(deadline + int64(i-10)*8)))
			post("/api/pay", token(i), url.Values{"id": {fmt.Sprintf("%d:%d", i, a)}})
		}()
	}
	race.Wait()
	var paid, closed int64
	wait(func() bool {
		check(db.Model(&Order{}).Where("aid=? and status=?", a, "已支付").Count(&paid).Error)
		check(db.Model(&Order{}).Where("aid=? and status=? and refund=0", a, "已关闭").Count(&closed).Error)
		return paid+closed == 20
	})
	var final Activity
	check(db.First(&final, a).Error)
	if paid == 0 || closed == 0 || int64(final.Stock) != closed || r.Get(ctx, key(a)).Val() != fmt.Sprint(closed) {
		t.Fatal("payment/expiry accounting")
	}
	t.Logf("deadline: paid=%d closed=%d returned=%d", paid, closed, final.Stock)
	for _, run := range []struct {
		name              string
		n, stock, workers int
		unlimited, same   bool
	}{{"default", 10000, 100, 100, false, false}, {"open-50", 10000, 100, 50, true, false}, {"open-100", 10000, 100, 100, true, false}, {"open-300", 10000, 100, 300, true, false}, {"open-500", 10000, 100, 500, true, false}, {"same-user", 100, 1, 100, true, true}, {"write-heavy", 1000, 1000, 100, true, false}} {
		if run.unlimited {
			limit = rate.NewLimiter(rate.Inf, 100)
		}
		a = createSale(run.stock, 0)
		tokens := make([]string, run.n)
		for i := range tokens {
			u := i + 1
			if run.same {
				u = 1
			}
			tokens[i] = token(u)
		}
		data := url.Values{"id": {fmt.Sprint(a)}}
		costs := make([]int64, run.n)
		results := make([]string, run.n)
		jobs := make(chan int)
		var wg sync.WaitGroup
		for w := 0; w < run.workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range jobs {
					start := time.Now()
					m := post("/api/buy", tokens[i], data)
					costs[i] = time.Since(start).Microseconds()
					if m["error"] != nil {
						results[i] = fmt.Sprint(m["error"])
					} else {
						results[i] = fmt.Sprint(m["message"])
					}
				}
			}()
		}
		start := time.Now()
		for i := range tokens {
			jobs <- i
		}
		close(jobs)
		wg.Wait()
		elapsed := time.Since(start)
		backlog := r.ZCard(ctx, "pending").Val()
		t.Logf("pending at HTTP completion=%d", backlog)
		hist := map[string]int{}
		for _, s := range results {
			hist[s]++
		}
		sort.Slice(costs, func(i, j int) bool { return costs[i] < costs[j] })
		t.Logf("%s n=%d concurrency=%d http=%.3fs rps=%.0f p95=%.3fms p99=%.3fms %v", run.name, run.n, run.workers, elapsed.Seconds(), float64(run.n)/elapsed.Seconds(), float64(costs[run.n*95/100-1])/1000, float64(costs[run.n*99/100-1])/1000, hist)
		if hist["排队处理中"] != run.stock || hist["排队处理中"]+hist["已售罄"]+hist["已参与，请查看订单"]+hist["请求过于频繁"] != run.n {
			t.Fatal(hist)
		}
		verify(a, run.stock)
		t.Logf("verified after %.3fs: distinct orders=%d, DB and Redis stock=0", time.Since(start).Seconds(), run.stock)
	}
}

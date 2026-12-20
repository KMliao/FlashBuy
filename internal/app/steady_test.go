//go:build lab

package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// Run alone. This open-loop producer does not slow down when responses slow down.
func TestSustained(t *testing.T) {
	var err error
	db, err = gorm.Open(mysql.Open("flash:flashlocal@tcp(127.0.0.1:23316)/flashbuy?parseTime=true"), dbConfig())
	if err != nil {
		t.Fatal(err)
	}
	if err = migrateDB(); err != nil {
		t.Fatal(err)
	}
	r = redis.NewClient(&redis.Options{Addr: "127.0.0.1:26389"})
	brokerURL = "amqp://flash:flashlocal@127.0.0.1:25682/"
	srv := httptest.NewServer(router())
	defer srv.Close()
	client := &http.Client{Timeout: 5 * time.Second}
	size := batchLimit
	if os.Getenv("FLASHBUY_LAB_SINGLE") == "1" {
		size = 1
	}
	t.Logf("consumer batch limit=%d", size)
	go runBroker(size)
	for _, stage := range []struct{ rps, seconds int }{{50, 30}, {150, 12}} {
		n := stage.rps * stage.seconds
		sale, e := store().Publish(ctx, "buds", n, 0)
		if e != nil {
			t.Fatal(e)
		}
		activityCache.Store(sale.ID, sale)
		tokens := make([]string, n)
		for i := range tokens {
			tokens[i], _ = accounts().Issue(User{ID: uint(50000 + i)})
		}
		costs := make([]int64, n)
		success := make([]bool, n)
		var wg sync.WaitGroup
		start := time.Now()
		samples := []int64{}
		for i := 0; i < n; i++ {
			time.Sleep(time.Until(start.Add(time.Second * time.Duration(i) / time.Duration(stage.rps))))
			if i%stage.rps == 0 {
				samples = append(samples, r.ZCard(ctx, "pending").Val())
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				req, _ := http.NewRequest("POST", srv.URL+"/api/buy", strings.NewReader(fmt.Sprintf("id=%d", sale.ID)))
				req.Header.Set("Authorization", "Bearer "+tokens[i])
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				before := time.Now()
				resp, e := client.Do(req)
				if e != nil {
					return
				}
				defer resp.Body.Close()
				var m M
				success[i] = json.NewDecoder(resp.Body).Decode(&m) == nil && m["message"] == "排队处理中"
				costs[i] = time.Since(before).Microseconds()
			}()
		}
		wg.Wait()
		elapsed := time.Since(start)
		for i, ok := range success {
			if !ok {
				t.Fatalf("request %d failed", i)
			}
		}
		sort.Slice(costs, func(i, j int) bool { return costs[i] < costs[j] })
		last, e := r.ZCard(ctx, "pending").Result()
		if e != nil {
			t.Fatal(e)
		}
		t.Logf("target=%d/s duration=%.3fs accepted=%d p95=%.3fms p99=%.3fms pending each second=%v at end=%d", stage.rps, elapsed.Seconds(), n, float64(costs[n*95/100-1])/1000, float64(costs[n*99/100-1])/1000, samples, last)
		for r.ZCard(ctx, "pending").Val() != 0 && time.Since(start) < elapsed+50*time.Second {
			time.Sleep(50 * time.Millisecond)
		}
		var a Activity
		var orders int64
		if db.First(&a, sale.ID).Error != nil || db.Model(&Order{}).Where("aid=? AND status=?", sale.ID, "待支付").Distinct("uid").Count(&orders).Error != nil || int(orders) != n || a.Stock != 0 || r.Get(ctx, key(a.ID)).Val() != "0" || r.ZCard(ctx, "pending").Val() != 0 {
			t.Fatalf("reconciliation failed: distinct=%d stock=%d", orders, a.Stock)
		}
		t.Logf("verified orders=%d elapsed=%.3fs drain=%.3fs", orders, time.Since(start).Seconds(), (time.Since(start) - elapsed).Seconds())
	}
}

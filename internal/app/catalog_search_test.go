//go:build lab

package app

import (
	"encoding/json"
	"flashbuy/internal/catalog"
	"fmt"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"testing"
	"time"
)

func TestCatalogSearch(t *testing.T) {
	oldDB, oldR := db, r
	defer func() { db, r = oldDB, oldR }()
	var err error
	db, err = gorm.Open(mysql.Open("flash:flashlocal@tcp(127.0.0.1:23316)/flashbuy?parseTime=true"), dbConfig())
	if err != nil {
		t.Fatal(err)
	}
	r = redis.NewClient(&redis.Options{Addr: "127.0.0.1:26389"})
	defer r.Close()
	for i := 0; i < 2; i++ {
		if err = migrateDB(); err != nil {
			t.Fatal(err)
		}
	}
	key := "search:test:" + time.Now().String()
	defer r.Del(ctx, key)
	query := func(raw string) []catalog.Product {
		t.Helper()
		response := searchProducts(ctx, key, raw)
		var out struct{ Items []catalog.Product }
		if json.Unmarshal([]byte(response), &out) != nil {
			t.Fatal(raw, response)
		}
		return out.Items
	}
	for raw, want := range map[string]string{
		`{"kind":"键盘","connection":"无线","terms":["静音"],"max_price":30000}`: "silent",
		`{"color":"黑色","kind":"手机","terms":["256 GB"]}`:                    "onyx",
		`{"terms":["移动电源"]}`:                                               "power", `{"terms":["%"]}`: "", `{"brand":"极点","kind":"键盘"}`: "keys",
	} {
		rows := query(raw)
		if want == "" && len(rows) == 0 {
			continue
		}
		if len(rows) != 1 || rows[0].SKU != want {
			t.Fatal(raw, rows)
		}
	}
	seen := map[uint]bool{}
	for _, raw := range []string{`{"sort":"desc"}`, `{"next":true}`, `{"next":true}`} {
		for _, p := range query(raw) {
			if seen[p.ID] {
				t.Fatal("duplicate")
			}
			seen[p.ID] = true
		}
	}
	if len(seen) != 18 || r.Exists(ctx, key).Val() != 0 {
		t.Fatal(seen)
	}
	a, err := store().Publish(ctx, "静音无线键盘", 1, 600)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Delete(&a)
	defer r.Del(ctx, "sale:"+fmt.Sprint(a.ID))
	rows := query(`{"kind":"键盘","from":"` + time.Now().Format(time.RFC3339) + `"}`)
	if len(rows) != 1 || rows[0].ID != a.ProductID {
		t.Fatal(rows)
	}
	sales, err := futureActivities(ctx, activityFilter{IDs: []uint{a.ProductID}, Aid: a.ID})
	if err != nil || len(sales) != 1 {
		t.Fatal(sales, err)
	}
}

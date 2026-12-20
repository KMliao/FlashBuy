package app

import (
	"context"
	"encoding/json"

	"strings"
	"time"

	"flashbuy/internal/catalog"
)

const resultLimit = 8

var normalize = strings.NewReplacer(" ", "", "·", "", "gb", "g", "黑色", "黑", "白色", "白", "银色", "银", "蓝色", "蓝", "音响", "音箱", "移动电源", "充电宝", "笔电", "笔记本")

func compact(s string) string { return normalize.Replace(strings.ToLower(strings.TrimSpace(s))) }

func candidates(rows []M) string {
	more := len(rows) > resultLimit
	if more {
		rows = rows[:resultLimit]
	}
	b, _ := json.Marshal(M{"items": rows, "more": more})
	return string(b)
}

type searchPage struct {
	Filter productFilter
	Price  int
	ID     uint
}

func searchProducts(ctx context.Context, key, raw string) string {
	var f productFilter
	if !f.parse(raw) {
		return "请检查商品条件、价格、时间和排序参数"
	}
	var page searchPage
	if f.Next {
		b, err := r.Get(ctx, key).Bytes()
		if err != nil || json.Unmarshal(b, &page) != nil || page.ID == 0 {
			return "没有可继续的商品页，请重新查询"
		}
		f = page.Filter
	} else if r.Del(ctx, key).Err() != nil {
		return "检索状态不可用"
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	q := f.price(db.WithContext(ctx).Model(&catalog.Product{}).Where("active = ?", true))
	for _, field := range [][2]string{{"sku", f.SKU}, {"kind", f.Kind}, {"category", f.Category}, {"color", f.Color}, {"brand", f.Brand}, {"connection", f.Connection}} {
		if field[1] != "" {
			q = q.Where(field[0]+" = ?", field[1])
		}
	}
	if !f.From.IsZero() || !f.Until.IsZero() {
		sub := f.future(db.WithContext(ctx).Model(&Activity{}).Select("1").Where("activities.product_id=products.id"))
		q = q.Where("EXISTS (?)", sub)
	}
	// LOCATE treats %, _ and backslashes as literal characters.
	for _, term := range f.Terms {
		q = q.Where("LOCATE(?, REPLACE(REPLACE(REPLACE(LOWER(CONCAT_WS('|',sku,name,kind,category,brand,color,connection,spec,description)), ' ', ''),'·',''),'gb','g')) > 0", term)
	}
	op, order := ">", "price ASC,id ASC"
	if f.Sort == "desc" {
		op, order = "<", "price DESC,id DESC"
	}
	if page.ID != 0 {
		q = q.Where("price "+op+" ? OR (price = ? AND id "+op+" ?)", page.Price, page.Price, page.ID)
	}
	var products []catalog.Product
	if q.Order(order).Limit(resultLimit+1).Find(&products).Error != nil {
		return "商品查询失败，请缩小范围或稍后重试"
	}
	rows := []M{}
	for _, p := range products {
		rows = append(rows, M{"id": p.ID, "sku": p.SKU, "name": p.Name, "brand": p.Brand, "spec": p.Spec, "price": p.Price})
	}
	if len(rows) > resultLimit {
		last := products[resultLimit-1]
		b, _ := json.Marshal(searchPage{f, last.Price, last.ID})
		if r.Set(ctx, key, b, 10*time.Minute).Err() != nil {
			return "保存检索状态失败"
		}
	} else if r.Del(ctx, key).Err() != nil {
		return "清除检索状态失败"
	}
	return candidates(rows)
}
func futureActivities(ctx context.Context, f activityFilter) ([]Activity, error) {
	q := f.future(db.WithContext(ctx).Model(&Activity{}).Select("id", "product_id", "product", "price", "start"))
	q = q.Where("EXISTS (SELECT 1 FROM products WHERE products.id=activities.product_id AND active=1)")
	if f.Aid != 0 {
		q = q.Where("id=?", f.Aid)
	}
	if len(f.IDs) > 0 {
		q = q.Where("product_id IN ?", f.IDs)
	}
	var sales []Activity
	err := q.Order("`start`,id").Limit(resultLimit + 1).Find(&sales).Error
	return sales, err
}

package app

import (
	"encoding/json"
	"gorm.io/gorm"
	"io"
	"strings"
	"time"
)

func reservationTools() []M {
	date := M{"type": "string", "description": "带时区的 RFC3339"}
	price := M{"type": "integer", "minimum": 0, "description": "单位分，含边界"}
	number := M{"type": "integer", "minimum": 1}
	field := func(desc string) M { return M{"type": "string", "description": desc} }
	return []M{
		tool("search_products", "搜索上架商品。时间条件限定未来场次。返回 id、SKU、规格及目录价（分）。换一批只传 next=true。", M{
			"kind": field("细品类，如手机、键盘、耳机、鼠标、笔记本、显示器等"), "category": field("大类，如外设、音频、摄影、穿戴；能确定细类时只传 kind"),
			"brand": field("明确指定的品牌"), "color": field("基础色，如黑、银、白"), "connection": field("无线或有线"), "sku": field("确切商品编码"),
			"min_price": price, "max_price": price, "from": date, "until": date,
			"terms": M{"type": "array", "items": field("剩余短词，如静音、256GB，全部满足"), "maxItems": 6},
			"sort":  M{"type": "string", "enum": []string{"asc", "desc"}}, "next": M{"type": "boolean"}}, []string{}),
		tool("list_activities", "按商品 ID 或场次 Aid 查未来场次和实际价格（分）", M{"product_ids": M{"type": "array", "items": number, "minItems": 1, "maxItems": resultLimit}, "Aid": number, "from": date, "until": date, "min_price": price, "max_price": price}, []string{}),
		tool("propose", "仅生成待用户核对的草稿", M{"Aid": number}, []string{"Aid"}),
	}
}
func decodeArgs(raw string, v any) bool {
	d := json.NewDecoder(strings.NewReader(raw))
	d.DisallowUnknownFields()
	return strings.HasPrefix(strings.TrimSpace(raw), "{") && d.Decode(v) == nil && d.Decode(new(any)) == io.EOF
}

type Window struct {
	From, Until time.Time
	Min         *int `json:"min_price"`
	Max         *int `json:"max_price"`
}

func (w Window) valid() bool {
	for _, n := range []*int{w.Min, w.Max} {
		if n != nil && (*n < 0 || *n > 2147483647) {
			return false
		}
	}
	return (w.Min == nil || w.Max == nil || *w.Min <= *w.Max) && (w.From.IsZero() || w.Until.IsZero() || w.From.Before(w.Until))
}
func (w Window) price(q *gorm.DB) *gorm.DB {
	if w.Min != nil {
		q = q.Where("price >= ?", *w.Min)
	}
	if w.Max != nil {
		q = q.Where("price <= ?", *w.Max)
	}
	return q
}
func (w Window) future(q *gorm.DB) *gorm.DB {
	q = w.price(q).Where("`start` > ?", now())
	if !w.From.IsZero() {
		q = q.Where("`start` >= ?", w.From.UnixMilli())
	}
	if !w.Until.IsZero() {
		q = q.Where("`start` < ?", w.Until.UnixMilli())
	}
	return q
}

type activityFilter struct {
	Window
	IDs []uint `json:"product_ids"`
	Aid uint
}

func (f activityFilter) valid() bool {
	if !f.Window.valid() || len(f.IDs) > resultLimit || f.IDs != nil && len(f.IDs) == 0 {
		return false
	}
	for _, id := range f.IDs {
		if id == 0 {
			return false
		}
	}
	return true
}

type productFilter struct {
	Window
	Kind, Category, Brand, Color, Connection, SKU, Sort string
	Terms                                               []string
	Next                                                bool
}

func (f *productFilter) parse(raw string) bool {
	if !decodeArgs(raw, f) || !f.valid() || len(f.Terms) > 6 || f.Sort != "" && f.Sort != "asc" && f.Sort != "desc" {
		return false
	}
	if f.Next {
		var fields M
		return json.Unmarshal([]byte(raw), &fields) == nil && len(fields) == 1
	}
	f.Kind = compact(f.Kind)
	if f.Kind == "笔记本电脑" {
		f.Kind = "笔记本"
	}
	if f.Kind == "电脑" {
		f.Category = "电脑"
		f.Kind = ""
	}
	f.Color = strings.TrimSuffix(f.Color, "色")
	for _, s := range []string{f.Kind, f.Category, f.Brand, f.Color, f.Connection, f.SKU} {
		if len([]rune(s)) > 64 {
			return false
		}
	}
	for i, t := range f.Terms {
		t = compact(t)
		if t == "" || len([]rune(t)) > 32 {
			return false
		}
		f.Terms[i] = t
	}
	return true
}

package catalog

import (
	"context"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Product struct {
	ID                          uint
	SKU                         string `gorm:"size:64;uniqueIndex"`
	Name                        string `gorm:"size:128"`
	Category, Color, Connection string `gorm:"size:32"`
	Kind                        string `gorm:"size:32;index:idx_kind_price,priority:1;index:idx_brand_price,priority:1"`
	Brand                       string `gorm:"size:32;index:idx_brand_price,priority:2"`
	Active                      bool   `gorm:"not null;index:idx_kind_price,priority:2;index:idx_brand_price,priority:3;index:idx_active_price,priority:1"`
	Price                       int    `gorm:"index:idx_kind_price,priority:3;index:idx_brand_price,priority:4;index:idx_active_price,priority:2"`
	ListPrice                   int
	Description, Spec           string
}

// Demo brands and facets. Runtime queries read only the database.
var facets = map[string][4]string{
	"onyx": {"手机", "星河", "黑", ""}, "pearl": {"手机", "星河", "银", ""},
	"buds": {"耳机", "听澜", "白", "无线"}, "speaker": {"音箱", "听澜", "橙", "无线"},
	"watch": {"手表", "星河", "绿", ""}, "pad": {"平板", "星河", "蓝", ""},
	"keys": {"键盘", "极点", "白", "有线"}, "silent": {"键盘", "云杉", "银", "无线"},
	"mouse": {"鼠标", "云杉", "黑", "无线"}, "game": {"鼠标", "极点", "白", "无线"},
	"book": {"笔记本", "云杉", "银", ""}, "pro": {"笔记本", "极点", "黑", ""},
	"display": {"显示器", "云杉", "银", ""}, "fast": {"显示器", "极点", "黑", ""},
	"cam": {"相机", "远景", "黑", ""}, "snap": {"相机", "远景", "银", ""},
	"power": {"充电宝", "星河", "白", ""}, "charger": {"充电器", "星河", "黑", ""},
}

func (s Service) Migrate() error {
	if err := s.DB.AutoMigrate(&Product{}); err != nil {
		return err
	}
	var rows []Product
	for _, p := range seeds {
		f := facets[p.SKU]
		rows = append(rows, Product{SKU: p.SKU, Name: p.Name, Category: p.Category, Spec: p.Spec, Price: p.Price, ListPrice: p.ListPrice, Description: p.Description, Active: true, Kind: f[0], Brand: f[1], Color: f[2], Connection: f[3]})
	}
	return s.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Table("activities").Where("product_id=0").Limit(1).Select("1").Scan(&count).Error; err != nil || count == 0 {
			return err
		}
		return tx.Exec("UPDATE activities a JOIN (SELECT name, MIN(id) pid FROM products GROUP BY name HAVING COUNT(*)=1) p ON a.product=p.name SET a.product_id=p.pid WHERE a.product_id=0").Error
	})
}
func (s Service) Find(ctx context.Context, name string) (Product, error) {
	var p Product
	q := s.DB.WithContext(ctx).Where("active = ?", true).Session(&gorm.Session{})
	err := q.Where("sku=?", name).First(&p).Error
	if err == gorm.ErrRecordNotFound {
		err = q.Where("name=?", name).First(&p).Error
	}
	return p, err
}
func (s Service) List(ctx context.Context, demo bool) ([]Product, error) {
	q := s.DB.WithContext(ctx).Where("active = ?", true)
	if demo {
		var skus []string
		for k := range facets {
			skus = append(skus, k)
		}
		q = q.Where("sku IN ?", skus)
	}
	var rows []Product
	err := q.Order("id").Find(&rows).Error
	return rows, err
}

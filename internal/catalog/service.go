// Package catalog owns product specifications, activity publication and pricing.
package catalog

import (
	"context"
	"errors"
	"fmt"
	"time"

	"flashbuy/internal/model"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type seedProduct struct {
	SKU, Name, Category, Description, Spec string
	Price, ListPrice                       int
}

var seeds = []seedProduct{
	{"onyx", "黑色手机 256G", "手机", "轻薄金属机身，适合日常拍摄与通勤。", "曜石黑 · 256 GB · 6.3 英寸", 529900, 599900},
	{"pearl", "银色手机 512G", "手机", "大容量存储，保留更多照片与视频。", "月光银 · 512 GB · 6.3 英寸", 599900, 699900},
	{"buds", "无线耳机", "音频", "主动降噪与通透模式，随时切换听感。", "云朵白 · 入耳式 · 蓝牙 5.3", 69900, 99900},
	{"watch", "运动手表", "穿戴", "跑步轨迹与心率记录，轻松查看每日运动。", "苔原绿 · 44 mm · 5 ATM", 119900, 149900},
	{"speaker", "便携音箱", "音频", "小巧机身与立体声场，适合桌面和户外。", "落日橙 · 20 W · IP67", 39900, 59900},
	{"pad", "轻薄平板", "平板", "高刷新率屏幕，适合阅读、笔记和影音。", "雾蓝 · 128 GB · 11 英寸", 249900, 299900},
	{"keys", "机械键盘", "外设", "热插拔轴体，适合打字和游戏。", "白色 · 茶轴 · 87 键", 32900, 42900},
	{"silent", "静音无线键盘", "外设", "轻薄便携，适合办公室。", "银色 · 蓝牙 · 78 键", 16900, 22900},
	{"mouse", "无线鼠标", "外设", "静音按键，适合办公。", "黑色 · 蓝牙 · 1600 DPI", 9900, 13900},
	{"game", "电竞鼠标", "外设", "轻量设计，适合游戏。", "白色 · 无线 · 26000 DPI", 26900, 35900},
	{"book", "轻薄笔记本电脑", "电脑", "长续航，适合办公和出差。", "银色 · 14 英寸 · 16 GB · 512 GB", 429900, 499900},
	{"pro", "游戏笔记本电脑", "电脑", "独立显卡，适合游戏与视频剪辑。", "黑色 · 16 英寸 · 32 GB · 1 TB", 729900, 819900},
	{"display", "高清显示器", "外设", "高分辨率，适合设计与办公。", "银色 · 27 英寸 · 4K", 169900, 199900},
	{"fast", "电竞显示器", "外设", "高刷新率，适合游戏。", "黑色 · 24 英寸 · 180 Hz", 99900, 129900},
	{"cam", "运动相机", "摄影", "防水防抖，适合户外骑行。", "黑色 · 4K · 60 fps", 159900, 199900},
	{"snap", "微单相机", "摄影", "轻便机身，适合旅行拍照。", "银色 · 2400 万像素", 389900, 439900},
	{"power", "快充充电宝", "配件", "便携移动电源，适合通勤。", "白色 · 10000 mAh · 30 W", 12900, 16900},
	{"charger", "多口充电器", "配件", "支持多设备同时快充。", "黑色 · 65 W · 双口", 14900, 19900},
}

type Service struct {
	DB    *gorm.DB
	Cache *redis.Client
}

func (s Service) Publish(ctx context.Context, name string, stock, delay int) (model.Activity, error) {
	p, err := s.Find(ctx, name)
	if err != nil || delay < 0 || delay > 86400 || stock < 1 || stock > 10000 {
		return model.Activity{}, errors.New("请检查商品、库存和开抢时间")
	}
	start := time.Now().UnixMilli() + int64(delay)*1000
	a := model.Activity{ProductID: p.ID, Product: p.Name, Price: p.Price, Stock: stock, Total: stock, Start: start, End: start + 3600000}
	e := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := tx.Create(&a).Error; e != nil {
			return e
		}
		return s.Cache.Set(ctx, fmt.Sprintf("sale:%d", a.ID), stock, 0).Err()
	})
	if e != nil {
		return a, errors.New("暂时无法发布活动")
	}
	return a, nil
}

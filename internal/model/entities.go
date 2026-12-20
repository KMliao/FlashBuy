package model

type User struct {
	ID           uint
	PasswordHash string `json:"-" gorm:"size:100"`
	Admin        bool   `gorm:"not null;default:false"`
	Name         string `gorm:"size:64;uniqueIndex"`
}
type Activity struct {
	ID                  uint
	ProductID           uint `gorm:"not null;default:0;index:idx_pid_start,priority:1"`
	Product             string
	Price, Stock, Total int
	Start               int64 `gorm:"index:idx_pid_start,priority:2;index"`
	End                 int64
}
type Task struct {
	ID  uint
	UID uint `gorm:"uniqueIndex:reservation"`
	Aid uint `gorm:"uniqueIndex:reservation"`

	Due    int64
	Status string `gorm:"size:32;index"`
}
type Order struct {
	ID      string `gorm:"size:64;primaryKey"`
	UID     uint   `gorm:"uniqueIndex:purchase"`
	Aid     uint   `gorm:"uniqueIndex:purchase"`
	Price   int
	Status  string `gorm:"size:20;index"`
	Expires int64  `gorm:"index"`
	Refund  bool   `json:"-"`
}

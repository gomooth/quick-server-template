package model

import (
	"time"

	"gorm.io/gorm"
)

type UserRole struct {
	ID        uint           `gorm:"primaryKey"`
	CreatedAt time.Time      `gorm:"not null;default:current_timestamp"`
	UpdatedAt time.Time      `gorm:"not null;default:current_timestamp"`
	DeletedAt gorm.DeletedAt `gorm:"index"`

	Genre  uint8 `gorm:"not null;uniqueIndex"`
	UserID uint  `gorm:"not null;uniqueIndex"`
}

package models

import (
	"time"

	"gorm.io/gorm"
)

type User struct {
	ID           uint      `gorm:"primaryKey"`
	Username     string    `gorm:"size:64;uniqueIndex;not null"`
	PasswordHash string    `gorm:"size:255;not null"`
	CreatedAt    time.Time `gorm:"autoCreateTime"`
}

type VocabSet struct {
	ID          uint      `gorm:"primaryKey"`
	OwnerUserID uint      `gorm:"index;not null"`
	Name        string    `gorm:"size:255;not null"`
	CreatedAt   time.Time `gorm:"autoCreateTime"`
}

type VocabItem struct {
	ID         uint      `gorm:"primaryKey"`
	VocabSetID uint      `gorm:"index;not null"`
	Unit       string    `gorm:"size:64;index;not null"`
	En         string    `gorm:"size:255;index;not null"`
	Zh         string    `gorm:"size:1024;not null"`
	ExtraJSON  string    `gorm:"type:json"`
	CreatedAt  time.Time `gorm:"autoCreateTime"`
}

func (v *VocabItem) BeforeCreate(tx *gorm.DB) error {
	if v.ExtraJSON == "" {
		v.ExtraJSON = "{}"
	}
	return nil
}

type Import struct {
	ID         uint      `gorm:"primaryKey"`
	UserID     uint      `gorm:"index;not null"`
	VocabSetID uint      `gorm:"index;not null"`
	Filename   string    `gorm:"size:255;not null"`
	Status     string    `gorm:"size:32;index;not null"`
	CreatedAt  time.Time `gorm:"autoCreateTime"`
}

type ImportCandidate struct {
	ID        uint      `gorm:"primaryKey"`
	ImportID  uint      `gorm:"index;not null"`
	Unit      string    `gorm:"size:64;index;not null"`
	En        string    `gorm:"size:255;not null"`
	Zh        string    `gorm:"size:1024;not null"`
	RawLine   string    `gorm:"size:2048;not null"`
	Page      int       `gorm:"not null;default:0"`
	Confidence float64  `gorm:"not null;default:0"`
	MetaJSON  string    `gorm:"type:json"`
	CreatedAt time.Time `gorm:"autoCreateTime"`
}

func (c *ImportCandidate) BeforeCreate(tx *gorm.DB) error {
	if c.MetaJSON == "" {
		c.MetaJSON = "{}"
	}
	return nil
}

type PracticeSession struct {
	ID         uint      `gorm:"primaryKey"`
	UserID     uint      `gorm:"index;not null"`
	VocabSetID uint      `gorm:"index;not null"`
	Mode       string    `gorm:"size:64;not null"` // e.g. en_to_zh/mcq
	UnitsJSON  string    `gorm:"type:json"`
	CreatedAt  time.Time `gorm:"autoCreateTime"`
}

type PracticeQuestion struct {
	ID             uint      `gorm:"primaryKey"`
	SessionID      uint      `gorm:"index;not null"`
	VocabItemID    uint      `gorm:"index;not null"`
	Direction      string    `gorm:"size:16;index;not null"` // en_to_zh | zh_to_en
	QuestionType   string    `gorm:"size:16;index;not null"` // mcq | input
	Prompt         string    `gorm:"size:1024;not null"`
	OptionsJSON    string    `gorm:"type:json"`
	CorrectAnswer  string    `gorm:"size:1024;not null"`
	CreatedAt      time.Time `gorm:"autoCreateTime"`
}

type PracticeAnswer struct {
	ID         uint      `gorm:"primaryKey"`
	QuestionID uint      `gorm:"uniqueIndex;not null"`
	UserAnswer string    `gorm:"size:1024;not null"`
	IsCorrect  bool      `gorm:"index;not null"`
	DurationMs int64     `gorm:"not null"`
	CreatedAt  time.Time `gorm:"autoCreateTime"`
}


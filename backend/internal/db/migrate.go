package db

import (
	"wordRandomCheck/backend/internal/models"

	"gorm.io/gorm"
)

func AutoMigrate(database *gorm.DB) error {
	return database.AutoMigrate(
		&models.User{},
		&models.VocabSet{},
		&models.VocabItem{},
		&models.Import{},
		&models.ImportCandidate{},
		&models.PracticeSession{},
		&models.PracticeQuestion{},
		&models.PracticeAnswer{},
	)
}


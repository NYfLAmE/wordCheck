package httpserver

import (
	"net/http"
	"strconv"

	"wordRandomCheck/backend/internal/models"

	"github.com/gin-gonic/gin"
)

type createVocabSetReq struct {
	Name string `json:"name"`
}

func (s *Server) handleCreateVocabSet(c *gin.Context) {
	u, _ := currentUser(c)
	var req createVocabSetReq
	if err := c.ShouldBindJSON(&req); err != nil || req.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad_request"})
		return
	}

	vs := models.VocabSet{OwnerUserID: u.ID, Name: req.Name}
	if err := s.db.Create(&vs).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db_error"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": vs.ID, "name": vs.Name})
}

func (s *Server) handleListVocabSets(c *gin.Context) {
	u, _ := currentUser(c)

	var sets []models.VocabSet
	if err := s.db.Where("owner_user_id = ?", u.ID).Order("id desc").Find(&sets).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db_error"})
		return
	}

	out := make([]gin.H, 0, len(sets))
	for _, s := range sets {
		out = append(out, gin.H{"id": s.ID, "name": s.Name, "created_at": s.CreatedAt})
	}
	c.JSON(http.StatusOK, gin.H{"items": out})
}

func (s *Server) handleGetVocabSet(c *gin.Context) {
	u, _ := currentUser(c)
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)

	var vs models.VocabSet
	if err := s.db.First(&vs, uint(id)).Error; err != nil || vs.OwnerUserID != u.ID {
		c.JSON(http.StatusNotFound, gin.H{"error": "not_found"})
		return
	}

	type unitCount struct {
		Unit string `gorm:"column:unit"`
		Cnt  int64  `gorm:"column:cnt"`
	}
	var units []unitCount
	if err := s.db.Model(&models.VocabItem{}).
		Select("unit, COUNT(*) as cnt").
		Where("vocab_set_id = ?", vs.ID).
		Group("unit").
		Order("unit").
		Scan(&units).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db_error"})
		return
	}

	unitOut := make([]gin.H, 0, len(units))
	var total int64
	for _, uc := range units {
		total += uc.Cnt
		unitOut = append(unitOut, gin.H{"unit": uc.Unit, "count": uc.Cnt})
	}

	c.JSON(http.StatusOK, gin.H{
		"id":         vs.ID,
		"name":       vs.Name,
		"total":      total,
		"unit_stats": unitOut,
	})
}


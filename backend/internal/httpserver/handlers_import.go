package httpserver

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"wordRandomCheck/backend/internal/models"
	"wordRandomCheck/backend/internal/pdfextract"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var importWorkSem = make(chan struct{}, 1)

func (s *Server) handleCreateImport(c *gin.Context) {
	u, _ := currentUser(c)

	vocabSetID64, err := strconv.ParseUint(c.PostForm("vocab_set_id"), 10, 64)
	if err != nil || vocabSetID64 == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "vocab_set_id_required"})
		return
	}

	var vs models.VocabSet
	if err := s.db.First(&vs, uint(vocabSetID64)).Error; err != nil || vs.OwnerUserID != u.ID {
		c.JSON(http.StatusNotFound, gin.H{"error": "vocab_set_not_found"})
		return
	}

	fh, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file_required"})
		return
	}

	if err := os.MkdirAll(s.cfg.UploadDir, 0o755); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "upload_dir_failed"})
		return
	}

	importRec := models.Import{
		UserID:     u.ID,
		VocabSetID: vs.ID,
		Filename:   filepath.Base(fh.Filename),
		Status:     "processing",
	}
	if err := s.db.Create(&importRec).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db_error"})
		return
	}

	pdfPath := filepath.Join(s.cfg.UploadDir, fmt.Sprintf("import_%d.pdf", importRec.ID))
	if err := c.SaveUploadedFile(fh, pdfPath); err != nil {
		_ = s.db.Delete(&importRec).Error
		c.JSON(http.StatusInternalServerError, gin.H{"error": "save_failed"})
		return
	}

	txtPath := filepath.Join(s.cfg.UploadDir, fmt.Sprintf("import_%d.txt", importRec.ID))

	forceOCR := parseBoolForm(c.PostForm("force_ocr"))
	autoOCR := parseBoolForm(c.PostForm("auto_ocr"))
	aiRepair := parseBoolForm(c.PostForm("ai_repair"))

	// Run extraction asynchronously so frontend proxy won't time out (OCR can take 30-60s+).
	importID := importRec.ID
	go func() {
		importWorkSem <- struct{}{}
		defer func() { <-importWorkSem }()

		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Hour) // conservative; OCR can be slow
		defer cancel()

		pipeRes, err := pdfextract.ExtractCandidates(ctx, pdfPath, txtPath, pdfextract.PipelineOptions{
			ForceOCR: forceOCR,
			AutoOCR:  autoOCR,
			EnableAI: aiRepair,
		})
		if err != nil {
			_ = s.db.Model(&models.Import{}).Where("id = ?", importID).Update("status", "failed").Error
			code, detail := classifyImportExtractError(err)
			log.Printf("import %d extract failed: code=%s detail=%s err=%v", importID, code, detail, err)
			return
		}

		cands := make([]models.ImportCandidate, 0, len(pipeRes.Candidates))
		for _, it := range pipeRes.Candidates {
			cands = append(cands, models.ImportCandidate{
				ImportID:    importID,
				Unit:        it.Unit,
				En:          it.En,
				Zh:          it.Zh,
				RawLine:     it.RawLine,
				Page:        it.Page,
				Confidence:  it.Confidence,
				MetaJSON:    it.MetaJSON,
			})
		}

		if len(cands) > 0 {
			if err := s.db.Create(&cands).Error; err != nil {
				_ = s.db.Model(&models.Import{}).Where("id = ?", importID).Update("status", "failed").Error
				log.Printf("import %d candidates insert failed: %v", importID, err)
				return
			}
		}
		_ = s.db.Model(&models.Import{}).Where("id = ?", importID).Update("status", "ready").Error
	}()

	c.JSON(http.StatusOK, gin.H{"import_id": importRec.ID, "candidates": 0, "status": "processing"})
}

func (s *Server) handleListImportCandidates(c *gin.Context) {
	u, _ := currentUser(c)
	importID64, _ := strconv.ParseUint(c.Param("id"), 10, 64)

	var imp models.Import
	if err := s.db.First(&imp, uint(importID64)).Error; err != nil || imp.UserID != u.ID {
		c.JSON(http.StatusNotFound, gin.H{"error": "not_found"})
		return
	}

	var items []models.ImportCandidate
	if err := s.db.Where("import_id = ?", imp.ID).Order("id asc").Find(&items).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db_error"})
		return
	}

	out := make([]gin.H, 0, len(items))
	for _, it := range items {
		out = append(out, gin.H{
			"id":         it.ID,
			"unit":       it.Unit,
			"en":         it.En,
			"zh":         it.Zh,
			"raw_line":   it.RawLine,
			"page":       it.Page,
			"confidence": it.Confidence,
			"meta_json":  it.MetaJSON,
		})
	}
	c.JSON(http.StatusOK, gin.H{"status": imp.Status, "items": out})
}

type confirmImportReq struct {
	Items []struct {
		Unit string `json:"unit"`
		En   string `json:"en"`
		Zh   string `json:"zh"`
	} `json:"items"`
}

func (s *Server) handleConfirmImport(c *gin.Context) {
	u, _ := currentUser(c)
	importID64, _ := strconv.ParseUint(c.Param("id"), 10, 64)

	var imp models.Import
	if err := s.db.First(&imp, uint(importID64)).Error; err != nil || imp.UserID != u.ID {
		c.JSON(http.StatusNotFound, gin.H{"error": "not_found"})
		return
	}

	var req confirmImportReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad_request"})
		return
	}

	items := make([]models.VocabItem, 0, len(req.Items))
	for _, it := range req.Items {
		unit := strings.TrimSpace(it.Unit)
		en := strings.TrimSpace(it.En)
		zh := strings.TrimSpace(it.Zh)
		if unit == "" || en == "" || zh == "" {
			continue
		}
		items = append(items, models.VocabItem{
			VocabSetID: imp.VocabSetID,
			Unit:       unit,
			En:         en,
			Zh:         zh,
			ExtraJSON:  "{}",
		})
	}

	if len(items) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "no_items"})
		return
	}

	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&items).Error; err != nil {
			return err
		}
		if err := tx.Where("import_id = ?", imp.ID).Delete(&models.ImportCandidate{}).Error; err != nil {
			return err
		}
		return tx.Model(&imp).Update("status", "confirmed").Error
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db_error"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"ok": true, "inserted": len(items)})
}

func parseBoolForm(v string) bool {
	v = strings.TrimSpace(strings.ToLower(v))
	if v == "" {
		return false
	}
	if v == "1" || v == "true" || v == "yes" || v == "on" {
		return true
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false
	}
	return b
}

func classifyImportExtractError(err error) (code string, detail string) {
	msg := err.Error()
	switch {
	case strings.HasPrefix(msg, "ocr_not_available:"):
		return "ocr_not_available", strings.TrimSpace(strings.TrimPrefix(msg, "ocr_not_available:"))
	case strings.HasPrefix(msg, "ocrmypdf:"):
		return "ocr_failed", msg
	case strings.HasPrefix(msg, "pdftotext:"):
		return "pdftotext_failed", msg
	default:
		// Best-effort fallback; keep detail for debugging.
		return "parse_failed", msg
	}
}


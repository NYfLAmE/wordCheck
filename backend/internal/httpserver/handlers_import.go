package httpserver

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"wordRandomCheck/backend/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var (
	reUnitHeader = regexp.MustCompile(`(?i)Unit\s*(\d+)`)
	reLeadingNum = regexp.MustCompile(`^\d{1,3}[\.\)）]?\s+`)
	reGap        = regexp.MustCompile(`[ \t]{2,}`)
)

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
	if err := runPDFToText(pdfPath, txtPath); err != nil {
		_ = s.db.Model(&importRec).Update("status", "failed").Error
		c.JSON(http.StatusBadRequest, gin.H{"error": "pdftotext_failed", "detail": err.Error()})
		return
	}

	cands, err := parseCandidatesFromTextFile(txtPath)
	if err != nil {
		_ = s.db.Model(&importRec).Update("status", "failed").Error
		c.JSON(http.StatusInternalServerError, gin.H{"error": "parse_failed"})
		return
	}

	for i := range cands {
		cands[i].ImportID = importRec.ID
	}

	if len(cands) == 0 {
		_ = s.db.Model(&importRec).Update("status", "ready").Error
		c.JSON(http.StatusOK, gin.H{"import_id": importRec.ID, "candidates": 0})
		return
	}

	if err := s.db.Create(&cands).Error; err != nil {
		_ = s.db.Model(&importRec).Update("status", "failed").Error
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db_error"})
		return
	}

	_ = s.db.Model(&importRec).Update("status", "ready").Error
	c.JSON(http.StatusOK, gin.H{"import_id": importRec.ID, "candidates": len(cands)})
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
			"id":       it.ID,
			"unit":     it.Unit,
			"en":       it.En,
			"zh":       it.Zh,
			"raw_line": it.RawLine,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": out})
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

func runPDFToText(pdfPath string, txtPath string) error {
	cmd := exec.Command("pdftotext", "-layout", pdfPath, txtPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("pdftotext: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func parseCandidatesFromTextFile(path string) ([]models.ImportCandidate, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	return parseCandidatesFromReader(f)
}

func parseCandidatesFromReader(r io.Reader) ([]models.ImportCandidate, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 2*1024*1024)

	currentUnit := "Unit1"
	var out []models.ImportCandidate
	for sc.Scan() {
		raw := strings.TrimSpace(sc.Text())
		if raw == "" {
			continue
		}

		if m := reUnitHeader.FindStringSubmatch(raw); m != nil {
			currentUnit = "Unit" + m[1]
			continue
		}

		if len([]rune(raw)) < 4 {
			continue
		}

		en, zh, ok := parseLineToPair(raw)
		if !ok {
			continue
		}

		out = append(out, models.ImportCandidate{
			Unit:    currentUnit,
			En:      en,
			Zh:      zh,
			RawLine: raw,
		})
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func parseLineToPair(line string) (en string, zh string, ok bool) {
	line = strings.TrimSpace(line)
	if line == "" {
		return "", "", false
	}

	stripped := reLeadingNum.ReplaceAllString(line, "")
	if stripped == "" {
		stripped = line
	}

	for _, delim := range []string{" - ", "—", "\t"} {
		if idx := strings.Index(stripped, delim); idx > 0 {
			en = strings.TrimSpace(stripped[:idx])
			zh = strings.TrimSpace(stripped[idx+len(delim):])
			if en != "" && zh != "" {
				return en, zh, true
			}
		}
	}

	if en, zh, ok = splitByGapThenCJK(stripped); ok {
		return en, zh, true
	}

	if idx := indexFirstCJK(stripped); idx > 0 {
		en = strings.TrimSpace(stripped[:idx])
		zh = strings.TrimSpace(stripped[idx:])
		if en != "" && zh != "" {
			return en, zh, true
		}
	}

	return "", "", false
}

func splitByGapThenCJK(s string) (en, zh string, ok bool) {
	locs := reGap.FindAllStringIndex(s, -1)
	for _, loc := range locs {
		after := s[loc[1]:]
		if after == "" {
			continue
		}
		firstRune, _ := utf8.DecodeRuneInString(after)
		if isCJK(firstRune) {
			en = strings.TrimSpace(s[:loc[0]])
			zh = strings.TrimSpace(after)
			if en != "" && zh != "" {
				return en, zh, true
			}
		}
	}
	return "", "", false
}

func indexFirstCJK(s string) int {
	for i, r := range s {
		if isCJK(r) {
			return i
		}
	}
	return -1
}

func isCJK(r rune) bool {
	return (r >= 0x4e00 && r <= 0x9fff) ||
		(r >= 0x3400 && r <= 0x4dbf) ||
		(r >= 0xf900 && r <= 0xfaff)
}

// for future: allow passing candidate edits without storing them in DB first.
func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func isNotFound(err error) bool {
	return errors.Is(err, gorm.ErrRecordNotFound)
}


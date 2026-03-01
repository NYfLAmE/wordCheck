package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"wordRandomCheck/backend/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type createPracticeReq struct {
	VocabSetID   uint     `json:"vocab_set_id"`
	Units        []string `json:"units"`
	Count        int      `json:"count"`
	Direction    string   `json:"direction"`     // en_to_zh | zh_to_en
	QuestionType string   `json:"question_type"` // mcq | input
}

func (s *Server) handleCreatePracticeSession(c *gin.Context) {
	u, _ := currentUser(c)
	var req createPracticeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad_request"})
		return
	}
	if req.VocabSetID == 0 || req.Count <= 0 || req.Count > 200 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad_request"})
		return
	}
	if req.Direction != "en_to_zh" && req.Direction != "zh_to_en" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "direction_invalid"})
		return
	}
	if req.QuestionType != "mcq" && req.QuestionType != "input" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "question_type_invalid"})
		return
	}
	req.Units = normalizeUnits(req.Units)
	if len(req.Units) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "units_required"})
		return
	}

	var vs models.VocabSet
	if err := s.db.First(&vs, req.VocabSetID).Error; err != nil || vs.OwnerUserID != u.ID {
		c.JSON(http.StatusNotFound, gin.H{"error": "vocab_set_not_found"})
		return
	}

	var items []models.VocabItem
	if err := s.db.
		Where("vocab_set_id = ? AND unit IN ?", vs.ID, req.Units).
		Order("RAND()").
		Limit(req.Count).
		Find(&items).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db_error"})
		return
	}
	if len(items) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "no_vocab_in_range"})
		return
	}

	unitsJSON, _ := json.Marshal(req.Units)
	session := models.PracticeSession{
		UserID:     u.ID,
		VocabSetID: vs.ID,
		Mode:       req.Direction + "/" + req.QuestionType,
		UnitsJSON:  string(unitsJSON),
	}

	var questions []models.PracticeQuestion
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&session).Error; err != nil {
			return err
		}
		questions = make([]models.PracticeQuestion, 0, len(items))
		for _, it := range items {
			q := buildQuestion(req.Direction, req.QuestionType, it)
			q.SessionID = session.ID
			q.VocabItemID = it.ID

			if req.QuestionType == "mcq" {
				opts, correct := buildMCQOptions(req.Direction, it, s.pickDistractors(tx, vs.ID, req.Units, it.ID, 3))
				optsJSON, _ := json.Marshal(opts)
				q.OptionsJSON = string(optsJSON)
				q.CorrectAnswer = correct
			} else {
				q.OptionsJSON = ""
				q.CorrectAnswer = correctAnswer(req.Direction, it)
			}

			questions = append(questions, q)
		}
		return tx.Create(&questions).Error
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db_error"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"session_id": session.ID,
		"questions":  questionsToJSON(questions),
	})
}

func (s *Server) handleGetPracticeSession(c *gin.Context) {
	u, _ := currentUser(c)
	id64, _ := strconv.ParseUint(c.Param("id"), 10, 64)

	var sess models.PracticeSession
	if err := s.db.First(&sess, uint(id64)).Error; err != nil || sess.UserID != u.ID {
		c.JSON(http.StatusNotFound, gin.H{"error": "not_found"})
		return
	}

	var qs []models.PracticeQuestion
	if err := s.db.Where("session_id = ?", sess.ID).Order("id asc").Find(&qs).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db_error"})
		return
	}

	var answers []models.PracticeAnswer
	_ = s.db.Where("question_id IN ?", questionIDs(qs)).Find(&answers).Error
	amap := map[uint]models.PracticeAnswer{}
	for _, a := range answers {
		amap[a.QuestionID] = a
	}

	outQs := make([]gin.H, 0, len(qs))
	for _, q := range qs {
		j := questionToJSON(q)
		if a, ok := amap[q.ID]; ok {
			j["answered"] = true
			j["user_answer"] = a.UserAnswer
			j["is_correct"] = a.IsCorrect
		} else {
			j["answered"] = false
		}
		outQs = append(outQs, j)
	}

	c.JSON(http.StatusOK, gin.H{
		"session_id": sess.ID,
		"mode":       sess.Mode,
		"questions":  outQs,
	})
}

type submitAnswerReq struct {
	QuestionID  uint   `json:"question_id"`
	UserAnswer  string `json:"user_answer"`
	DurationMs  int64  `json:"duration_ms"`
}

func (s *Server) handleSubmitPracticeAnswer(c *gin.Context) {
	u, _ := currentUser(c)
	sessID64, _ := strconv.ParseUint(c.Param("id"), 10, 64)

	var sess models.PracticeSession
	if err := s.db.First(&sess, uint(sessID64)).Error; err != nil || sess.UserID != u.ID {
		c.JSON(http.StatusNotFound, gin.H{"error": "not_found"})
		return
	}

	var req submitAnswerReq
	if err := c.ShouldBindJSON(&req); err != nil || req.QuestionID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad_request"})
		return
	}

	var q models.PracticeQuestion
	if err := s.db.First(&q, req.QuestionID).Error; err != nil || q.SessionID != sess.ID {
		c.JSON(http.StatusNotFound, gin.H{"error": "question_not_found"})
		return
	}

	userAnswer := strings.TrimSpace(req.UserAnswer)
	if userAnswer == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "user_answer_required"})
		return
	}

	isCorrect := normalizeAnswer(userAnswer) == normalizeAnswer(q.CorrectAnswer)

	a := models.PracticeAnswer{
		QuestionID: q.ID,
		UserAnswer: userAnswer,
		IsCorrect:  isCorrect,
		DurationMs: req.DurationMs,
	}

	var existing models.PracticeAnswer
	err := s.db.Where("question_id = ?", q.ID).First(&existing).Error
	if err == nil {
		existing.UserAnswer = a.UserAnswer
		existing.IsCorrect = a.IsCorrect
		existing.DurationMs = a.DurationMs
		if err := s.db.Save(&existing).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "db_error"})
			return
		}
	} else if errors.Is(err, gorm.ErrRecordNotFound) {
		if err := s.db.Create(&a).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "db_error"})
			return
		}
	} else {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db_error"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"ok": true, "is_correct": isCorrect})
}

func (s *Server) handlePracticeResult(c *gin.Context) {
	u, _ := currentUser(c)
	id64, _ := strconv.ParseUint(c.Param("id"), 10, 64)

	var sess models.PracticeSession
	if err := s.db.First(&sess, uint(id64)).Error; err != nil || sess.UserID != u.ID {
		c.JSON(http.StatusNotFound, gin.H{"error": "not_found"})
		return
	}

	var qs []models.PracticeQuestion
	if err := s.db.Where("session_id = ?", sess.ID).Order("id asc").Find(&qs).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db_error"})
		return
	}

	var ans []models.PracticeAnswer
	_ = s.db.Where("question_id IN ?", questionIDs(qs)).Find(&ans).Error
	amap := map[uint]models.PracticeAnswer{}
	for _, a := range ans {
		amap[a.QuestionID] = a
	}

	total := len(qs)
	correct := 0
	wrongs := make([]gin.H, 0)
	for _, q := range qs {
		a, ok := amap[q.ID]
		if ok && a.IsCorrect {
			correct++
		}
		if ok && !a.IsCorrect {
			wrongs = append(wrongs, gin.H{
				"question_id":     q.ID,
				"prompt":          q.Prompt,
				"correct_answer":  q.CorrectAnswer,
				"user_answer":     a.UserAnswer,
				"question_type":   q.QuestionType,
				"direction":       q.Direction,
				"options":         jsonRaw(q.OptionsJSON),
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"session_id": sess.ID,
		"total":      total,
		"correct":    correct,
		"accuracy":   float64(correct) / float64(max(1, total)),
		"wrongs":     wrongs,
	})
}

func (s *Server) pickDistractors(tx *gorm.DB, vocabSetID uint, units []string, excludeID uint, n int) []models.VocabItem {
	var ds []models.VocabItem
	_ = tx.Where("vocab_set_id = ? AND unit IN ? AND id <> ?", vocabSetID, units, excludeID).
		Order("RAND()").
		Limit(n).
		Find(&ds).Error
	if len(ds) >= n {
		return ds
	}
	// fallback within set
	var more []models.VocabItem
	_ = tx.Where("vocab_set_id = ? AND id <> ?", vocabSetID, excludeID).
		Order("RAND()").
		Limit(n-len(ds)).
		Find(&more).Error
	return append(ds, more...)
}

func buildQuestion(direction string, qtype string, it models.VocabItem) models.PracticeQuestion {
	prompt := ""
	if direction == "en_to_zh" {
		prompt = it.En
	} else {
		prompt = it.Zh
	}
	return models.PracticeQuestion{
		Direction:    direction,
		QuestionType: qtype,
		Prompt:       prompt,
	}
}

func correctAnswer(direction string, it models.VocabItem) string {
	if direction == "en_to_zh" {
		return it.Zh
	}
	return it.En
}

func buildMCQOptions(direction string, correct models.VocabItem, distractors []models.VocabItem) (options []string, correctAns string) {
	correctAns = correctAnswer(direction, correct)
	seen := map[string]bool{correctAns: true}
	options = append(options, correctAns)

	for _, d := range distractors {
		a := correctAnswer(direction, d)
		a = strings.TrimSpace(a)
		if a == "" || seen[a] {
			continue
		}
		seen[a] = true
		options = append(options, a)
		if len(options) >= 4 {
			break
		}
	}

	// if not enough, keep as-is (frontend should handle)
	sort.Strings(options) // deterministic enough for MVP
	return options, correctAns
}

func normalizeUnits(units []string) []string {
	m := map[string]bool{}
	var out []string
	for _, u := range units {
		u = strings.TrimSpace(u)
		if u == "" || m[u] {
			continue
		}
		m[u] = true
		out = append(out, u)
	}
	sort.Strings(out)
	return out
}

func normalizeAnswer(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "　", " ")
	s = strings.Join(strings.Fields(s), " ")
	return strings.ToLower(s)
}

func questionIDs(qs []models.PracticeQuestion) []uint {
	out := make([]uint, 0, len(qs))
	for _, q := range qs {
		out = append(out, q.ID)
	}
	return out
}

func questionsToJSON(qs []models.PracticeQuestion) []gin.H {
	out := make([]gin.H, 0, len(qs))
	for _, q := range qs {
		out = append(out, questionToJSON(q))
	}
	return out
}

func questionToJSON(q models.PracticeQuestion) gin.H {
	return gin.H{
		"id":            q.ID,
		"prompt":        q.Prompt,
		"direction":     q.Direction,
		"question_type": q.QuestionType,
		"options":       jsonRaw(q.OptionsJSON),
	}
}

func jsonRaw(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return nil
	}
	return v
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}


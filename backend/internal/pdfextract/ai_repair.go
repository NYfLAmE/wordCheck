package pdfextract

import (
	"context"
	"encoding/json"
	"os"
	"strconv"
	"strings"

	"wordRandomCheck/backend/internal/aiclient"
)

func maybeAIRepair(ctx context.Context, cands []Candidate, requested bool) (out []Candidate, applied int, meta map[string]any) {
	meta = map[string]any{"ai_requested": requested}
	if !requested || len(cands) == 0 {
		return cands, 0, meta
	}

	client, ok, err := aiclient.NewGeminiFromEnv()
	if err != nil {
		meta["ai_enabled"] = false
		meta["ai_err"] = err.Error()
		return cands, 0, meta
	}
	if !ok {
		meta["ai_enabled"] = false
		meta["ai_err"] = "GEMINI_API_KEY_not_set"
		return cands, 0, meta
	}
	meta["ai_enabled"] = true

	maxN := getenvInt("AI_REPAIR_MAX", 30)
	out = make([]Candidate, 0, len(cands))
	for _, it := range cands {
		if applied >= maxN {
			out = append(out, it)
			continue
		}
		if !needsAI(it) {
			out = append(out, it)
			continue
		}

		newEn, newZh, err := client.RepairPair(ctx, it.En, it.Zh, it.RawLine)
		if err == nil {
			if strings.TrimSpace(newEn) != "" {
				it.En = strings.TrimSpace(newEn)
			}
			if strings.TrimSpace(newZh) != "" {
				it.Zh = strings.TrimSpace(newZh)
			}
			it.Confidence = clamp01(max(it.Confidence, 0.9))
			it.MetaJSON = mergeMeta(it.MetaJSON, map[string]any{"ai_repaired": true})
			applied++
		} else {
			it.MetaJSON = mergeMeta(it.MetaJSON, map[string]any{"ai_repair_error": err.Error()})
		}
		out = append(out, it)
	}
	meta["ai_applied_n"] = applied
	meta["ai_max_n"] = maxN
	return out, applied, meta
}

func needsAI(c Candidate) bool {
	// Only repair obviously broken rows to control cost.
	if strings.TrimSpace(c.En) == "" {
		return false
	}
	if !looksLikeChinese(c.Zh) {
		return true
	}
	if len([]rune(strings.TrimSpace(c.Zh))) < 2 {
		return true
	}
	// Suspicious: original line has huge gaps and zh is very short.
	if strings.Contains(c.RawLine, "     ") && len([]rune(c.Zh)) <= 3 {
		return true
	}
	return false
}

func mergeMeta(old string, patch map[string]any) string {
	var m map[string]any
	if strings.TrimSpace(old) != "" {
		_ = json.Unmarshal([]byte(old), &m)
	}
	if m == nil {
		m = map[string]any{}
	}
	for k, v := range patch {
		m[k] = v
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func getenvInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return fallback
	}
	return n
}

func clamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func max(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}


package pdfextract

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

type PipelineOptions struct {
	ForceOCR bool
	AutoOCR  bool
	EnableAI bool
}

type PipelineResult struct {
	Candidates []Candidate
	Extractor  string // pdftotext_layout | pdftotext_plain | mutool_text | ocr
	MetaJSON   string // pipeline-level meta (JSON string)
}

func ExtractCandidates(ctx context.Context, pdfPath string, txtPath string, opts PipelineOptions) (PipelineResult, error) {
	// Force OCR path.
	if opts.ForceOCR {
		if err := runOCRMyPDF(ctx, pdfPath, txtPath, true); err != nil {
			return PipelineResult{}, err
		}
		cands, err := parseFromFile(txtPath, ParseOptions{DefaultUnit: "Unit1", Extractor: "ocr", Page: 0})
		if err != nil {
			return PipelineResult{}, err
		}
		cands, _, aiMeta := maybeAIRepair(ctx, cands, opts.EnableAI)
		meta := map[string]any{"force_ocr": true, "ai": aiMeta}
		return PipelineResult{Candidates: cands, Extractor: "ocr", MetaJSON: mustJSON(meta)}, nil
	}

	// Default: pdftotext layout first.
	layoutErr := runPDFToText(ctx, pdfPath, txtPath, true)
	layoutCands := []Candidate(nil)
	if layoutErr == nil {
		if c, err := parseFromFile(txtPath, ParseOptions{DefaultUnit: "Unit1", Extractor: "pdftotext_layout", Page: 0}); err == nil {
			layoutCands = c
		}
	}

	// Fallback: pdftotext plain.
	plainPath := strings.TrimSuffix(txtPath, ".txt") + "_plain.txt"
	plainErr := runPDFToText(ctx, pdfPath, plainPath, false)
	plainCands := []Candidate(nil)
	if plainErr == nil {
		if c, err := parseFromFile(plainPath, ParseOptions{DefaultUnit: "Unit1", Extractor: "pdftotext_plain", Page: 0}); err == nil {
			plainCands = c
		}
	}

	// Optional: MuPDF text extraction (often yields more stable CJK / reading order).
	mutoolPath := strings.TrimSuffix(txtPath, ".txt") + "_mutool.txt"
	mutoolErr := runMuToolText(ctx, pdfPath, mutoolPath)
	mutoolCands := []Candidate(nil)
	if mutoolErr == nil {
		if c, err := parseFromFile(mutoolPath, ParseOptions{DefaultUnit: "Unit1", Extractor: "mutool_text", Page: 0}); err == nil {
			mutoolCands = c
		}
	}

	best, bestExtractor, bestPath := pickBest(
		[]pickCand{
			{cands: layoutCands, extractor: "pdftotext_layout", path: txtPath},
			{cands: plainCands, extractor: "pdftotext_plain", path: plainPath},
			{cands: mutoolCands, extractor: "mutool_text", path: mutoolPath},
		},
	)

	// Auto OCR fallback if extraction quality is poor.
	if opts.AutoOCR && isPoor(best) {
		if err := runOCRMyPDF(ctx, pdfPath, txtPath, false); err == nil {
			if cands, err2 := parseFromFile(txtPath, ParseOptions{DefaultUnit: "Unit1", Extractor: "ocr", Page: 0}); err2 == nil && len(cands) >= len(best) {
				cands, _, aiMeta := maybeAIRepair(ctx, cands, opts.EnableAI)
				return PipelineResult{
					Candidates: cands,
					Extractor:  "ocr",
					MetaJSON: mustJSON(map[string]any{
						"auto_ocr":            true,
						"auto_ocr_reason":     "poor_quality",
						"before_extractor":    bestExtractor,
						"before_candidates_n": len(best),
						"after_candidates_n":  len(cands),
						"ai":                  aiMeta,
					}),
				}, nil
			}
		}
	}

	// Ensure chosen text is available at txtPath for debugging parity with existing behavior.
	if bestPath != txtPath {
		_ = copyFile(bestPath, txtPath)
	}

	best, _, aiMeta := maybeAIRepair(ctx, best, opts.EnableAI)

	meta := map[string]any{
		"layout_err":           errString(layoutErr),
		"plain_err":            errString(plainErr),
		"mutool_err":           errString(mutoolErr),
		"layout_candidates_n":  len(layoutCands),
		"plain_candidates_n":   len(plainCands),
		"mutool_candidates_n":  len(mutoolCands),
		"chosen_extractor":     bestExtractor,
		"chosen_candidates_n":  len(best),
		"auto_ocr":             opts.AutoOCR,
		"force_ocr":            opts.ForceOCR,
		"enable_ai_requested":  opts.EnableAI,
		"ai":                   aiMeta,
	}

	return PipelineResult{Candidates: best, Extractor: bestExtractor, MetaJSON: mustJSON(meta)}, nil
}

func runPDFToText(ctx context.Context, pdfPath, txtPath string, layout bool) error {
	args := []string{"-enc", "UTF-8", "-eol", "unix", "-nopgbrk"}
	if layout {
		args = append(args, "-layout")
	}
	args = append(args, pdfPath, txtPath)
	cmd := exec.CommandContext(ctx, "pdftotext", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("pdftotext: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func runMuToolText(ctx context.Context, pdfPath, txtPath string) error {
	if _, err := exec.LookPath("mutool"); err != nil {
		return fmt.Errorf("mutool_not_available: mutool_not_found")
	}
	_ = os.Remove(txtPath)
	// MuPDF: mutool draw -F text -o out.txt file.pdf
	cmd := exec.CommandContext(ctx, "mutool", "draw", "-F", "text", "-o", txtPath, pdfPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("mutool: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func runOCRMyPDF(ctx context.Context, pdfPath, txtPath string, force bool) error {
	if _, err := exec.LookPath("ocrmypdf"); err != nil {
		return fmt.Errorf("ocr_not_available: ocrmypdf_not_found")
	}
	ocrPDFPath := strings.TrimSuffix(txtPath, ".txt") + "_ocr.pdf"
	sidecarPath := strings.TrimSuffix(txtPath, ".txt") + "_ocr_sidecar.txt"
	_ = os.Remove(ocrPDFPath)
	_ = os.Remove(txtPath)
	_ = os.Remove(sidecarPath)

	args := []string{"-l", getenv("OCR_LANGS", "chi_sim+eng"), "--sidecar", sidecarPath}
	if force {
		args = append(args, "--force-ocr")
	} else {
		// Auto-fallback is conservative by default but still needs to improve
		// missing/broken CJK; redo OCR tends to be more effective than skip-text.
		args = append(args, "--redo-ocr")
	}
	args = append(args, pdfPath, ocrPDFPath)
	cmd := exec.CommandContext(ctx, "ocrmypdf", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("ocrmypdf: %w: %s", err, strings.TrimSpace(string(out)))
	}

	// Prefer re-extracting text from the OCR'ed PDF so we preserve layout/columns.
	// The raw sidecar is kept for debugging but is often reading-order-mixed.
	if err := runPDFToText(ctx, ocrPDFPath, txtPath, true); err == nil {
		return nil
	}
	// Fallback: if re-extract fails, keep the sidecar at txtPath.
	_ = copyFile(sidecarPath, txtPath)
	return nil
}

func parseFromFile(path string, opts ParseOptions) ([]Candidate, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ParseCandidatesFromReader(f, opts)
}

func pickBetter(layout, plain []Candidate, layoutPath, plainPath string) (best []Candidate, extractor string, path string) {
	// Default to layout.
	best = layout
	extractor = "pdftotext_layout"
	path = layoutPath

	if len(best) == 0 && len(plain) > 0 {
		return plain, "pdftotext_plain", plainPath
	}
	if len(plain) > len(best) {
		return plain, "pdftotext_plain", plainPath
	}
	if len(plain) == len(best) && avgConf(plain) > avgConf(best) {
		return plain, "pdftotext_plain", plainPath
	}
	return best, extractor, path
}

type pickCand struct {
	cands     []Candidate
	extractor string
	path      string
}

func pickBest(all []pickCand) (best []Candidate, extractor string, path string) {
	// IMPORTANT: "More candidates" is usually the strongest signal for vocab PDFs.
	// In practice we've seen MuPDF text look "cleaner" but miss rows; we should not
	// sacrifice a noticeable number of items just to gain a small quality delta.
	best = nil
	extractor = ""
	path = ""
	bestN := -1
	bestQPer := -1.0
	bestQ := -1.0

	// 1) First pass: gather basic stats.
	for _, it := range all {
		n := len(it.cands)
		if n > bestN {
			bestN = n
		}
	}

	// Heuristic:
	// - For "normal vocab tables" (usually <~200 rows), maximizing N is a strong signal.
	// - For huge candidate sets, N can be misleading (over-segmentation / wrong reading order).
	//   In that case prefer the extractor with the best overall qualityScore.
	if bestN > 200 {
		for _, it := range all {
			q := qualityScore(it.cands)
			n := len(it.cands)
			if q > bestQ+1e-9 || (absFloat(q-bestQ) <= 1e-9 && n > len(best)) {
				best = it.cands
				extractor = it.extractor
				path = it.path
				bestQ = q
				bestQPer = qualityScorePerItem(it.cands)
			}
		}
		if extractor == "" {
			return []Candidate(nil), "pdftotext_layout", all[0].path
		}
		return best, extractor, path
	}

	// 2) Default: pick the largest candidate set.
	for _, it := range all {
		n := len(it.cands)
		if n > len(best) {
			best = it.cands
			extractor = it.extractor
			path = it.path
			bestQPer = qualityScorePerItem(it.cands)
		}
	}

	// 3) If another extractor is "almost the same size", prefer the one with
	// better per-item quality (fewer obviously-broken zh, less heading-like zh).
	//
	// We use a tight threshold so we don't lose real vocab rows.
	for _, it := range all {
		n := len(it.cands)
		if n == 0 || len(best) <= 0 {
			continue
		}
		// within 1 item OR within 1% (whichever is larger)
		allowedLoss := 1
		if int(0.01*float64(len(best))) > allowedLoss {
			allowedLoss = int(0.01 * float64(len(best)))
		}
		if len(best)-n > allowedLoss {
			continue
		}
		qPer := qualityScorePerItem(it.cands)
		if qPer > bestQPer+1e-9 {
			best = it.cands
			extractor = it.extractor
			path = it.path
			bestQPer = qPer
		}
	}

	if extractor == "" {
		// should never happen, but keep behavior stable
		return []Candidate(nil), "pdftotext_layout", all[0].path
	}
	return best, extractor, path
}

var (
	reZhHeading = regexp.MustCompile(`^(?:Unit\s*\d+|[一二三四五六七八九十0-9]+[、\.．])`)
)

func qualityScore(c []Candidate) float64 {
	if len(c) == 0 {
		return 0
	}
	shortZh := 0
	headingZh := 0
	avgZh := 0.0
	for _, it := range c {
		z := strings.TrimSpace(it.Zh)
		zr := float64(len([]rune(z)))
		avgZh += zr
		if zr > 0 && zr < 4 {
			shortZh++
		}
		if looksLikeZhHeading(z) {
			headingZh++
		}
	}
	avgZh /= float64(len(c))
	shortRatio := float64(shortZh) / float64(len(c))
	headingRatio := float64(headingZh) / float64(len(c))

	// Core objective: maximize valid items while penalizing obvious heading/noise.
	// The weights are intentionally simple and adjustable via future tuning.
	base := float64(len(c))
	penalty := 1.0 - 0.45*headingRatio - 0.20*shortRatio
	if penalty < 0.5 {
		penalty = 0.5
	}
	return base*penalty + avgZh*0.5
}

func qualityScorePerItem(c []Candidate) float64 {
	n := len(c)
	if n == 0 {
		return 0
	}
	return qualityScore(c) / float64(n)
}

func looksLikeZhHeading(zh string) bool {
	zh = strings.TrimSpace(zh)
	if zh == "" {
		return true
	}
	if strings.HasPrefix(zh, "、") {
		return true
	}
	return reZhHeading.MatchString(zh)
}

func absFloat(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

func avgConf(c []Candidate) float64 {
	if len(c) == 0 {
		return 0
	}
	sum := 0.0
	for _, it := range c {
		sum += it.Confidence
	}
	return sum / float64(len(c))
}

func isPoor(c []Candidate) bool {
	// Extremely small number of candidates is almost always wrong for vocab PDFs.
	if len(c) < 10 {
		return true
	}
	// If many zh are missing/very short, it's likely extraction problems.
	bad := 0
	for _, it := range c {
		if len([]rune(it.Zh)) < 2 {
			bad++
		}
	}
	return float64(bad)/float64(len(c)) > 0.35
}

func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o644)
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// ensure unused import isn't introduced if we add path logic later
var _ = filepath.Separator


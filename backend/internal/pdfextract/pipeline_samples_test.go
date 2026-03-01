package pdfextract

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestExtractCandidates_SamplePDFs(t *testing.T) {
	if os.Getenv("RUN_PDF_SAMPLES") != "1" {
		t.Skip("set RUN_PDF_SAMPLES=1 to run sample PDF extraction tests")
	}

	samples := []string{
		filepath.Join("..", "..", "..", "developDocs", "pdfExtract", "files", "【新版】7 下知识点.pdf"),
		filepath.Join("..", "..", "..", "developDocs", "pdfExtract", "files", "【新版】8 下知识点.pdf"),
	}

	tmpDir := t.TempDir()
	for _, pdf := range samples {
		txt := filepath.Join(tmpDir, filepath.Base(pdf)+".txt")
		res, err := ExtractCandidates(context.Background(), pdf, txt, PipelineOptions{ForceOCR: false, AutoOCR: false, EnableAI: false})
		if err != nil {
			t.Fatalf("extract failed for %s: %v", pdf, err)
		}
		t.Logf("pdf=%s extractor=%s candidates=%d meta=%s", filepath.Base(pdf), res.Extractor, len(res.Candidates), res.MetaJSON)

		// Extra visibility: compare per-extractor quality scores on sample PDFs.
		layoutPath := filepath.Join(tmpDir, filepath.Base(pdf)+".layout.txt")
		plainPath := filepath.Join(tmpDir, filepath.Base(pdf)+".plain.txt")
		mutoolPath := filepath.Join(tmpDir, filepath.Base(pdf)+".mutool.txt")
		_ = runPDFToText(context.Background(), pdf, layoutPath, true)
		_ = runPDFToText(context.Background(), pdf, plainPath, false)
		_ = runMuToolText(context.Background(), pdf, mutoolPath)
		layoutC, _ := parseFromFile(layoutPath, ParseOptions{DefaultUnit: "Unit1", Extractor: "pdftotext_layout", Page: 0})
		plainC, _ := parseFromFile(plainPath, ParseOptions{DefaultUnit: "Unit1", Extractor: "pdftotext_plain", Page: 0})
		mutoolC, _ := parseFromFile(mutoolPath, ParseOptions{DefaultUnit: "Unit1", Extractor: "mutool_text", Page: 0})
		t.Logf("scores: layout n=%d q=%.2f | plain n=%d q=%.2f | mutool n=%d q=%.2f",
			len(layoutC), qualityScore(layoutC),
			len(plainC), qualityScore(plainC),
			len(mutoolC), qualityScore(mutoolC),
		)
		if len(res.Candidates) < 50 {
			t.Fatalf("too few candidates for %s: %d", pdf, len(res.Candidates))
		}
	}
}


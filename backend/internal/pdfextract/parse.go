package pdfextract

import (
	"bufio"
	"encoding/json"
	"io"
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"
)

var (
	reUnitHeader = regexp.MustCompile(`(?i)\bUnit\s*(\d+)\b`)
	reGap        = regexp.MustCompile(`[ \t]{2,}`)
	reOnlyNum    = regexp.MustCompile(`^\d{1,4}$`)
	reIdxPrefix  = regexp.MustCompile(`^(\d{1,4})\s+(.+)$`)
	reFixCJKGap  = regexp.MustCompile(`([\p{Han}])\s+([\p{Han}])`)
)

type Candidate struct {
	Unit       string
	En         string
	Zh         string
	RawLine    string
	Page       int
	Confidence float64
	MetaJSON   string
}

type ParseOptions struct {
	DefaultUnit string
	Extractor   string // e.g. pdftotext_layout / pdftotext_plain / ocr
	Page        int    // 0 if unknown
}

func mergeMetaJSON(old string, patch map[string]any) string {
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

func ParseCandidatesFromReader(r io.Reader, opts ParseOptions) ([]Candidate, error) {
	if opts.DefaultUnit == "" {
		opts.DefaultUnit = "Unit1"
	}
	if opts.Extractor == "" {
		opts.Extractor = "unknown"
	}

	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 2*1024*1024)

	currentUnit := opts.DefaultUnit
	var out []Candidate

	// Some PDFs (or some extractors like mutool) output items as 3+ lines:
	// idx\n en\n zh(1..n lines)\n blank.
	pendingIdx := ""
	pendingEn := ""
	var pendingZh []string
	pendingIndent := 0
	// Some PDFs output idx+en on one line, and zh on the next line(s) (no idx repeated).
	pendingGapIdx := ""
	pendingGapEn := ""
	pendingGapIndent := 0
	pendingGapRaw := ""
	pendingGapZhPrefix := ""
	flushPending := func(why string) {
		if strings.TrimSpace(pendingIdx) == "" {
			pendingIdx, pendingEn, pendingZh, pendingIndent = "", "", nil, 0
			return
		}
		enField := cleanEn(pendingEn)
		zhField := cleanZh(strings.Join(pendingZh, " "))
		if enField != "" && zhField != "" && looksLikeEnglish(enField) && looksLikeChinese(zhField) {
			reasons := []string{why}
			conf := score(enField, zhField, reasons)
			raw := strings.TrimSpace(strings.Join(append([]string{pendingIdx, enField}, pendingZh...), " "))
			meta := mustJSON(map[string]any{
				"extractor": opts.Extractor,
				"page":      opts.Page,
				"reasons":   reasons,
				"indent":    pendingIndent,
				"idx":       pendingIdx,
			})
			out = append(out, Candidate{
				Unit:       currentUnit,
				En:         enField,
				Zh:         zhField,
				RawLine:    raw,
				Page:       opts.Page,
				Confidence: clamp01(max(conf, 0.9)),
				MetaJSON:   meta,
			})
		}
		pendingIdx, pendingEn, pendingZh, pendingIndent = "", "", nil, 0
	}
	flushPendingGap := func() {
		pendingGapIdx, pendingGapEn, pendingGapIndent, pendingGapRaw = "", "", 0, ""
		pendingGapZhPrefix = ""
	}

	// Some legitimate Chinese definitions include Latin letters (A/B/X, units, etc.).
	// We treat a line as "definition-like" if it contains CJK and CJK dominates.
	isLikelyZhLine := func(s string) bool {
		s = norm.NFKC.String(s)
		han := 0
		latin := 0
		for _, r := range s {
			if isCJK(r) {
				han++
				continue
			}
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
				latin++
			}
		}
		// Require at least some CJK; allow a few Latin letters (e.g. "A/B/X-ray").
		if han == 0 {
			return false
		}
		// Prefer 2+ Han to avoid accidental captures.
		if han < 2 && latin > 0 {
			return false
		}
		return han >= latin
	}

	isCarryZhLine := func(s string) bool {
		s = strings.TrimSpace(s)
		if s == "" {
			return false
		}
		if strings.ContainsAny(s, "0123456789") {
			return false
		}
		if !isLikelyZhLine(s) || looksLikeEnglish(s) {
			return false
		}
		// Common headings/noise in these PDFs.
		if strings.HasPrefix(s, "、") || strings.Contains(s, "重要表达") || strings.Contains(s, "重点句") {
			return false
		}
		return true
	}

	// Some PDFs contain vertical margin text which becomes many consecutive
	// single-Han lines. We treat those as noise blocks and skip aggressively.
	singleHanRun := 0

	// Orphan lines that likely belong to the next numbered item (rare but happens
	// when PDF reading order is odd). Keep only the last 2 lines.
	lastOutIdx := -1
	lastOutIndent := 0
	linesSinceLastOut := 999
	lastOutAllowZhCont := false
	type carryZh struct {
		text   string
		indent int
	}
	var carry []carryZh

	for sc.Scan() {
		rawLine := strings.TrimRight(sc.Text(), "\r\n")
		line := strings.TrimSpace(rawLine)
		if line == "" {
			// Blank line often separates blocks (mutool output). Some PDFs insert a blank
			// line between English and Chinese; only flush when we already collected zh.
			if pendingIdx != "" && pendingEn != "" && len(pendingZh) > 0 {
				flushPending("triple_lines")
			}
			singleHanRun = 0
			continue
		}

		if m := reUnitHeader.FindStringSubmatch(line); m != nil {
			// Unit header is a hard boundary.
			if pendingIdx != "" {
				flushPending("triple_lines")
			}
			currentUnit = "Unit" + m[1]
			singleHanRun = 0
			flushPendingGap()
			continue
		}

		indent := countLeadingSpaces(rawLine)
		if lastOutIdx >= 0 {
			linesSinceLastOut++
		}

		// If we have a pending "idx+en but no zh yet", try to attach current line as zh.
		if pendingGapIdx != "" {
			// If a new idx line begins, drop the pending gap to avoid mis-attachment.
			if reOnlyNum.MatchString(line) || reIdxPrefix.MatchString(line) {
				flushPendingGap()
			} else if !strings.ContainsAny(line, "0123456789") && isLikelyZhLine(line) && !looksLikeEnglish(line) &&
				indent >= pendingGapIndent-8 && (indent-pendingGapIndent) <= 120 {
				enField := cleanEn(pendingGapEn)
				zhField := cleanZh(strings.TrimSpace(pendingGapZhPrefix + " " + line))
				if enField != "" && zhField != "" && looksLikeEnglish(enField) && looksLikeChinese(zhField) {
					reasons := []string{"gap_pending_zh_next_line"}
					conf := score(enField, zhField, reasons)
					meta := mustJSON(map[string]any{
						"extractor": opts.Extractor,
						"page":      opts.Page,
						"reasons":   reasons,
					})
					out = append(out, Candidate{
						Unit:       currentUnit,
						En:         enField,
						Zh:         zhField,
						RawLine:    strings.TrimSpace(pendingGapRaw + " " + rawLine),
						Page:       opts.Page,
						Confidence: clamp01(max(conf, 0.9)),
						MetaJSON:   meta,
					})
					lastOutIdx = len(out) - 1
					lastOutIndent = indent
					linesSinceLastOut = 0
					lastOutAllowZhCont = true
				}
				flushPendingGap()
				continue
			}
		}

		// Triple-line mode:
		// idx-only line starts a new item, next English line, then 1..n Chinese lines.
		if reOnlyNum.MatchString(line) {
			// New item starts; flush any previous pending item.
			if pendingIdx != "" {
				flushPending("triple_lines")
			}
			pendingIdx = line
			pendingEn = ""
			pendingZh = nil
			pendingIndent = indent
			continue
		}
		if pendingIdx != "" && pendingEn == "" {
			// Expect English line.
			if looksLikeEnglish(line) {
				pendingEn = line
				continue
			}
			// Unexpected; drop the pending block to avoid mis-attachment.
			pendingIdx, pendingEn, pendingZh, pendingIndent = "", "", nil, 0
			// continue with normal parsing for this line
		} else if pendingIdx != "" && pendingEn != "" {
			// Collect Chinese lines until a blank line or a new idx line.
			if isLikelyZhLine(line) {
				pendingZh = append(pendingZh, line)
				continue
			}
			// Some mutool outputs wrap long English across multiple lines before zh starts.
			if len(pendingZh) == 0 && looksLikeEnglish(line) && !isLikelyZhLine(line) {
				pendingEn = strings.TrimSpace(pendingEn + " " + line)
				continue
			}
			// Non-Chinese line ends the block; flush and continue normal parsing.
			flushPending("triple_lines")
			// continue with normal parsing for this line
		}

		// Noise filter: consecutive lines that are a single Han character.
		if isSingleHan(line) {
			singleHanRun++
			if singleHanRun >= 2 {
				continue
			}
		} else {
			singleHanRun = 0
		}

		cols := splitByGap(line)
		cols = explodeIndexCols(cols)
		if len(cols) == 0 {
			continue
		}

		// Continuation merge:
		// Only enable for entries created via "pending gap zh" (idx+en, zh in following line),
		// to avoid incorrectly merging unrelated zh-only lines into previous items.
		if lastOutIdx >= 0 && lastOutAllowZhCont && linesSinceLastOut <= 2 {
			if !strings.ContainsAny(line, "0123456789") && isLikelyZhLine(line) && !looksLikeEnglish(line) &&
				indent >= lastOutIndent-8 && (indent-lastOutIndent) <= 120 {
				out[lastOutIdx].Zh = cleanZh(out[lastOutIdx].Zh + " " + line)
				out[lastOutIdx].Confidence = clamp01(max(out[lastOutIdx].Confidence, 0.9))
				out[lastOutIdx].MetaJSON = mergeMetaJSON(out[lastOutIdx].MetaJSON, map[string]any{"merged_continuation": true})
				lastOutIndent = indent
				linesSinceLastOut = 0
				continue
			}
		}

		// Support "two entries in one line" by consuming repeated triples:
		// [idx en zh idx en zh ...]
		consumedAny := false
		for i := 0; i < len(cols); {
			if !reOnlyNum.MatchString(cols[i]) {
				break
			}
			if i+1 >= len(cols) {
				break
			}
			idxStr := cols[i]
			_ = idxStr // reserved for future
			enField := strings.TrimSpace(cols[i+1])

			var zhParts []string
			if i+2 < len(cols) {
				zhParts = append(zhParts, strings.TrimSpace(cols[i+2]))
			}
			// pdftotext -layout often splits a single Chinese definition into multiple "columns".
			// Merge all following columns until the next index as part of zh.
			j := i + 3
			for ; j < len(cols); j++ {
				if reOnlyNum.MatchString(cols[j]) {
					break
				}
				zhParts = append(zhParts, strings.TrimSpace(cols[j]))
			}
			zhField := strings.TrimSpace(strings.Join(zhParts, " "))

			// If the "zh field" looks like another index, treat as missing zh.
			if zhField != "" && reOnlyNum.MatchString(zhField) {
				zhField = ""
			}

			enField = cleanEn(enField)
			zhField = cleanZh(zhField)

			if enField != "" && zhField != "" && looksLikeEnglish(enField) && looksLikeChinese(zhField) {
				reasons := []string{"split_by_gap"}
				conf := score(enField, zhField, reasons)
				meta := mustJSON(map[string]any{
					"extractor": opts.Extractor,
					"page":      opts.Page,
					"reasons":   reasons,
				})
				out = append(out, Candidate{
					Unit:       currentUnit,
					En:         enField,
					Zh:         zhField,
					RawLine:    rawLine,
					Page:       opts.Page,
					Confidence: conf,
					MetaJSON:   meta,
				})
				lastOutIdx = len(out) - 1
				lastOutIndent = indent
				linesSinceLastOut = 0
				lastOutAllowZhCont = false
				consumedAny = true
			} else if enField != "" && looksLikeEnglish(enField) && pendingGapIdx == "" {
				// Keep a pending entry for next-line zh attachment.
				pendingGapIdx = idxStr
				pendingGapEn = enField
				pendingGapIndent = indent
				if len(carry) > 0 {
					var pref []string
					for _, it := range carry {
						// Only use carry lines that are visually aligned to the zh column (to the right).
						if it.indent >= indent {
							pref = append(pref, it.text)
						}
					}
					if len(pref) > 0 {
						pendingGapZhPrefix = strings.Join(pref, " ")
						pendingGapRaw = strings.TrimSpace(strings.Join(pref, " ") + " " + rawLine)
					} else {
						pendingGapRaw = rawLine
					}
				} else {
					pendingGapRaw = rawLine
				}
				carry = nil
				lastOutAllowZhCont = false
				consumedAny = true
			}

			i = j
		}
		if consumedAny {
			continue
		}

		// Keep recent standalone zh lines as carry-over (for the next idx+en row that lacks zh).
		if isCarryZhLine(line) {
			carry = append(carry, carryZh{text: line, indent: indent})
			if len(carry) > 2 {
				carry = carry[len(carry)-2:]
			}
			continue
		}
	}

	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func splitByGap(s string) []string {
	parts := reGap.Split(s, -1)
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func explodeIndexCols(cols []string) []string {
	// pdftotext sometimes outputs "10 expect sb..." as a single column because
	// the gap between index and English is only one space. We split those.
	out := make([]string, 0, len(cols)+2)
	for _, c := range cols {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		if reOnlyNum.MatchString(c) {
			out = append(out, c)
			continue
		}
		if m := reIdxPrefix.FindStringSubmatch(c); m != nil && looksLikeEnglish(m[2]) {
			out = append(out, m[1], strings.TrimSpace(m[2]))
			continue
		}
		out = append(out, c)
	}
	return out
}

func countLeadingSpaces(s string) int {
	n := 0
	for _, r := range s {
		if r == ' ' || r == '\t' {
			n++
			continue
		}
		break
	}
	return n
}

func isSingleHan(s string) bool {
	if s == "" {
		return false
	}
	rs := []rune(s)
	if len(rs) != 1 {
		return false
	}
	return isCJK(rs[0])
}

func isCJK(r rune) bool {
	return (r >= 0x4e00 && r <= 0x9fff) ||
		(r >= 0x3400 && r <= 0x4dbf) ||
		(r >= 0xf900 && r <= 0xfaff)
}

func looksLikeEnglish(s string) bool {
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			return true
		}
	}
	return false
}

func looksLikeChinese(s string) bool {
	for _, r := range s {
		if isCJK(r) {
			return true
		}
	}
	return false
}

func cleanEn(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	// collapse whitespace
	s = strings.Join(strings.Fields(s), " ")
	// strip trailing punctuation that often appears in PDFs
	s = strings.Trim(s, "·•.。；;，,")
	return strings.TrimSpace(s)
}

func cleanZh(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	// reduce whitespace, but keep normal spaces between non-CJK tokens
	s = strings.Join(strings.Fields(s), " ")
	// Normalize compatibility forms (e.g. Kangxi radicals from mutool) into
	// standard Han characters for better parsing and display.
	s = norm.NFKC.String(s)
	// glue spaces between Han characters (often means "broken Chinese")
	for {
		next := reFixCJKGap.ReplaceAllString(s, "$1$2")
		if next == s {
			break
		}
		s = next
	}
	// Common placeholder patterns in these textbooks; some extractors drop the "人".
	s = strings.ReplaceAll(s, "帮助某做某事", "帮助某人做某事")
	s = strings.Trim(s, "·•.。；;，,")
	return strings.TrimSpace(s)
}

func score(en, zh string, reasons []string) float64 {
	score := 0.0
	if looksLikeEnglish(en) && len(en) >= 2 && len(en) <= 80 {
		score += 0.45
	}
	if looksLikeChinese(zh) && len([]rune(zh)) >= 2 {
		score += 0.45
	}
	if len(reasons) > 0 {
		score += 0.1
	}
	if score > 1 {
		score = 1
	}
	if score < 0 {
		score = 0
	}
	return score
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}


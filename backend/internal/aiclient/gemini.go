package aiclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

type GeminiClient struct {
	apiKey     string
	model      string
	baseURL    string
	httpClient *http.Client
}

func NewGeminiFromEnv() (*GeminiClient, bool, error) {
	key := strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
	if key == "" {
		return nil, false, nil
	}
	model := strings.TrimSpace(os.Getenv("GEMINI_MODEL"))
	if model == "" {
		model = "gemini-flash-latest"
	}
	baseURL := strings.TrimSpace(os.Getenv("GEMINI_BASE_URL"))
	if baseURL == "" {
		baseURL = "https://generativelanguage.googleapis.com"
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	if p := strings.TrimSpace(os.Getenv("GEMINI_PROXY_URL")); p != "" {
		u, err := url.Parse(p)
		if err != nil {
			return nil, false, fmt.Errorf("invalid GEMINI_PROXY_URL: %w", err)
		}
		transport.Proxy = http.ProxyURL(u)
	}

	return &GeminiClient{
		apiKey:  key,
		model:   model,
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout:   20 * time.Second,
			Transport: transport,
		},
	}, true, nil
}

func (c *GeminiClient) RepairPair(ctx context.Context, en string, zh string, raw string) (newEn string, newZh string, err error) {
	// Keep the task narrow: clean & re-align, do not hallucinate.
	prompt := strings.TrimSpace(fmt.Sprintf(`
你是一个“PDF 词条清洗器”。输入来自 PDF 文本抽取，可能存在：多余空格、中文被空格打散、分隔符混乱、序号残留。
请遵循规则：
1) 不要编造不存在的含义；不要凭空补全缺失的词（如不确定就保持原样）。
2) 只做“清洗与重排”：去噪、合并中文单字间空格、去掉序号、统一标点。
3) 输出必须是严格 JSON：{"en":"...","zh":"..."}（不要代码块、不要额外文字）。

原始行: %q
解析 en: %q
解析 zh: %q
`, raw, en, zh))

	body := map[string]any{
		"contents": []any{
			map[string]any{
				"parts": []any{
					map[string]any{"text": prompt},
				},
			},
		},
	}
	b, _ := json.Marshal(body)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		fmt.Sprintf("%s/v1beta/models/%s:generateContent", strings.TrimRight(c.baseURL, "/"), c.model),
		bytes.NewReader(b),
	)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-goog-api-key", c.apiKey)

	res, err := c.httpClient.Do(req)
	if err != nil {
		return "", "", err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		data, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		return "", "", fmt.Errorf("gemini_http_%d: %s", res.StatusCode, strings.TrimSpace(string(data)))
	}

	data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return "", "", err
	}
	text := extractGeminiText(string(data))
	if text == "" {
		return "", "", errors.New("gemini_empty_response")
	}

	var out struct {
		En string `json:"en"`
		Zh string `json:"zh"`
	}
	j := firstJSONObject(text)
	if j == "" {
		return "", "", fmt.Errorf("gemini_unparsable: %q", text)
	}
	if err := json.Unmarshal([]byte(j), &out); err != nil {
		return "", "", fmt.Errorf("gemini_bad_json: %w: %q", err, j)
	}
	return strings.TrimSpace(out.En), strings.TrimSpace(out.Zh), nil
}

func extractGeminiText(raw string) string {
	// Minimal extraction: navigate the common response format.
	var resp struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		return ""
	}
	if len(resp.Candidates) == 0 || len(resp.Candidates[0].Content.Parts) == 0 {
		return ""
	}
	return resp.Candidates[0].Content.Parts[0].Text
}

var reJSONObject = regexp.MustCompile(`\{[\s\S]*\}`)

func firstJSONObject(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") {
		return s
	}
	// Fallback: find the first {...} block.
	if m := reJSONObject.FindString(s); m != "" {
		return strings.TrimSpace(m)
	}
	return ""
}


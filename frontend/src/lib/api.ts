export class ApiError extends Error {
  status: number;
  code: string;
  constructor(status: number, code: string) {
    super(code);
    this.status = status;
    this.code = code;
  }
}

function trimTrailingSlash(s: string): string {
  return s.endsWith("/") ? s.slice(0, -1) : s;
}

// For long-running operations (notably OCR during PDF import), Next.js rewrites
// may time out (~30s) when proxying to the backend. In those cases, prefer
// calling the backend directly from the browser.
function directBackendUrlForLongOps(): string | null {
  const env =
    process.env.NEXT_PUBLIC_BACKEND_URL ||
    process.env.NEXT_PUBLIC_DIRECT_BACKEND_URL;
  if (env) return trimTrailingSlash(env);

  if (typeof window === "undefined") return null;
  const { protocol, hostname, port } = window.location;
  if (port === "3000") {
    // Default backend port in this project (see deployment docs).
    return `${protocol}//${hostname}:8080`;
  }
  return null;
}

const ERROR_ZH: Record<string, string> = {
  bad_request: "请求参数有误",
  username_invalid: "用户名长度需要在 3-64 个字符之间",
  password_invalid: "密码长度需要在 6-128 个字符之间",
  username_taken: "用户名已被注册",
  invalid_credentials: "用户名或密码错误",
  not_authenticated: "请先登录",
  invalid_session: "登录已过期，请重新登录",
  db_error: "服务器错误，请稍后重试",
  not_found: "资源不存在",
  vocab_set_not_found: "词库集合不存在",
  vocab_set_id_required: "请选择词库集合",
  file_required: "请选择文件",
  pdftotext_failed: "PDF 解析失败，请确保为可复制文本的 PDF",
  parse_failed: "文本解析失败",
  ocr_not_available: "OCR 未安装或不可用（请联系管理员安装 ocrmypdf/tesseract）",
  ocr_failed: "OCR 处理失败，请稍后重试或关闭 OCR",
  no_items: "没有有效的词条",
  direction_invalid: "方向参数无效",
  question_type_invalid: "题型参数无效",
  units_required: "请至少选择一个单元",
  no_vocab_in_range: "所选范围内没有词条",
  question_not_found: "题目不存在",
  user_answer_required: "请输入答案",
};

export function errorMessage(code: string): string {
  return ERROR_ZH[code] || code;
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    ...init,
    credentials: "include",
  });
  if (!res.ok) {
    const body = await res.json().catch(() => ({ error: "unknown" }));
    throw new ApiError(res.status, body.error || "unknown");
  }
  return res.json();
}

function json(body: unknown): RequestInit {
  return {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  };
}

// ── Auth ──

export function register(username: string, password: string) {
  return request<{ id: number; username: string }>(
    "/api/auth/register",
    json({ username, password })
  );
}

export function login(username: string, password: string) {
  return request<{ id: number; username: string }>(
    "/api/auth/login",
    json({ username, password })
  );
}

export function logout() {
  return request<{ ok: boolean }>("/api/auth/logout", { method: "POST" });
}

export function getMe() {
  return request<{ id: number; username: string }>("/api/me");
}

// ── VocabSet ──

export interface VocabSetBrief {
  id: number;
  name: string;
  created_at: string;
}

export interface UnitStat {
  unit: string;
  count: number;
}

export interface VocabSetDetail {
  id: number;
  name: string;
  total: number;
  unit_stats: UnitStat[];
}

export function listVocabSets() {
  return request<{ items: VocabSetBrief[] }>("/api/vocab-sets");
}

export function createVocabSet(name: string) {
  return request<{ id: number; name: string }>(
    "/api/vocab-sets",
    json({ name })
  );
}

export function getVocabSet(id: number) {
  return request<VocabSetDetail>(`/api/vocab-sets/${id}`);
}

// ── Import ──

export interface Candidate {
  id: number;
  unit: string;
  en: string;
  zh: string;
  raw_line: string;
  page?: number;
  confidence?: number;
  meta_json?: string;
}

export interface ImportCandidatesResponse {
  status?: string;
  items: Candidate[];
}

export function createImport(
  vocabSetId: number,
  file: File,
  opts?: { force_ocr?: boolean; auto_ocr?: boolean; ai_repair?: boolean }
) {
  const buildForm = () => {
    const form = new FormData();
    form.append("vocab_set_id", String(vocabSetId));
    form.append("file", file);
    if (opts?.force_ocr) form.append("force_ocr", "true");
    if (opts?.auto_ocr) form.append("auto_ocr", "true");
    if (opts?.ai_repair) form.append("ai_repair", "true");
    return form;
  };
  const directBase = directBackendUrlForLongOps();
  const directUrl = directBase ? `${directBase}/api/imports` : null;

  const doRequest = (url: string) =>
    request<{ import_id: number; candidates: number; status?: string }>(url, {
      method: "POST",
      body: buildForm(),
    });

  // Prefer direct backend for long ops, but fall back to same-origin proxy when:
  // - network/proxy blocks non-standard port (e.g. 8080)
  // - direct backend is unreachable
  if (directUrl) {
    return doRequest(directUrl).catch((err) => {
      if (err instanceof ApiError && [502, 503, 504].includes(err.status)) {
        return doRequest("/api/imports");
      }
      // "Failed to fetch" / CORS / blocked port
      if (!(err instanceof ApiError)) {
        return doRequest("/api/imports");
      }
      throw err;
    });
  }
  return doRequest("/api/imports");
}

export function listImportCandidates(importId: number) {
  return request<ImportCandidatesResponse>(`/api/imports/${importId}/candidates`);
}

export function confirmImport(
  importId: number,
  items: { unit: string; en: string; zh: string }[]
) {
  return request<{ ok: boolean; inserted: number }>(
    `/api/imports/${importId}/confirm`,
    json({ items })
  );
}

// ── Practice ──

export interface PracticeQuestion {
  id: number;
  prompt: string;
  direction: string;
  question_type: string;
  options: string[] | null;
  answered?: boolean;
  user_answer?: string;
  is_correct?: boolean;
}

export interface WrongItem {
  question_id: number;
  prompt: string;
  correct_answer: string;
  user_answer: string;
  question_type: string;
  direction: string;
  options: string[] | null;
}

export function createPracticeSession(params: {
  vocab_set_id: number;
  units: string[];
  count: number;
  direction: string;
  question_type: string;
}) {
  return request<{ session_id: number; questions: PracticeQuestion[] }>(
    "/api/practice-sessions",
    json(params)
  );
}

export function getPracticeSession(id: number) {
  return request<{
    session_id: number;
    mode: string;
    questions: PracticeQuestion[];
  }>(`/api/practice-sessions/${id}`);
}

export function submitAnswer(
  sessionId: number,
  questionId: number,
  userAnswer: string,
  durationMs: number
) {
  return request<{ ok: boolean; is_correct: boolean }>(
    `/api/practice-sessions/${sessionId}/answers`,
    json({ question_id: questionId, user_answer: userAnswer, duration_ms: durationMs })
  );
}

export function getPracticeResult(id: number) {
  return request<{
    session_id: number;
    total: number;
    correct: number;
    accuracy: number;
    wrongs: WrongItem[];
  }>(`/api/practice-sessions/${id}/result`);
}

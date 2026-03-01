# 后端 API 参考

> 基础路径: `/api`，通过前端 Next.js rewrites 代理（浏览器请求 `:3000/api/*`）

## 认证

所有标注 🔒 的接口需要 `wrc_session` cookie（JWT）。未认证返回 `401 {"error":"not_authenticated"}`。

## 端点列表

### Auth

| 方法 | 路径 | 认证 | 说明 |
|------|------|------|------|
| POST | `/api/auth/register` | | 注册 |
| POST | `/api/auth/login` | | 登录（设置 cookie） |
| POST | `/api/auth/logout` | | 登出（清除 cookie） |
| GET | `/api/me` | 🔒 | 当前用户信息 |

**POST /api/auth/register**
```json
// Request
{"username": "string (3-64)", "password": "string (6-128)"}
// Response 200
{"id": 1, "username": "demo"}
// Errors: username_invalid, password_invalid, username_taken
```

**POST /api/auth/login**
```json
// Request
{"username": "string", "password": "string"}
// Response 200 (Set-Cookie: wrc_session=<jwt>)
{"id": 1, "username": "demo"}
// Errors: invalid_credentials
```

### 词库集合 (VocabSet)

| 方法 | 路径 | 认证 | 说明 |
|------|------|------|------|
| GET | `/api/vocab-sets` | 🔒 | 列出当前用户的词库集合 |
| POST | `/api/vocab-sets` | 🔒 | 创建词库集合 |
| GET | `/api/vocab-sets/:id` | 🔒 | 词库集合详情（含 unit 统计） |

**GET /api/vocab-sets/:id**
```json
// Response 200
{
  "id": 1, "name": "八下知识点", "total": 91,
  "unit_stats": [{"unit": "Unit1", "count": 42}, {"unit": "Unit2", "count": 49}]
}
```

### 导入 (Import)

| 方法 | 路径 | 认证 | 说明 |
|------|------|------|------|
| POST | `/api/imports` | 🔒 | 上传 PDF，解析为候选词条 |
| GET | `/api/imports/:id/candidates` | 🔒 | 获取候选词条列表 |
| POST | `/api/imports/:id/confirm` | 🔒 | 确认导入（候选 → 正式词条） |

**POST /api/imports** (multipart/form-data)
```
字段: vocab_set_id (uint), file (PDF文件)
Response 200: {"import_id": 3, "candidates": 91}
```

**POST /api/imports/:id/confirm**
```json
// Request
{"items": [{"unit": "Unit1", "en": "play the flute", "zh": "演奏长笛"}, ...]}
// Response 200
{"ok": true, "inserted": 91}
```

### 练习 (Practice)

| 方法 | 路径 | 认证 | 说明 |
|------|------|------|------|
| POST | `/api/practice-sessions` | 🔒 | 创建练习 |
| GET | `/api/practice-sessions/:id` | 🔒 | 获取练习详情（含题目和已答状态） |
| POST | `/api/practice-sessions/:id/answers` | 🔒 | 提交单题答案 |
| GET | `/api/practice-sessions/:id/result` | 🔒 | 练习结果（正确率+错题） |

**POST /api/practice-sessions**
```json
// Request
{
  "vocab_set_id": 1,
  "units": ["Unit1", "Unit2"],
  "count": 10,
  "direction": "en_to_zh",      // en_to_zh | zh_to_en
  "question_type": "mcq"        // mcq | input
}
// Response 200
{
  "session_id": 1,
  "questions": [
    {"id": 1, "prompt": "absence", "direction": "en_to_zh", "question_type": "mcq",
     "options": ["缺席", "能力", "放弃", "吸收"]}
  ]
}
```

**POST /api/practice-sessions/:id/answers**
```json
// Request
{"question_id": 1, "user_answer": "缺席", "duration_ms": 3000}
// Response 200
{"ok": true, "is_correct": true}
```

**GET /api/practice-sessions/:id/result**
```json
// Response 200
{
  "session_id": 1, "total": 10, "correct": 8, "accuracy": 0.8,
  "wrongs": [{"question_id": 3, "prompt": "abandon", "correct_answer": "放弃",
              "user_answer": "缺席", "question_type": "mcq", "direction": "en_to_zh"}]
}
```

## 错误码对照

| 错误码 | 含义 |
|--------|------|
| bad_request | 请求参数有误 |
| username_taken | 用户名已被注册 |
| invalid_credentials | 用户名或密码错误 |
| not_found | 资源不存在 |
| vocab_set_not_found | 词库集合不存在 |
| pdftotext_failed | PDF 解析失败 |
| no_items | 没有有效词条 |
| no_vocab_in_range | 所选范围内没有词条 |
| db_error | 数据库错误 |

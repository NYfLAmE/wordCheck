# 部署与运维

## 服务器信息

| 项 | 值 |
|----|-----|
| 云厂商 | 阿里云 ECS |
| 公网 IP | 120.79.200.170 |
| 系统 | Ubuntu 24.04, linux 6.8 |
| CPU | 2 核 |
| 内存 | 1.6 GB (实际)，2 GB swap |
| 磁盘 | 40 GB (已用 ~8 GB) |

## 当前运行方式：原生运行

因内存仅 1.6GB，使用原生运行而非 Docker。

### 启动后端

```bash
cd /root/projects/wordRandomCheck/backend
EXTRA_ORIGINS="http://120.79.200.170:3000" ./bin/server
```

如需重新编译：
```bash
rm -f bin/server
GOMAXPROCS=1 GOPROXY=https://goproxy.cn,direct go build -p 1 -o ./bin/server ./cmd/api
```

### 启动前端

```bash
cd /root/projects/wordRandomCheck/frontend
BACKEND_URL=http://localhost:8080 NODE_OPTIONS="--max-old-space-size=384" npm run dev
```

### 安装前端依赖

```bash
# 必须先确保 swap 可用（低内存机器强烈建议 swappiness>0）
sysctl vm.swappiness=60
sync && echo 3 > /proc/sys/vm/drop_caches
NODE_OPTIONS="--max-old-space-size=256" npm install --maxsockets 2 --registry https://registry.npmmirror.com
```

## 后端环境变量

| 变量 | 默认值 | 说明 |
|------|--------|------|
| APP_ADDR | :8080 | 监听地址 |
| DB_DSN | wrc:wrcpass@tcp(127.0.0.1:3306)/word_random_check?... | MySQL 连接串 |
| JWT_SECRET | dev-secret-change-me | JWT 签名密钥 |
| COOKIE_NAME | wrc_session | Cookie 名 |
| COOKIE_SECURE | false | 是否仅 HTTPS |
| COOKIE_SAMESITE | Lax | SameSite 策略 |
| FRONTEND_ORIGIN | http://localhost:3000 | CORS 主允许源 |
| EXTRA_ORIGINS | (空) | CORS 额外允许源（逗号分隔） |
| UPLOAD_DIR | ./data/uploads | PDF 上传目录 |
| OCR_LANGS | chi_sim+eng | OCR 语言（仅当安装并启用 OCR 时） |
| GEMINI_API_KEY | (空) | 外部 AI（Gemini）API Key（仅当启用 AI 修复时配置） |
| GEMINI_MODEL | gemini-flash-latest | Gemini 模型名 |
| GEMINI_BASE_URL | https://generativelanguage.googleapis.com | Gemini API Base URL |
| GEMINI_PROXY_URL | (空) | Gemini 代理（可选；也可用 HTTP_PROXY/HTTPS_PROXY） |
| AI_REPAIR_MAX | 30 | 单次导入最多 AI 修复条目数（成本保护） |

### AI（Gemini）启用方式（用于“AI 修复”开关）

后端仅在你上传 PDF 时勾选 `ai_repair=true` 才会触发 AI 调用；未勾选时即使配置了 Key 也不会产生费用。

推荐直接在 `backend/.env` 配置（然后重启后端进程生效）：

```bash
# 必填：Key
GEMINI_API_KEY=你的key

# 可选：模型（默认 gemini-flash-latest）
GEMINI_MODEL=gemini-flash-latest

# 可选：Base URL（默认官方）
GEMINI_BASE_URL=https://generativelanguage.googleapis.com

# 可选：代理（等价于 curl -x）
GEMINI_PROXY_URL=http://127.0.0.1:7897

# 成本保护：单次导入最多修复 N 条（默认 30）
AI_REPAIR_MAX=30
```

对应 Gemini API 的 REST 调用格式可参考官方文档：[Gemini API Docs](https://ai.google.dev/gemini-api/docs)。

## PDF/OCR 依赖（系统包）

基础文本抽取依赖（必需）：

```bash
sudo apt update
sudo apt install -y poppler-utils mupdf-tools
```

OCR 回退依赖（可选；仅当你在导入时勾选“强制 OCR/自动回退 OCR”才需要）：

```bash
sudo apt update
sudo apt install -y ocrmypdf tesseract-ocr tesseract-ocr-chi-sim
```

## 前端环境变量

| 变量 | 默认值 | 说明 |
|------|--------|------|
| BACKEND_URL | http://localhost:8080 | 后端地址(服务端 rewrite 用) |

## Docker 运行（备用）

`docker-compose.yml` 已配置，包含 mysql + backend + frontend 三个服务。需先安装 Docker。

```bash
docker compose up --build
```

## 低内存注意事项

- 运行任何 npm/go 操作前务必 `free -h` 检查内存
- swappiness 建议设置为 60（历史上曾被设为 0，会导致 swap 基本不工作，峰值更容易触发 OOM）
- npm install 限制：`--maxsockets 2` + `NODE_OPTIONS="--max-old-space-size=256"`
- go build 建议单并发：`GOMAXPROCS=1` + `go build -p 1`（避免峰值过高）
- **绝不能同时运行** npm install 和 go build
- 构建 go 二进制时，如发现 `go build` 未覆写旧文件，先 `rm -f bin/server` 再 build

## 阿里云安全组

需要放行以下端口的入站规则：

| 端口 | 协议 | 用途 |
|------|------|------|
| 3000 | TCP | 前端 |
| 8080 | TCP | 后端（可选，直接访问 API 调试用） |

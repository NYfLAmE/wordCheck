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
GOPROXY=https://goproxy.cn,direct go build -o ./bin/server ./cmd/api
```

### 启动前端

```bash
cd /root/projects/wordRandomCheck/frontend
BACKEND_URL=http://localhost:8080 NODE_OPTIONS="--max-old-space-size=384" npm run dev
```

### 安装前端依赖

```bash
# 必须先确保 swap 可用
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
- swappiness 必须 > 0（默认被设为 0）
- npm install 限制：`--maxsockets 2` + `NODE_OPTIONS="--max-old-space-size=256"`
- go build 通常安全，约需 200-400MB
- **绝不能同时运行** npm install 和 go build
- 构建 go 二进制时，如发现 `go build` 未覆写旧文件，先 `rm -f bin/server` 再 build

## 阿里云安全组

需要放行以下端口的入站规则：

| 端口 | 协议 | 用途 |
|------|------|------|
| 3000 | TCP | 前端 |
| 8080 | TCP | 后端（可选，直接访问 API 调试用） |

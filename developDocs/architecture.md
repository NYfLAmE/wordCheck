# 系统架构

## 技术栈

| 层 | 技术 | 版本 |
|----|------|------|
| 后端 | Go + Gin + GORM | Go 1.25 (toolchain auto-download from 1.22) |
| 数据库 | MySQL | 8.0 (原生安装) |
| 前端 | Next.js + TypeScript + Tailwind CSS | Next 14.2, React 18, Node 18 |
| PDF 解析 | pdftotext (poppler-utils) | 系统包 |

## 服务拓扑

```
[浏览器] ─── http://公网IP:3000 ───> [Next.js Dev Server :3000]
                                          │
                                          │ rewrites /api/* → localhost:8080/api/*
                                          ▼
                                     [Go Backend :8080]
                                          │
                                          ▼
                                     [MySQL :3306]
```

- 前端通过 Next.js `rewrites` 代理所有 `/api/*` 请求到后端，浏览器只与 `:3000` 交互
- 后端直接连接本地 MySQL

## 认证方式

JWT 存储在 HttpOnly Cookie (`wrc_session`)，有效期 7 天。前端 `src/middleware.ts` 根据 cookie 做路由保护：未登录访问 `/app/*` 重定向到 `/login`。

## 目录结构

```
wordRandomCheck/
├── backend/                     # Go 后端
│   ├── cmd/api/main.go          # 入口
│   ├── internal/
│   │   ├── auth/auth.go         # JWT 签发/验证, bcrypt 密码
│   │   ├── config/config.go     # 环境变量配置
│   │   ├── db/                  # 数据库连接 + AutoMigrate
│   │   ├── httpserver/
│   │   │   ├── router.go        # 路由定义 + CORS
│   │   │   ├── middleware.go    # authRequired 中间件
│   │   │   ├── handlers_auth.go # 注册/登录/登出/me
│   │   │   ├── handlers_vocab.go    # 词库集合 CRUD
│   │   │   ├── handlers_import.go   # PDF 上传/解析/确认导入
│   │   │   └── handlers_practice.go # 练习创建/答题/结果
│   │   └── models/models.go    # GORM 模型定义
│   ├── bin/server               # 编译产物
│   ├── data/uploads/            # 上传的 PDF 和解析的 txt
│   ├── .env                     # 运行时环境变量
│   ├── Dockerfile               # Docker 构建(备用)
│   └── go.mod
├── frontend/                    # Next.js 前端
│   ├── src/
│   │   ├── app/
│   │   │   ├── layout.tsx       # 根布局
│   │   │   ├── page.tsx         # / → redirect /app
│   │   │   ├── login/page.tsx
│   │   │   ├── register/page.tsx
│   │   │   └── app/             # 认证后区域
│   │   │       ├── layout.tsx   # 导航栏 + UserContext
│   │   │       ├── page.tsx     # 仪表盘(词库列表)
│   │   │       ├── vocab-sets/[id]/page.tsx
│   │   │       ├── import/[id]/page.tsx
│   │   │       └── practice/{new,[id],[id]/result}/page.tsx
│   │   ├── lib/api.ts           # 所有 API 调用封装
│   │   └── middleware.ts        # 路由保护
│   ├── next.config.mjs          # rewrites 代理配置
│   ├── package.json
│   └── Dockerfile               # Docker 构建(备用)
├── docker-compose.yml           # Docker 编排(备用)
└── developDocs/                 # 本文档目录
```

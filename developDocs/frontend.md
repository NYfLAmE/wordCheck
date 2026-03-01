# 前端页面与路由

> Next.js 14 App Router, TypeScript, Tailwind CSS
> 所有交互页面为 `"use client"` 组件

## 路由表

| 路径 | 文件 | 认证 | 功能 |
|------|------|------|------|
| `/` | `src/app/page.tsx` | 否 | 服务端 redirect → `/app` |
| `/login` | `src/app/login/page.tsx` | 否 | 登录表单 |
| `/register` | `src/app/register/page.tsx` | 否 | 注册表单（含确认密码） |
| `/app` | `src/app/app/page.tsx` | 🔒 | 仪表盘：词库集合列表 + 新建 |
| `/app/vocab-sets/:id` | `src/app/app/vocab-sets/[id]/page.tsx` | 🔒 | 词库详情：unit 统计、导入 PDF（可选 OCR/AI 开关）、开始练习 |
| `/app/import/:id` | `src/app/app/import/[id]/page.tsx` | 🔒 | 候选词条审核：可编辑表格、批量设 unit、显示解析置信度、确认导入 |
| `/app/practice/new` | `src/app/app/practice/new/page.tsx` | 🔒 | 新建练习：选词库/unit/题数/方向/题型 |
| `/app/practice/:id` | `src/app/app/practice/[id]/page.tsx` | 🔒 | 答题界面：进度条、选择/输入、实时反馈 |
| `/app/practice/:id/result` | `src/app/app/practice/[id]/result/page.tsx` | 🔒 | 练习结果：正确率 + 错题回顾 |

## 路由保护

`src/middleware.ts` — Next.js middleware：
- 访问 `/app/*` 无 `wrc_session` cookie → 302 到 `/login`
- 访问 `/login` 或 `/register` 有 cookie → 302 到 `/app`

## App 布局

`src/app/app/layout.tsx`：
- 调用 `GET /api/me` 验证登录态
- 提供 `UserContext`（id, username）
- 顶部导航栏：logo "WordCheck"、用户名、退出按钮

## API 客户端

`src/lib/api.ts`：
- 封装所有后端 API 调用（fetch + credentials: include）
- 导出 `ApiError` 类和 `errorMessage()` 中文错误映射
- 类型定义：`VocabSetBrief`, `VocabSetDetail`, `Candidate`, `PracticeQuestion`, `WrongItem` 等
- 导入接口为异步：审核页会读取 `status`，仅当 `status === "processing"` 才启动轮询刷新候选列表

## API 代理

`next.config.mjs` 配置 rewrites：
```
/api/:path*  → ${BACKEND_URL}/api/:path*
/healthz     → ${BACKEND_URL}/healthz
```
`BACKEND_URL` 默认 `http://localhost:8080`

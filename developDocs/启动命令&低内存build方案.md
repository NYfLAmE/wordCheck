## 目标

在 **2G 内存 + 需要 swap 补充** 的服务器上，安全地重启/构建前后端，确保运行的是**最新代码**，避免因为 OOM 导致 SSH 断开。

---

## 重启后端（确保是最新代码）

### 1) 拉取最新代码（如果你是从远端更新）
```bash
cd /root/projects/wordRandomCheck
git pull
```

### 2) 停掉旧的后端进程
- **如果你是在当前终端前台跑着**：直接 `Ctrl+C`
- **如果是后台/不确定**（二选一）：

```bash
pkill -f "/root/projects/wordRandomCheck/backend/bin/server" || true
```

或

```bash
pkill -f "bin/server" || true
```

### 3) 重新编译（关键：先删掉旧二进制，避免“没覆盖成功”）
```bash
cd /root/projects/wordRandomCheck/backend
rm -f bin/server
GOMAXPROCS=1 GOPROXY=https://goproxy.cn,direct go build -p 1 -o ./bin/server ./cmd/api
```

### 4) 重新启动后端
```bash
EXTRA_ORIGINS="http://120.79.200.170:3000" ./bin/server
```

> 注意：你截图里的命令像是连在一起了（缺少空格/换行/`&&`），建议按上面分行执行，避免实际没重启成功。

---

## 重启前端（确保是最新代码）

### 1) 停掉旧的前端进程
- 前台运行：`Ctrl+C`
- 后台/不确定：
```bash
pkill -f "next dev" || true
```

### 2)（可选）如果依赖有变更，重新安装
```bash
cd /root/projects/wordRandomCheck/frontend
NODE_OPTIONS="--max-old-space-size=256" npm install --maxsockets 2 --registry https://registry.npmmirror.com
```

### 3) 启动前端（指向本机后端）
```bash
BACKEND_URL=http://localhost:8080 NODE_OPTIONS="--max-old-space-size=384" npm run dev
```

---

## 确保“跑的就是最新代码”的要点
- **后端必须重新 `go build`** 后再启动（且先 `rm -f bin/server`）。
- **前端代码改动**：`npm run dev` 会热更新；但如果你改了依赖/配置，建议**重启 dev server**，必要时重装依赖。
- **低内存机器**：不要同时跑 `npm install` 和 `go build`（文档里也提到过）。

---

## Swap 与低内存运行（务必配置）

### 为什么 swap 可能一直是 0B？

常见原因：
- **`vm.swappiness = 0`**：内核极不愿意使用 swap，往往会先回收 page cache；遇到瞬时峰值更容易触发 OOM
- `free -h` 的 “used” 包含大量 **page cache/buffer**，并不等于“进程真的占满了内存”

### 建议设置

临时生效（重启后失效）：
```bash
sudo sysctl vm.swappiness=60
```

永久生效：
```bash
echo "vm.swappiness=60" | sudo tee /etc/sysctl.d/99-wrc.conf
sudo sysctl -p /etc/sysctl.d/99-wrc.conf
```

---

## 先把 swap 策略改到“能救命”的状态（推荐）
把 swappiness 调到 60（你文档里也提过这个经验值）：

```bash
sudo sysctl vm.swappiness=60
```

如果要永久生效（重启不丢）：

```bash
echo "vm.swappiness=60" | sudo tee /etc/sysctl.d/99-wrc.conf
sudo sysctl -p /etc/sysctl.d/99-wrc.conf
```

> 这一步非常轻量，不会吃内存，但能显著降低“内存峰值直接把服务/SSH 打掉”的概率。

---

---

## 低内存 Build 建议（Go / Node）

### 1) 编译前先“减负”（避免同时跑前端+编译）
建议你先暂时停掉前端 dev（可选但强烈建议）：
- 在前端终端里 `Ctrl+C`，或：
```bash
pkill -f "next dev" || true
```

### 2) 低并发编译后端（关键参数：`-p 1` + `GOMAXPROCS=1`）
```bash
cd /root/projects/wordRandomCheck/backend
rm -f bin/server
GOMAXPROCS=1 GOPROXY=https://goproxy.cn,direct go build -p 1 -o ./bin/server ./cmd/api
```

### 3) 重启后端
```bash
pkill -f "/root/projects/wordRandomCheck/backend/bin/server" || true
EXTRA_ORIGINS="http://120.79.200.170:3000" ./bin/server
```

---

## 如何判断“现在适不适合 build”

```bash
free -h
swapon --show
```

建议经验阈值（保守）：
- `available` < 150MiB：先停掉 Next dev、释放缓存，再 build
- swap 必须启用，且 swappiness > 0
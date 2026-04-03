# Video Distribution Platform

当前仓库已经开始按新的双端结构重构：

- [server](C:\Users\Administrator\Desktop\video\server)
  - Go 后端
  - 使用 Go `net/http` + `chi` 路由 + `modernc.org/sqlite`
  - 负责 SQLite、阿里云 OSS、登录鉴权、部门权限、视频领取 / 下载 / 清理逻辑
- [web](C:\Users\Administrator\Desktop\video\web)
  - Vite + React 前端
  - 画面与原来的 Next.js 版本保持一致

数据库仍然沿用 SQLite，但默认位置已经收拢到 `server/data/dev.db`，数据库结构说明也已经搬到 `server/docs/service-and-database.md`。

## 当前状态

- 视频上传、自动封面、上传进度条
- 下载列表 Grid / List 切换
- 登录、持久化会话、注册待审核
- 部门隔离 + 公共池
- 管理员可管理部门、人员、注册审批和全部视频
- 领取锁定 / 释放 / 下载即软删除
- 每小时自动清理 `deleted` 资源

## 启动方式

### 1. 启动 Go 后端

```bash
cd server
go mod tidy
go run ./cmd/api
```

如果要给 Linux 服务器发包，可以直接用：

```powershell
cd C:\Users\Administrator\Desktop\video\server
powershell -ExecutionPolicy Bypass -File .\scripts\build-linux.ps1
```

打包后上传：

```text
server/release/linux-amd64
```

然后在 Linux 服务器里通过 `pm2` 运行目录内的 `ecosystem.config.cjs`。

### 2. 启动 Vite 前端

```bash
cd web
npm install
npm run dev
```

默认开发代理会把 `web` 的 `/api/*` 请求转发到 `http://localhost:8080`。

如果线上静态站点挂在子路径，例如 `https://www.shanglaike.com/web/video/`，构建前给 `web` 配置：

```bash
VITE_APP_BASE=/web/video/
VITE_API_BASE_URL=/api/video
```

这样前端资源和路由会走 `/web/video/`，接口会走 `/api/video/...`。

## 环境变量

- 后端模板：
  - [server/.env.example](C:\Users\Administrator\Desktop\video\server\.env.example)
- 前端模板：
  - [web/.env.example](C:\Users\Administrator\Desktop\video\web\.env.example)

## 备注

- 新主线结构已经切到 `server/` 和 `web/`。
- 这台机器没有安装 Go，所以我目前只能完成 Go 代码落盘和静态校对，没法在本地实际跑 `go build`。

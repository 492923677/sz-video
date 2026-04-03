# Server

Go 后端，负责：

- SQLite 数据访问
- 阿里云 OSS 上传、签名下载和删除
- 按部门 / 公共池的视频权限隔离
- 基于服务端会话的持久化登录与 Cookie 鉴权
- 注册申请、管理员审核、人员与部门管理
- 每小时清理 `deleted` 资源

## 服务使用的技术

- Go 1.23
- `net/http` 作为 HTTP 服务基础
- `github.com/go-chi/chi/v5` 负责路由
- `github.com/go-chi/cors` 处理跨域
- `modernc.org/sqlite` 直接操作 SQLite
- `golang.org/x/crypto/bcrypt` 负责密码哈希
- 阿里云 OSS Go SDK 负责上传、签名下载和删除对象

## 数据库位置

- 默认数据库路径：`server/data/dev.db`
- 表结构说明文档：`server/docs/service-and-database.md`

## 启动

```bash
go mod tidy
go run ./cmd/api
```

第一次启动会自动补齐 `videos` 表和索引。

## Windows 打 Linux 包

在 [server/scripts/build-linux.ps1](C:\Users\Administrator\Desktop\video\server\scripts\build-linux.ps1) 里已经准备好一键脚本：

```powershell
cd C:\Users\Administrator\Desktop\video\server
powershell -ExecutionPolicy Bypass -File .\scripts\build-linux.ps1
```

默认会输出到：

```text
server/release/linux-amd64
```

里面会包含：

- `video-server`
- `.env.example`
- `.env`（如果本地存在）
- `data/dev.db`（如果本地存在）
- `ecosystem.config.cjs`

如果你的 Linux 服务器是 ARM，可以这样打包：

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\build-linux.ps1 -Arch arm64
```

## PM2 运行

上传整个发布目录到 Linux 服务器后，在该目录执行：

```bash
chmod +x ./video-server
pm2 start ecosystem.config.cjs
pm2 save
pm2 startup
```

默认的 PM2 配置文件是：

- [server/deploy/ecosystem.config.cjs](C:\Users\Administrator\Desktop\video\server\deploy\ecosystem.config.cjs)

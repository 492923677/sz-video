# Web

Vite + React 前端，界面与原来的 Next.js 版本保持一致，接口统一请求 `server/` 提供的 Go API。

## 启动

```bash
npm install
npm run dev
```

默认开发代理会把 `/api/*` 转发到 `http://localhost:8080`。

如果你前后端分开部署，可以配置：

```bash
VITE_API_BASE_URL=https://your-api.example.com
```

如果你的静态站点部署在子路径下，例如：

```text
https://www.shanglaike.com/web/video/
```

可以在生产环境使用：

```bash
VITE_APP_BASE=/web/video/
VITE_API_BASE_URL=https://www.shanglaike.com/api/video

```

这样前端路由会挂在 `/web/video/` 下，接口会请求到：

```text
https://www.shanglaike.com/api/video/api/auth/session
```

# Service And Database

## 服务技术栈

- Go 1.23
- `net/http`
- `github.com/go-chi/chi/v5`
- `github.com/go-chi/cors`
- `modernc.org/sqlite`
- `golang.org/x/crypto/bcrypt`
- 阿里云 OSS Go SDK

## 服务职责

- 提供登录、注册申请、会话鉴权、上传、列表、领取、释放、下载、后台管理和清理接口
- 使用 SQLite 保存视频元数据
- 使用 SQLite 保存部门、用户、会话与待审核账号
- 使用阿里云 OSS 保存视频文件和封面文件
- 使用服务端 Session + HttpOnly Cookie 做持久化登录
- 每小时自动清理 `status = deleted` 的 OSS 对象和数据库记录

## 数据库位置

- 默认数据库文件：`server/data/dev.db`
- 可通过环境变量 `DATABASE_URL` 覆盖
- 推荐格式：`file:./data/dev.db`

## 表结构

### departments

- `id`: 部门主键
- `name`: 部门名称
- `slug`: 内部唯一标识
- `created_at`: 创建时间
- `archived_at`: 归档时间，可为空

### users

- `id`: 用户主键
- `username`: 登录用户名
- `display_name`: 显示名
- `password_hash`: bcrypt 密码哈希
- `role`: `admin` 或 `member`
- `status`: `pending`、`active` 或 `disabled`
- `department_id`: 部门外键，可为空
- `approved_at`: 审核通过时间，可为空
- `created_at`: 创建时间
- `updated_at`: 更新时间

### sessions

- `id`: 会话主键
- `user_id`: 用户外键
- `token_hash`: 仅保存会话 token 的哈希值
- `expires_at`: 过期时间
- `created_at`: 创建时间
- `last_seen_at`: 最近访问时间

### videos

字段说明：

- `id`: 视频主键
- `title`: 标题
- `description`: 描述，可为空
- `original_filename`: 原始文件名
- `video_mime_type`: 视频 MIME 类型
- `cover_mime_type`: 封面 MIME 类型，可为空
- `size_bytes`: 文件大小
- `object_key`: OSS 中的视频对象键
- `cover_object_key`: OSS 中的封面对象键，可为空
- `department_id`: 归属部门，可为空
- `visibility_scope`: `department` 或 `public`
- `uploaded_by_user_id`: 上传者用户 ID
- `status`: `active` 或 `deleted`
- `claim_session_id`: 当前领取会话，可为空
- `claim_expires_at`: 领取过期时间，可为空
- `deleted_at`: 软删除时间，可为空
- `created_at`: 创建时间
- `updated_at`: 更新时间

索引说明：

- `status, created_at`
- `claim_expires_at`

## 关键业务规则

- 上传成功后才写入数据库，避免数据库记录指向不存在的 OSS 文件
- 部门账号只能访问本部门和公共池视频，管理员可以访问全部视频
- 注册只会创建 `pending` 账号，必须由管理员审批后才可登录
- 登录采用服务端 Session 表 + HttpOnly Cookie，浏览器关闭后仍可保持会话
- 领取时写入 `claim_session_id` 和 `claim_expires_at`，让其他可访问用户暂时不可领取
- 关闭弹窗或页面时可以主动释放领取
- 真正点击下载时才把 `status` 改成 `deleted`
- 清理任务每小时扫描一次 `deleted` 记录，删除 OSS 对象后再删数据库行

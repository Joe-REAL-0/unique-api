# Unique API 开发规划

## 项目概述

基于 One API-fork 的个人 API 中转站，去除积分系统和账号系统，保留核心的 API 代理能力。

---

## 一、数据库表结构调整

### 当前数据库表（One API原始）

| 表名 | 说明 | 处理方式 |
|------|------|---------|
| users | 用户账号 | **删除**（单用户模式不需要） |
| abilities | 用户积分/配额 | **删除** |
| tokens | API Tokens | **删除**（仅1个全局Token） |
| channels | 渠道配置 | **保留** |
| options | 系统配置 | **保留** |
| redemptions | 兑换码 | **删除** |
| logs | 请求日志 | **保留** |
| channel_billings | 渠道计费 | **保留** 或简化 |

### 精简后数据库表

| 表名 | 说明 | 字段 |
|------|------|------|
| channels | 渠道配置 | id, name, type, endpoint, key, models, priority, weight, enabled |
| options | 系统配置 | id, key, value |
| logs | 请求日志 | id, token_id, created_at, type, model_name, prompt_tokens, completion_tokens, latency, status_code, error |

### Token 表简化方案

原来：`tokens` 表（多用户多Token）

```
id, user_id, key, name, limit, used, expires_at, created_at
```

单用户模式后：环境变量配置

```env
# .env
API_TOKEN=sk-xxxxxxxxxxxxxxxx
```

不再需要 tokens 表，所有请求使用同一个 Token 验证。

---

## 二、API接口变更

### 当前 API 接口列表（One API 原始）

#### 用户相关（含废弃/需删除）
| 方法 | 路径 | 说明 | 处理 |
|------|------|------|------|
| POST | /api/user/register | 用户注册 | ❌ 删除 |
| POST | /api/user/login | 用户登录 | ❌ 删除 |
| GET | /api/user/logout | 登出 | ❌ 删除 |
| POST | /api/user/reset | 重置密码 | ❌ 删除 |
| GET | /api/user/self | 获取自身信息 | 简化→返回固定信息 |
| PUT | /api/user/self | 更新自身信息 | ❌ 删除 |
| DELETE | /api/user/self | 删除自身 | ❌ 删除 |
| GET | /api/user/token | 生成访问Token | ❌ 删除 |

#### 管理相关（需删除）
| 方法 | 路径 | 说明 | 处理 |
|------|------|------|------|
| GET | /api/admin/users | 用户列表 | ❌ 删除 |
| GET | /api/admin/users/:id | 用户详情 | ❌ 删除 |
| POST | /api/admin/users | 创建用户 | ❌ 删除 |
| PUT | /api/admin/users | 更新用户 | ❌ 删除 |
| DELETE | /api/admin/users/:id | 删除用户 | ❌ 删除 |
| POST | /api/admin/topup | 充值积分 | ❌ 删除 |

#### Token/积分相关（需删除）
| 方法 | 路径 | 说明 | 处理 |
|------|------|------|------|
| GET | /api/user/aff | 邀请返利 | ❌ 删除 |
| POST | /api/user/topup | 充值 | ❌ 删除 |

#### 渠道相关
| 方法 | 路径 | 说明 | 处理 |
|------|------|------|------|
| GET | /api/channel | 渠道列表 | ✅ 保留 |
| GET | /api/channel/search | 搜索渠道 | ✅ 保留 |
| POST | /api/channel | 创建渠道 | ✅ 保留 |
| PUT | /api/channel/:id | 更新渠道 | ✅ 保留 |
| DELETE | /api/channel/:id | 删除渠道 | ✅ 保留 |

#### 选项配置
| 方法 | 路径 | 说明 | 处理 |
|------|------|------|------|
| GET | /api/option | 获取配置 | ✅ 保留 |
| PUT | /api/option | 更新配置 | ✅ 保留 |

#### OpenAI 兼容接口（核心，需保留）
| 方法 | 路径 | 说明 | 处理 |
|------|------|------|------|
| POST | /v1/chat/completions | 对话补全 | ✅ 保留 |
| GET | /v1/models | 模型列表 | ✅ 保留 |
| POST | /v1/completions (legacy) | 补全 | ✅ 保留 |
| POST | /v1/embeddings | 向量嵌入 | ✅ 保留 |

#### OAuth相关（需删除）
| 方法 | 路径 | 说明 | 处理 |
|------|------|------|------|
| GET | /api/oauth/github | GitHub登录 | ❌ 删除 |
| GET | /api/oauth/oidc | OIDC登录 | ❌ 删除 |
| GET | /api/oauth/lark | 飞书登录 | ❌ 删除 |
| GET | /api/oauth/wechat | 微信登录 | ❌ 删除 |

### 精简后 API 接口

```
✅ 保留的接口：
├── POST /api/auth/verify       # 🆕 Token 验证
├── GET  /api/status              # 系统状态
├── GET  /api/models            # 可用模型列表
├── GET  /api/channel          # 渠道列表
├── POST /api/channel         # 添加渠道
├── PUT  /api/channel/:id     # 更新渠道
├── DELETE /api/channel/:id   # 删除渠道
├── GET  /api/option         # 获取配置
├── PUT  /api/option         # 更新配置
├── GET  /api/logs           # 请求日志
│
├── POST /v1/chat/completions   # 核心接口
├── GET  /v1/models
├── POST /v1/embeddings
│
└── (可选) GET /dashboard     # Web管理面板（需认证）

❌ 删除的接口：
├── 所有 /api/user/* (除了基础的)
├── 所有 /api/admin/*
├── 所有 /api/oauth/*
├── /api/user/token
├── /api/user/aff
├── /api/user/topup
```

---

## 三、环境变量配置

```env
# .env 示例

# 必需
API_TOKEN=sk-your-secret-token-here

# 可选（复用API_TOKEN）
# ADMIN_PASSWORD可以不设置，默认用API_TOKEN

# 数据库（可选，目前仍需SQLite存储渠道配置）
DATABASE_PATH=./data/one-api.db

# 端口
PORT=3000
```

---

## 四、前端页面调整

### 认证方案设计

采用简单的 Token 登录认证方式，无需用户名/密码，无需账号系统：

```
┌─────────────────────────────────────────────────────┐
│  用户访问应用                                        │
│      │                                               │
│      ├── 首页/Dashboard：公开访问，展示用量等信息      │
│      │                                               │
│      └── 管理功能（渠道、日志、设置）：需认证           │
│             │                                        │
│             ├── 未登录 → 重定向到 /login              │
│             │     └── 输入 Token → POST /api/auth     │
│             │           └── 成功 → 存储 Token 到      │
│             │                localStorage            │
│             │                → 跳转回目标页面          │
│             │                                        │
│             └── 已登录 → Token 存在 localStorage      │
│                   └── 所有 API 请求携带               │
│                      Authorization: Bearer <token>   │
└─────────────────────────────────────────────────────┘
```

**Token 存储方式**：

| 方式 | 说明 |
|------|------|
| 写入 `.env` (REACT_APP_API_TOKEN) | ❌ 废弃：编译时写入，不安全且不可动态修改 |
| 用户登录后存入 localStorage | ✅ 推荐：用户手动输入 Token，前端持久化存储 |

**认证流程**：
1. 环境变量 `API_TOKEN=sk-xxx` 仅配置在后端
2. 前端启动时不携带任何 Token（删除 `.env` 中的 `REACT_APP_API_TOKEN`）
3. 用户访问首页（Dashboard）无需登录，可查看用量概览
4. 用户点击管理功能（渠道、日志、设置）时，检查 localStorage 中是否有 token
5. 无 token → 重定向到 `/login` → 用户输入 Token → 前端调用 `POST /api/auth/verify` 验证
6. 验证通过 → 存储 token 到 localStorage → 跳转到目标页面
7. 后续所有需要认证的 API 请求自动携带 `Authorization: Bearer <token>`

**后端需新增接口**：
| 方法 | 路径 | 说明 |
|------|------|------|
| POST | /api/auth/verify | 验证 Token 是否有效，返回成功/失败 |

### 需新增/修改的后端接口

在 "二、API接口变更" 的精简后接口中增加：

```
✅ 新增接口：
└── POST /api/auth/verify       # Token 验证（与 API_TOKEN 环境变量比对）
```

### 页面与路由规划

```
web/default/src/pages/
├── Home/              ✅ Dashboard 首页（公开访问，展示用量统计）
├── Login/             🆕 Token 登录页（用户输入 API Token 进行认证）
├── Channel/           🔒 渠道管理（需登录）
├── Log/               🔒 日志查看（需登录）
├── Setting/           🔒 系统配置（需登录）
├── About/             ✅ 关于页（公开访问）
└── NotFound/          ✅ 404页面
```

### 路由权限设计

| 路径 | 页面 | 权限 |
|------|------|------|
| `/` | Home/Dashboard | 公开 |
| `/login` | Login 登录页 | 公开 |
| `/about` | About 关于 | 公开 |
| `/channel` | Channel 渠道管理 | 🔒 需登录 |
| `/channel/add` | 添加渠道 | 🔒 需登录 |
| `/channel/edit/:id` | 编辑渠道 | 🔒 需登录 |
| `/log` | Log 日志 | 🔒 需登录 |
| `/setting` | Setting 设置 | 🔒 需登录 |

### 组件调整
```
web/default/src/components/
├── Header.js          → 简化：移除用户切换、积分显示，添加登出按钮
├── Footer.js          → 简化：移除备案号等
├── ProtectedRoute.js  🆕 路由守卫组件：未登录时重定向到 /login
└── AuthContext.js     🆕 认证状态管理：token 读写、登录/登出
```

### 需废弃/删除的内容
- `REACT_APP_API_TOKEN` 环境变量（前端不再使用，改为用户手动输入）
- `UserContext/` 目录（已被 AuthContext 替代）
- `user.constants.js`（已删除）
- `PrivateRoute.js`（已被 ProtectedRoute 替代）

---

## 五、执行顺序

### 第1步：后端改造
1. 修改环境变量读取逻辑（支持单Token）
2. 删除用户相关的数据库表迁移
3. 删除/简化用户相关API
4. 删除Token表相关逻辑

### 第2步：快捷重置令牌功能
添加环境变量热重载或API接口：
- 方式A：修改 `.env` 文件+重启服务
- 方式B：调用 API 接口重置Token

```bash
# 快捷重置Token API
curl -X POST /api/token/reset \
  -H "Authorization: Bearer sk-old-token" \
  -d '{"new_token":"sk-new-token"}'
```

### 第3步：前端改造
1. 删除用户管理相关死代码（UserContext、user.constants 等）
2. 创建 AuthContext 认证状态管理（token 读写、登录/登出）
3. 创建 ProtectedRoute 路由守卫组件
4. 创建 Login 页面（Token 输入 + 验证）
5. 修改 auth-header.js：改为从 localStorage 读取 token，不再从环境变量读取
6. 修改 Header：添加登出按钮，根据登录状态显示不同菜单
7. 配置路由：公开路由（/, /about, /login）vs 保护路由（/channel, /log, /setting）
8. 简化 Dashboard/Home 页面
9. 清理 Settings 页面（移除 OAuth/SMTP/注册开关等）
10. 美化整体 UI 样式

### 第4步：测试
1. 测试API调用是否正常
2. 测试Web管理界面
3. 测试渠道切换

---

## 六、Time预估

| 任务 | 工作量 |
|------|--------|
| 后端API精简 | 2-3h |
| 数据库调整 | 1h |
| 前端页面删减 | 1-2h |
| 测试验证 | 1h |
| **总计** | **5-7h** |

---

## 七、macOS 快捷部署

### 7.1 直接运行（推荐）
```bash
# 1. 下载为macOS arm64编译的可执行文件（tar.gz压缩包）
curl -L -o unique-api.tar.gz https://example.com/downloads/unique-api_darwin_arm64.tar.gz

# 2. 解压
tar -xzf unique-api.tar.gz

# 3. 给执行权限
chmod +x unique-api

# 4. 运行
./unique-api
```

### 7.2 Docker容器
```bash
# 构建镜像
docker build -t unique-api:latest .

# 运行容器
docker run -d \
  --name unique-api \
  -p 3000:3000 \
  -v $(pwd)/data:/app/data \
  -e API_TOKEN=sk-your-token-here \
  unique-api:latest
```
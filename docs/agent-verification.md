# 工作室验收

日期：2026-12-19  
测试库：`127.0.0.1:5432/media_hub_agent_test`（未连接生产库）

## 命令

```bash
# Node 需满足 ^24.22.3 || >=26.13.1
bash scripts/setup-harness.sh

cd backend
go test ./...
go vet ./...

# 隔离 API
DSH_ENABLED=true \
DATABASE_URL='postgres://jessdy@127.0.0.1:5432/media_hub_agent_test?sslmode=disable' \
HTTP_ADDR=':18088' \
go run ./cmd/server

# 隔离前端
cd frontend && npx vite --config vite.agent.config.ts
```

## 检查项

| 项 | 期望 |
|---|---|
| `/studio` | 侧栏可进入，iframe 完成 token 登录 |
| 品牌插件 | 左上角显示「创作」，会话底部可见「沫沫工作台 创作」，空白对话标题旁无 DeepSeek 标志 |
| 内置插件 | 插件页中 `media-hub-dsh` 标为内置，不能关闭或卸载 |
| 账号工作区 | 侧栏「工作区」改为「账号」，每个账号对应一个工作区，不能再手动添加文件夹 |
| 员工市场 | dsh 左侧可打开「员工市场」，把 CEO、排版编辑、选题策划、数据复盘以及自定义模板雇佣到指定账号；查看已雇员工时，技能、记忆、MCP 只展示，没有添加入口 |
| 账号页 | 点击左侧账号，展示该账号已雇员工和创作定位，可修改员工名字，也可删除已雇员工；创作定位与员工名单共享给账号内所有子 agent |
| 内容同步 | dsh 已发布笔记出现在总览的内容库、发布动态和数据趋势，也出现在数据看板的当日发帖 |
| 模型 | 设置页已配置模型可在工作室选用并发消息 |
| 设置页 | 拉取 `/models`、勾选添加、删除仍可用 |
| `/api/v1/ai` | 404 |
| 生产 `:8088` | 不带 `DSH_ENABLED` 重启 |

## 回退

1. 设置 `DSH_ENABLED=false`。旧 `/api/accounts` `/api/posts` `/api/metrics` 保持原样。
2. 历史 `ai_*` 表保留，不执行 DROP。

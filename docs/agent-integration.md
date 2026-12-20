# 工作室集成说明

日期：2026-12-19

自研 Go/Eino Agent 线路已废弃。工作室改为引用外部 DeepSeek Harness，沫沫工作台只新增桥接与插件。

## 边界

| 项目 | 实际结论 |
|---|---|
| 运行时 | `harness/package.json` 锁定 `@deepseek-ai/dsh` |
| 定制 | `harness/media-hub-dsh` bundle，不改上游核心；作为工作室内置插件，不能停用或卸载；侧栏入口改为「设置」，关闭 DeepSeek 登录与意见反馈，左上品牌改为「创作」；工作区改为账号，每个账号对应一个工作区；右侧空白对话去掉 DeepSeek 标志；左侧「员工市场」提供 CEO、排版编辑、选题策划、数据复盘模板，也可新增自定义模板；雇佣后生成绑定到单个账号的子 agent。查看已雇员工时，技能、记忆、MCP 只展示。点击左侧账号会打开该账号页，展示已雇员工和创作定位，可修改员工名字，也可删除已雇员工；创作定位与员工名单会共享给该账号内的所有子 agent |
| 数据目录 | `data/dsh`（`DSH_HOME`），工作区根目录 `data/dsh-workspace`，账号目录 `data/dsh-workspace/accounts/<账号ID>`。dsh 创作或发布的内容会同步进内容库、发布任务和每日发帖，供总览看板与数据看板使用 |
| HTTP | Go 在 `DSH_ENABLED=true` 时拉起 dsh，并反代 `/dsh/` |
| 模型 | 设置页 `/api/settings/models` 仍是主配置；同步进 dsh 自定义 OpenAI 路由，并重启 dsh 使目录立即生效 |
| 测试库 | 本机 `127.0.0.1:5432/media_hub_agent_test`，禁止连生产库 |

## 升级

1. 修改 `harness/package.json` 中的 `@deepseek-ai/dsh` 版本
2. `bash scripts/setup-harness.sh`
3. `DSH_HOME=./data/dsh ./harness/node_modules/.bin/dsh --profile web --dump-config`
4. 若插件 slot 或配置格式变化，只改 `harness/media-hub-dsh` 与 Go 同步层

## 回退

关闭 `DSH_ENABLED` 后旧账号、发布、看板接口不变。历史 `ai_*` 迁移保留，不执行 DROP。

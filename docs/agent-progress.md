# 工作室开发进度

线路：外部 DeepSeek Harness + 沫沫工作台插件 overlay

| 阶段 | 状态 | 说明 |
|---|---|---|
| 自研 Go/Eino 工作室 | 已废弃 | 旧 `/api/v1/ai` 与 Eino harness 已移除 |
| 引用外部 dsh | 进行中/完成 | `harness/package.json` 锁定版本，不 vendoring 源码 |
| 内嵌 `/studio` | 进行中/完成 | iframe 加载 `/dsh/`，Go 负责启动与反代 |
| 品牌插件 | 进行中/完成 | `harness/media-hub-dsh` 挂到会话头部 |
| 模型目录同步 | 进行中/完成 | 设置页模型写入 dsh `settings.yaml` 与 credentials |
| 账号工作区 | 进行中/完成 | 工作室侧栏按账号展示，每个账号对应 `data/dsh-workspace/accounts/<id>` |

## 测试库

- `postgres://jessdy@127.0.0.1:5432/media_hub_agent_test`
- 禁止把工作室测试指向生产库

## 开关

默认 `DSH_ENABLED=false`。生产 `:8088` 不要带该开关重启。

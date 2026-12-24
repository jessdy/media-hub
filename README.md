<div align="center">

<img src="docs/assets/hero.png" alt="沫沫工作台：多平台账号、内容排期、数据看板和创作" width="100%" />

<sub>封面来自本地预览界面，数字不是线上数据。</sub>

# 沫沫工作台

**五个平台，一张工作台。**

目前支持小红书、公众号、百家号、头条、X。后续会接入线上主流平台。账号隔离、内容排期、数据看板和创作，放在同一张桌上。

自托管 · Go · React · Postgres · 可开关的创作工作室 · MIT · [版本更新说明](CHANGELOG.md)

</div>

---

做多账号内容时，真正耗人的通常不是写一篇稿，而是这些事叠在一起：

- 每个平台一套登录，会话互相污染
- 稿子写完，还要再搬一次才能排期
- 发出去了，看板却对不上当天的数据
- 创作工具和运营后台各过各的

沫沫工作台把这些收成一条线：账号进台，内容成稿，任务按时发出，数据回到总览。创作可以关掉，不影响账号、发布和看板。

## 它能做什么

<table>
  <tr>
    <td width="50%">
      <strong>账号中台</strong><br />
      多平台多账号。每个账号对应独立的 Obscura identity、指纹种子和本地存储，登录态分开保存。选平台后直接打开登录页，账号名称和 ID 取自所登录账号。管理页可查看该账号的发文、AI 员工和创作定位。
    </td>
    <td width="50%">
      <strong>内容与调度</strong><br />
      稿件在创作里写成，再按账号落到各平台适配器。支持定时发布、失败重试和任务队列。
    </td>
  </tr>
  <tr>
    <td width="50%">
      <strong>数据看板</strong><br />
      采集粉丝、阅读、互动和当日发帖。总览看当天，数据页看趋势。
    </td>
    <td width="50%">
      <strong>创作工作室</strong><br />
      内嵌 DeepSeek Harness。按账号开工作区，可从员工市场雇佣子 agent，并从技能市场给员工加技能。默认关闭。
    </td>
  </tr>
</table>

| 页面 | 用来做什么 |
| --- | --- |
| 总览 | 登录状态、平台覆盖、当日发帖与阅读、发布动态、最近稿件 |
| 账号 | 选平台打开登录页、检测登录、查看会话；进入管理页查看该账号发文、AI 员工和创作定位 |
| 创作 | 按账号写稿和发布；结果同步回内容库、调度和看板 |
| 调度 | 选内容、选账号、设时间，失败可重试 |
| 数据 | 粉丝与互动快照，近几日发帖和阅读 |
| 设置 | 飞书消息、模型目录、当前版本和更新说明 |

侧栏顺序就是上表。旧地址 `/posts` 会进入创作。

设置页把飞书消息和模型目录分开。飞书消息填写企业自建应用的 App ID、App Secret，把机器人拉进群后再选择或填入群 ID，并可发送测试消息。模型目录填写接口地址和密钥后拉取模型，至少保留一个可用模型。

## 平台

目前支持 5 个平台。后续会接入所有线上主流平台。

| 平台 | 登录与发布 | 数据采集 |
| --- | --- | --- |
| 小红书 | 浏览器会话 | 支持 |
| 公众号 | 官方接口 / 会话 | 支持 |
| 百家号 | 浏览器会话 | 支持 |
| 头条 | 浏览器会话 | 支持 |
| X | 浏览器会话，也可走 API 凭证 | 支持 |

登录成功后，会话写入该账号自己的存储，账号名称和 ID 也改成所登录账号的信息。本机有桌面时，登录页开在独立浏览器窗口。无图形界面的 Linux 会在账号页弹窗里放出登录画面，点击画面即可操作。没有自动识别时，点「我已完成登录」。X 会打开不带远程调试的标准窗口，登录后点同一按钮，或直接关闭窗口。

## 创作工作室

工作室默认关闭。打开后，Go 会拉起外部的 `@deepseek-ai/dsh`，页面通过 `/dsh/` 进入。定制只放在 `harness/media-hub-dsh`，不改上游核心。

工作室里现在有这些约定：

- 左上角品牌是「创作」，每个账号对应一个工作区
- 员工市场提供 CEO、排版编辑、选题策划、数据复盘，也可以自建模板
- 技能市场是公共技能库。可以搜索、重命名、删除，也可以上传技能包、填写仓库地址，或让助手编写。添加后的技能能注入已雇员工
- 雇佣后的员工绑定到单个账号。员工页展示记忆和 MCP，技能可以从技能市场加减
- 工作台的账号管理页展示该账号的发文、AI 员工和创作定位
- 创作里的账号页能改员工名字、删除员工，并把创作定位共享给该账号下的子 agent
- 创作或发布出去的内容会同步进内容库、发布任务和每日发帖
- 调度发布和数据采集读取账号页保存的会话。X 也可以使用已保存的 API 凭证。会话失效时，回到账号页重新登录

接入方式和 2026-12-19 的验收记录见 [docs/agent-integration.md](docs/agent-integration.md)、[docs/agent-verification.md](docs/agent-verification.md)。

## 架构

```mermaid
flowchart LR
  UI["React 工作台"] --> API["Go API :8088"]
  API --> DB[("Postgres")]
  API --> Login["账号登录窗口 / 远程画面"]
  API --> Obscura["Obscura 身份隔离"]
  API --> Adapters["平台适配器"]
  API --> DSH["DeepSeek Harness :13080"]
  DSH --> Plugin["media-hub-dsh"]
  Adapters --> Platforms["小红书 / 公众号 / 百家号 / 头条 / X"]
```

| 层 | 技术 |
| --- | --- |
| 前端 | React 19、Vite、Tailwind CSS |
| 后端 | Go、chi、goose、pgx |
| 数据 | Postgres |
| 浏览器身份 | Obscura，按账号隔离 fingerprint 与 storage |
| 账号登录 | 本机 Chrome 窗口；无显示的 Linux 使用 agent-browser |
| 创作 | 外部 `@deepseek-ai/dsh@0.3.0-rc.4`，插件在 `harness/media-hub-dsh` |

## 快速开始

需要：

- Go 1.25+
- Node.js 20+（只跑工作台前端）
- Postgres
- 本机 Chrome、Edge、Chromium 或 Brave（账号登录）
- 无图形界面的 Linux 还需要 `agent-browser`，登录画面会显示在账号页弹窗中

```bash
# 1. 准备数据库
createdb media_hub

# 2. 配置
cp .env.example .env
# 把 DATABASE_URL 改成本机 Postgres，例如：
# postgres://postgres:postgres@127.0.0.1:5432/media_hub?sslmode=disable

# 3. 安装 Obscura
bash scripts/install-obscura.sh

# 4. 后端。迁移会在启动时自动执行
cd backend && go run ./cmd/server

# 5. 前端
cd frontend && npm install && npm run dev
```

- 界面：http://localhost:5173
- API：http://localhost:8088

每个账号的 cookies 落在 `data/identities/<uuid>/storage/`。Linux 远程登录的浏览器资料在 `data/login-profiles/<uuid>/`。可用 `LOGIN_BROWSER_PATH` 指定登录浏览器。

生产环境先构建前端，再由 Go 直接提供 `frontend/dist`：

```bash
cd frontend && npm install && npm run build
cd ../backend && go run ./cmd/server
```

### 打开创作

创作需要 Node `^24.22.3 || >=26.13.1`。下面的启动命令在仓库根目录执行。

```bash
bash scripts/setup-harness.sh
cd frontend && npm run build

DSH_ENABLED=true \
DSH_PUBLIC_URL=http://127.0.0.1:8088/dsh/ \
go run ./backend/cmd/server
```

打开 http://localhost:8088/studio。模型在设置页的模型目录里配置：填写接口地址和密钥，拉取并加入模型。目录至少保留一个可用模型。保存后工作室即可选用。接口地址必须是运行后端的这台机器能访问到的地址。

升级 Harness 时，只改 `harness/package.json` 里的版本，再执行 `bash scripts/setup-harness.sh`，并用 `./harness/node_modules/.bin/dsh --profile web --dump-config` 检查插件层。

## 仓库里有什么

```text
backend/                 Go API、平台适配器、调度与采集
frontend/                工作台界面
harness/                 锁定的 DeepSeek Harness 与 media-hub-dsh 插件
scripts/                 Obscura 与工作室安装脚本
docs/                    工作室集成说明与验收
docs/assets/             README 封面
VERSION                  当前版本号
CHANGELOG.md             版本更新说明
```

## 参与

欢迎提 issue 和 pull request。改工作室时，请只动 `harness/media-hub-dsh` 和 Go 同步层，不要改 DeepSeek Harness 上游核心。

每次 push 代码都要更新根目录 `VERSION`，并在 [CHANGELOG.md](CHANGELOG.md) 补上这一版的说明。默认递增修订号。

历史 `ai_*` 表需要保留，不要 DROP。

## 许可

本项目使用 [MIT](LICENSE) 协议。

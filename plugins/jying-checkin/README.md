# 聚影自动签到

DriveVision 第三方任务插件，使用聚影个人 API Key 每日自动执行普通签到，保存最近记录并发送站内通知。

- 插件 ID：`jying-checkin`
- 插件版本：`0.1.1`
- 作者：`zolan`
- 类型：`task`（任务）
- 能力：`task`
- 运行时：WASI / WebAssembly
- 最低宿主 API：`1.0`

## 功能范围

- 支持普通签到。
- 支持定时运行和插件页手动运行。
- 支持用布尔配置开关启用或关闭定时任务。
- 保存签到记录，插件数据页展示最近 14 条。
- 签到成功或接口请求失败时发送 `plugin.run_finished` 站内通知。
- 今日已签到时直接返回，不重复调用签到接口。

不支持幸运签到和奖金池抽奖。聚影开发者接口只提供普通签到接口，幸运签到依赖网页登录态。

## 安装

插件仓库同步到 GitHub 后，在 DriveVision 的插件发现页添加该 GitHub 仓库并安装 `jying-checkin`。

安装包为 `jying-checkin_v0.1.1.zip`，包内包含：

```text
manifest.json
plugin.wasm
README.md
icon.png
ui/index.html
```

## 配置

| 字段 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `apiKey` | 密码 / 密钥，必填 | 无 | 聚影站点个人设置中生成的 API Key |
| `scheduleEnabled` | 布尔开关 | 开启 | 关闭后不参与定时调度，仍可手动运行 |
| `cron` | cron 选择器，必填 | `10 0 * * *` | 5 位 cron 表达式，通过界面设置即可，默认每天 00:10 执行 |

`apiKey` 通过 `secrets.get` 读取，兼容从 `config.get` 读取。界面和日志不得输出密钥明文。

## 运行流程

每次 `task.run` 或 `checkin.run` 执行以下流程：

1. 读取 `apiKey` 和当前上海时区日期。
2. 调用 `GET https://www.jying.top/api/key/v1/checkin/stats/`，请求头包含 `X-API-Key`。
3. 如果 `checked_today` 为 `true`，返回“今日已签到”，不调用签到接口、不写记录、不发通知。
4. 否则调用 `POST https://www.jying.top/api/key/v1/checkin/do/`，请求体为 `{}`。
5. 成功时写入当天记录，并发送 `plugin.run_finished` 通知。
6. 未配置 Key、接口请求失败或签到失败时返回明确错误；除未配置 Key 和响应解析失败外，失败也会写入记录并发送通知。

宿主调用参数：

| RPC | 参数 | 用途 |
| --- | --- | --- |
| `task.run` | `{"trigger":"scheduled"}` 或 `{"trigger":"manual"}` | 定时调度和宿主手动运行 |
| `checkin.run` | 无 | 插件界面“立即签到”按钮 |
| `plugin.dataView` | 无 | 数据页最近 14 条签到记录 |

## 接口与错误

请求地址：

```text
GET  https://www.jying.top/api/key/v1/checkin/stats/
POST https://www.jying.top/api/key/v1/checkin/do/
```

请求头：

```text
X-API-Key: <个人 API Key>
Accept: application/json
Accept-Language: zh-CN
```

单次 HTTP 请求超时为 15 秒，最大响应体为 1 MiB。非 2xx 响应优先使用聚影返回的 `message`，否则返回带 HTTP 状态码的通用错误。宿主对第三方任务调用仍有 30 秒总超时，插件应在该时间内完成。

常见错误：

| 状态 | 含义 | 处理 |
| --- | --- | --- |
| `401` / `403` | API Key 无效、停用或无权调用 | 重新生成 Key 并在插件设置中保存 |
| `429` | 请求触发限流 | 等待限流窗口恢复后手动运行 |
| 网络错误或超时 | 无法连接聚影接口 | 检查 DriveVision 所在网络和 DNS |
| 未配置 Key | 插件设置缺少 `apiKey` | 填写并保存个人 API Key |

## 数据与通知

签到记录写入插件 KV 集合 `records`，键为 `YYYY-MM-DD`。记录字段：

```json
{
  "date": "2026-12-21",
  "ok": true,
  "message": "签到成功",
  "pointsAwarded": 5,
  "totalDays": 30
}
```

失败记录保留日期、失败状态和错误消息。`plugin.dataView` 从最近记录中取 14 条，按日期倒序返回给界面。manifest 声明数据保留 90 天，实际清理遵循 DriveVision 的插件数据保留规则。

成功通知：

- 事件：`plugin.run_finished`
- 级别：`info`
- 标题：`聚影自动签到成功`
- 去重键：`jying-checkin-<date>`

失败通知使用同一事件和去重键，级别为 `error`，标题为 `聚影自动签到失败`。

## 权限

manifest 声明以下权限：

- 网络：`https://www.jying.top`、`https://jying.top`
- 存储：读写插件 KV
- 密钥：读取 `apiKey`
- HTTP：调用白名单内的聚影接口
- 调度：提供 `task` 能力并读取 `scheduleEnabled`、`cron`
- 通知：发送 `plugin.run_finished`

插件不申请云盘客户端、元数据源、订阅、通知渠道、服务或数据动作权限。

## 界面

`ui/index.html` 是自包含静态页，包含：

- 今日运行状态。
- “立即签到”按钮。
- 最近 14 条签到记录表，展示日期、结果、积分、累计天数和消息。

界面通过注入的 `window.drivevision.call` 调用 `plugin.dataView` 和 `checkin.run`，不直接访问聚影接口，也不读取 API Key。

## 构建

在插件仓库根目录执行：

```powershell
node scripts/build-plugin.mjs jying-checkin
```

脚本设置 `GOOS=wasip1`、`GOARCH=wasm`，使用 `go build -buildmode=c-shared` 生成 `plugin.wasm`，再打包为 `dist/jying-checkin_v0.1.1.zip`。

## 发布

1. 更新 `manifest.json` 的 `version`。
2. 同步更新根目录 `plugins.json` 的 `version`、`releaseTag` 和 `asset`。
3. 提交并推送 `main`。
4. 创建并推送 tag `jying-checkin_v0.1.1`。
5. GitHub Actions 构建 zip，并创建或更新对应 GitHub Release。
6. 从 Release 资产的 SHA-256 digest 回填 `plugins.json` 的 `sha256`，再提交并推送 `main`。

tag 必须与 `plugins.json` 中的 `releaseTag` 一致。Gitea 仓库不会运行 GitHub Actions，发布前需要先同步到 GitHub。

## 文件说明

| 文件 | 说明 |
| --- | --- |
| `manifest.json` | 插件元数据、能力、权限、配置字段和界面入口 |
| `main.go` | WASM ABI v1 导出、聚影接口调用、KV、通知和数据视图 |
| `go.mod` | Go 模块与版本 |
| `ui/index.html` | 插件数据页和手动签到入口 |
| `icon.png` | 插件图标 |
| `README.md` | 插件安装、配置、行为和开发说明 |

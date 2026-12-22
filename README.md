# DriveVision 官方插件仓库

本仓库是 DriveVision 的官方插件仓库，维护插件源码、插件索引和发布流程。一个仓库可以包含多个插件；DriveVision 通过仓库根目录的 `plugins.json` 发现插件，并从 GitHub Release 下载对应 zip 包。

## 仓库结构

```text
.
├── plugins.json
├── plugins/
│   └── jying-checkin/
│       ├── manifest.json
│       ├── main.go
│       ├── go.mod
│       ├── icon.png
│       ├── README.md
│       └── ui/index.html
├── scripts/build-plugin.mjs
└── .github/workflows/release.yml
```

## 插件

| 插件 ID | 名称 | 版本 | 文档 |
| --- | --- | --- | --- |
| `jying-checkin` | 聚影自动签到 | `0.1.1` | [`plugins/jying-checkin/README.md`](plugins/jying-checkin/README.md) |

插件 API、配置、权限、数据、界面和排障说明由各插件目录内的 `README.md` 维护。根目录只记录仓库级约定。

## 安装

DriveVision 插件市场只读取公开 GitHub 仓库。本仓库地址为 `https://github.com/zolanx/DriveVision-Plugins`，默认预置在插件市场，并显示「官方」标记。

安装器读取：

```text
https://raw.githubusercontent.com/<owner>/<repo>/HEAD/plugins.json
https://github.com/<owner>/<repo>/releases/download/<releaseTag>/<asset>
```

`plugins.json` 中每个已发布插件必须提供 `releaseTag` 和 `asset`；发布完成后从 Release 资产 digest 回填 `sha256`，安装器下载后会校验。

## 构建

环境要求：

- Go，用于编译 `GOOS=wasip1 GOARCH=wasm` 插件。
- Node.js，用于运行打包脚本。
- 支持 `-a` 参数的系统 `tar`，用于生成 zip。

构建指定插件：

```powershell
node scripts/build-plugin.mjs jying-checkin
```

输出文件为 `dist/<pluginId>_v<version>.zip`。构建脚本把以下文件打进插件包：

```text
manifest.json
plugin.wasm
README.md
icon.png
ui/index.html
```

## 发布

1. 更新插件 `manifest.json` 的 `version`。
2. 更新 `plugins.json` 的 `version`、`releaseTag` 和 `asset`。
3. 提交改动并创建与 `releaseTag` 相同的 tag。
4. 推送 tag，GitHub Actions 构建插件并上传 Release 资产。

当前 workflow 匹配：

```text
jying-checkin_v*
```

推送 tag 前先确认本地构建和安装验证通过。Gitea 仓库不会触发 GitHub Actions；需要同步到 GitHub 后再推送 tag。

## 新增插件

1. 在 `plugins/<pluginId>/` 放置 `manifest.json`、Go 源码、界面和 README。
2. 在 `plugins.json` 的 `plugins` 对象中登记插件。
3. 扩展构建脚本的包内文件列表，或让插件目录保持相同布局。
4. 扩展 `.github/workflows/release.yml` 的 tag 匹配规则，或增加独立 workflow。
5. 用真实 zip 在 DriveVision 中完成安装、配置、运行和界面验证。

# Geeker 二开改动记录

Geeker 是在 [yetone/magpie](https://github.com/yetone/magpie) 上二次开发的版本。
本文记录我们相对上游改了什么、改在哪里，合并上游 `main` 时逐条核对，
冲突时以这里为准保留我们的改动。新增二开改动时，在同一个提交里更新本文。

远端约定：`origin` = 上游 yetone/magpie，`github` = HappyDongD/geeker，
`cnb` = cnb.cool/tengdago/magpie。合并上游：`git fetch origin main && git merge origin/main`。

## 1. 品牌：magpie → Geeker

| 改动 | 位置 |
| --- | --- |
| 窗口标题、侧栏品牌名、托盘提示为 Geeker | `internal/gui/assets/index.html`、`internal/gui/app.go` |
| `>_` 新 logo（替换喜鹊），点击整体弹跳、不再拍翅膀 | `build/icon/*.svg`、`build/icon/gen.go`、`internal/gui/assets/icons/*`、`internal/gui/flapkeys.go`、`internal/gui/dockflap_test.go` |
| 托盘动画帧、应用图标（mac `.icns`、Windows `.ico`/png） | `internal/gui/trayflap/*`、`internal/gui/tray.png`、`internal/gui/icon-*`、`build/darwin/*`、`build/windows/icon-*` |
| 界面里的 magpie 字样替换为 Geeker（i18n 的 `brand`），吉祥物叫小C | `internal/gui/assets/i18n.js`、`plugins/newapi/page.js`（“the name” 一节） |
| 主窗口首次打开 1280×820；轻量窗口标题 Geeker | `internal/gui/window_rule.go`、`internal/gui/lightweight.go` |
| 窗口被遮挡的测试先把窗口设为 660×600 再遮挡（1280×820 会占满 CI Mac 的小屏幕，遮挡窗口盖不全，测试超时） | `internal/gui/window_up_darwin_test.go` |
| 第三方声明 | `THIRD_PARTY_NOTICES` |

> app bundle 的图标暂用 `magpie.icns`，`Assets.car` 重新生成前以它为准（`build/darwin/Info.plist`）。

## 2. 站点（New API）功能：`newapi` 插件

Geeker 启动时必须先登录一个 New API 站点（门禁覆盖整个窗口），一次只登录一个站点。
侧栏最上方的“站点”分组有三个页面：

- **概览**：余额、累计消耗、请求数、今日消耗与 RPM/TPM、近 7/14/30 天每日消耗与模型排行。
- **令牌管理**：站点 API 令牌的增删改、启停、复制密钥；一个令牌可“设为渠道”，即按所选协议
  （Chat/Responses/Anthropic/Gemini）添加为一个服务商，图标取站点 logo。
- **使用日志**：照搬站点自己的“使用日志”页。时间范围（今天/7/14/30 天）、类型、令牌名、
  模型名、分组、请求 ID 筛选；上方是消耗额度、退款额度、RPM、TPM；表格列为时间+类型、
  令牌+分组倍率、模型、流式+速度、输入/输出（含缓存读写）、花费、首字/总用时（颜色阈值
  同站点）、计费说明；点一行打开详情。

登录方式只有两种，不收密码：浏览器里到站点授权（桌面 OAuth，换取 `nap_` 访问令牌），
或粘贴系统访问令牌。站点的所有请求都由 Go 侧发出，页面拿不到登录凭据。

| 部分 | 位置 |
| --- | --- |
| 站点存储、授权、令牌、概览、日志 | `internal/newapi/`（`store.go`、`authorize.go`、`client.go`、`tokens.go`、`logs.go`） |
| GUI 接口 `GET /api/newapi`、`POST /api/newapi/{action}`（CLI 路由对照表也登记了这两个） | `internal/gui/newapi.go`、`internal/gui/api.go`、`internal/cli/settings_parity_test.go` |
| 页面、门禁、样式、文案 | `internal/gui/assets/plugins/newapi/`（`client.js`、`page.js`、`newapi.css`、`i18n.js`） |
| 侧栏按钮、脚本与样式引用 | `internal/gui/assets/index.html` |
| 内置插件注册（必开） | `plugins/newapi/newapi.go`、`plugins/all/all.go`、`internal/gui/builtins_test.go` |
| 测试 | `internal/newapi/newapi_test.go`、`internal/newapi/logs_test.go`、`internal/gui/tests/newapi-logs.test.cjs` |

依赖站点一侧（我们的 new-api，`~/IdeaProjects/new-api`）的接口：`/api/status`、
`/api/user/self`、`/api/token/*`、`/api/log/self`、`/api/log/self/stat`、`/api/data/self`、
`/api/user/models`、`/api/user/self/groups`，以及桌面 OAuth（`controller/desktop_oauth.go`）。
桌面授权签发的令牌 scope 为 `profile:read api_key:read api_key:write api_key:reveal usage:read`；
要读新的接口，先确认 `middleware/access_token_routes.go` 里它属于这些 scope，否则站点返回 403。

用户使用说明（带截图）：`docs/user-guide/index.html`。

## 3. 不连 magpie 的服务

| 改动 | 位置 |
| --- | --- |
| 桌面正式版从 `https://file.geeknow.ai/latest.json` 检查 Geeker 更新，所有渠道共用正式清单。校验 Ed25519 签名、五个包的元数据和下载包 SHA-256，不回退到 magpie 的版本源。`v0.1.6344` 及以前需手动安装一次新版。 | `internal/update/brand.go`、`internal/update/update.go`、`internal/gui/update.go` |
| 不拉取、不显示合作方列表（添加面板的 Partners、赞助标签等），除非设置 `MAGPIE_PARTNERS` | `internal/provider/partners.go` |
| 插件 Discover 不向 usemagpie.ai 要下载数和点赞，点赞只存在本机 | `internal/gui/plugins_counts.go` |
| 插件页里 routing、redact 的小改动跟随上面两条 | `internal/gui/assets/plugins/routing/client.js`、`plugins/redact/page.js` |

## 4. CI 与发布

| 改动 | 位置 |
| --- | --- |
| Geeker 自己的构建：手动运行或推 `v*` tag，构建 macOS（Apple silicon `macos-latest`、Intel `macos-15-intel`）、Windows（x64、arm64）、Linux x64，无签名，tag 时发布到 GitHub Release | `.github/workflows/geeker-build.yml` |
| magpie 自己的 workflow 只在 `yetone/magpie` 运行（`if: github.repository == 'yetone/magpie'`） | `release.yml`、`docker.yml`、`notes-mirror.yml`、`privacy-filter.yml`、`ui-preview.yml` |

`HappyDongD/geeker` 的 `main` 推送和手动构建上传到 R2 的 `beta/<提交>/<运行号>-<尝试号>/`，版本标签上传到 `releases/<版本>/<运行号>-<尝试号>/`。五个文件全部构建成功才上传，逐个经公开域名下载比对，最后上传 `SHA256SUMS`。下载链接在 Actions 运行摘要中。这不改变客户端更新源。

GitHub Actions 仓库变量：`R2_ENDPOINT`（含账户和区域的 S3 地址）、`R2_BUCKET`、`R2_PUBLIC_URL`（末尾不带斜杠）。仓库 Secrets：`R2_ACCESS_KEY_ID`、`R2_SECRET_ACCESS_KEY`，仅授予目标桶对象读写权限。

仅 `v主.次.补丁` 标签在 R2 上传和 GitHub Release 都成功后发布 `latest.json`，不覆盖更高版本。`GEEKER_UPDATE_SIGNING_KEY` 是 GitHub Actions 中的 Ed25519 私钥，客户端和工作流固定公钥；不可直接更换密钥，否则旧客户端无法验签。测试版不更新清单。

官网固定下载地址为 `https://file.geeknow.ai/latest/` 加文件名：`Geeker-macos-arm64.zip`、`Geeker-macos-amd64.zip`、`Geeker-windows-amd64.exe`、`Geeker-windows-arm64.exe`、`Geeker-linux-amd64` 和 `SHA256SUMS`。正式版逐个覆盖并回读比对，全部成功后才写 `latest.json`。固定链接不是原子切换，客户端按签名清单下载带版本号的文件。Cloudflare 缓存规则应绕过 `/latest/*` 和 `/latest.json`。

## 合并上游时的检查

1. `git diff origin/main...HEAD --stat` 对照本文，确认上面每一项还在。
2. 上游改了 `index.html` 的侧栏、`i18n.js`、更新或合作方逻辑时，冲突最多，按本文保留我们的。
3. 合并后运行：`go build ./...`；`go test . ./internal/newapi ./internal/gui ./internal/update ./internal/cli`；
   `node --test internal/gui/tests/i18n-keys.test.cjs internal/gui/tests/i18n-en-no-cjk.test.cjs internal/gui/tests/nav-timeout.test.cjs internal/gui/tests/newapi-logs.test.cjs`。
   - `i18n-keys` 要求一个词只属于一个地方：插件和核心都用到的词放核心 `i18n.js`。
     上游新加的词和我们插件里的撞了，就把它挪进核心（2026-11-25 合并时的 “Delete {name}?”、“{name} deleted”就是这样处理的）。
   - `TestSearchQueueKeepsCodexAlive/progress`（`internal/gateway`）在上游自己的 CI 上也会红
     （yetone/magpie 在 `b25e0818e` 的 Test 运行），是上游的问题，不是我们的改动。
   - 本机开着 Geeker（127.0.0.1:3425）时，`internal/cli` 里找运行中网关的三个测试
     （`TestHealthcheckFindsTheRunningGatewayWithoutMagpieAddr` 等）会失败，与改动无关；关掉再跑。

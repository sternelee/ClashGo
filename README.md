# clash-go

FlClash 的 NSGo 重写：一套 Go 代码同时跑桌面（macOS / Windows / Linux）与移动端（iOS / Android）。

## 架构

| 层 | 位置 | 说明 |
| --- | --- | --- |
| 界面 | `app.go` `page_*.go` `ui_util.go` | NSGo 声明式 UI；`ui.TabShell` + `Widths`：宽窗（≥840pt）为侧栏，窄窗自动变底部标签栏 |
| 状态 | `state.go` | 全部状态是 NSGo 信号；后台 goroutine 一律经 `cx.Post` 回写图 |
| 引擎 | `internal/engine` | **进程内嵌 mihomo v1.19.36**（Go 库 `hub.Parse`），本机回环控制器 + 随机 secret |
| 控制器客户端 | `internal/clash` | mihomo REST/流式 API：proxies、configs、rules、connections、logs、traffic、memory、providers、delay |
| 配置存储 | `internal/profile` | profile YAML + 索引落盘（`ConfigDir/profiles`），支持 URL 订阅、本地文件、更新、删除、激活、整体替换 |
| 多语言 | `i18n.go` | 英文为 key、中文映射表；语言信号驱动 `core.Dynamic` 重建外壳 |
| 用量统计 | `usage.go` `page_usage.go` | 核心累计流量增量按天汇总，原子写入 `usage.json`，纯函数可测 |
| 备份 | `internal/backup` | profile（含 YAML）+ 设置 JSON 的导出/导入，拒绝更高版本或损坏的文件 |

### 页面（对齐 FlClash 的信息架构）

- **Dashboard** — 核心运行状态、**单一启停切换按钮**（停止时「启动」/ 运行时「停止」，对齐 FlClash 的单开关）、**分组与节点下拉各自一行**（手机宽度不溢出、无分组时隐藏）、当前选中节点（分组 → 节点）、出站模式（Rule/Global/Direct）、上下行速度与 60 秒流量曲线（`core.Canvas`）、**内存读数与 60 秒内存曲线**、连接数/内存/累计流量/**分组数/节点数**；**卡片可在 Settings → Dashboard cards 中逐项显示/隐藏，并在 Card order 中上移/下移排序（持久化 `dashOrder`）**
- **Proxies** — 分组标签（按 profile 定义顺序）、节点列表（延迟以彩色徽标显示：绿/黄/红/中性，对齐 FlClash 的延迟徽标）、点击切换节点、整组延迟测试、单节点测速按钮、**全部测速**按钮、按延迟排序开关、**分组置顶**（`Pin` 按钮，置顶顺序持久化）、**节点收藏**（`Star` 按钮，收藏节点排前，持久化）、**节点类型过滤芯片**（按 Shadowsocks/Trojan/Direct 等类型过滤，切换分组时自动清空）、**节点名称过滤**、单节点延迟徽标
- **Profiles** — 标题行 + **可横向滚动的操作按钮行**（窄屏不溢出）、卡片操作按钮**自动换行**（Wrap）、列表/激活/更新订阅/删除、**全部更新**（一次刷新所有 URL 订阅）、更新时间显示为相对时间（刚刚 / N 分钟前 / N 小时前 / N 天前）、**订阅信息解析**（`subscription-userinfo` 流量配额 → 已用/总量/百分比 + 进度条，`expire` → 到期日期与剩余天数，`profile-update-interval` 驱动**按 profile 自动更新**（覆盖全局间隔），`profile-web-page-url` → 卡片上的主页按钮、**用量/到期告警徽标**（阈值可在 Settings → Backup → Subscription alerts 配置：流量 50/80/90/100%、到期前 1/3/7/14 天；触发时显示「Quota nearly used」/「Quota used up」/「Expires soon」/「Expired」）、卡片显示「every Nh」自定义更新间隔）、**上移/下移排序**（持久化 `Order`）、**按 profile 的 Override YAML**（深合并到该配置之上，再叠加应用设置；保存后若为当前配置立即重载核心）、**规则编辑器**（每行一条规则，写入该配置 override 的 `rules` 并保留 override 其它键）、**重命名与复制**（复制保留 YAML、override 与订阅元数据）、**编辑订阅 URL 与更新间隔**（保存后立即重新下载；间隔小时数 0 表示跟随全局）、**多选批量操作**（复选框选中，顶部显示已选数量，可批量更新或删除）、**导出**（卡片上的下载按钮直接把该配置 YAML 另存为文件；编辑器内也有导出）、新建自定义、粘贴 URL 导入、**本地 YAML 文件导入**（系统文件选择器）、**从剪贴板导入**（URL 自动填入添加对话框，YAML 直接建为配置）、**YAML 编辑器**（保存后若为当前 profile 立即重载核心）
- **Requests** — Connections / Logs / Rules 均带**文本过滤输入**；Connections 顶部显示**按出站链路的汇总芯片**（链路 × 连接数，按数量排序），点击芯片按该链路过滤连接（再点取消，过滤为空时显示提示），**按流量排序**开关（`By traffic`）；Rules 显示每条规则的**命中次数**（`extra.hitCount`）并带**类型过滤芯片**；Logs 支持**级别切换标签**（debug/info/warning/error）、带**接收时间戳**（`15:04:05`）、重启后仍保留最近日志（`logs.jsonl`）、**复制到剪贴板**与**保存为文本文件**；Connections（实时连接、**点击查看连接详情**（主机/类型/规则/链路/目标/来源/进程/流量/开始时间/ID）/ 单条关闭 / 全部关闭）/ Logs（级别过滤、清空）/ Rules（规则表）
- **Usage** — 按天流量用量（今日 / 近 7 天 / 近 30 天汇总 + 14 天柱状图 Canvas（含日期与峰值刻度）+ 每日列表），从核心累计流量增量采集并持久化到 `usage.json`（保留 120 天），**按当前配置归属统计**（By profile 卡片，按总量排序显示名称/上下行/合计），**点击柱状条读取当天流量**（图下方显示 `Picked <日期> · ↓ ↑`）；支持清空历史记录与**导出 CSV**（date,upload,download,total）
- **About / Updates** — 应用版本、mihomo 核心版本说明对话框；Settings → Updates：Check for updates（`updater.Find` 查询并显示结果）、**自动检查更新开关**（`updater.SetAutomaticChecks`）、**发布渠道**（默认 / beta / nightly，`updater.SetChannel`）
- **Desktop 集成** — 托盘图标（标题随运行状态变化）+ 托盘菜单（启停核心、出站模式 Rule/Global/Direct、Profiles 单选切换、退出）、全局热键 `mod+shift+t` 切换核心、**应用菜单**（About / Settings `mod+,` / 编辑与窗口角色 / View 菜单切换 6 个标签 `mod+1…6`）、**标签快捷键** `mod+1…6`
- **Proxy providers** — 更新与**健康检查**（`GET /providers/proxies/{name}/healthcheck`）
- **Dashboard 快捷操作** — 状态卡片上的「重启核心」「清空 DNS 缓存」按钮，以及**当前分组节点下拉选择**（`quick-node`，带延迟显示）
- **直读统计器** — 流量/内存曲线改为每秒直接读取 mihomo 的 `statistic.DefaultManager`（`engine.SampleStats`），不经过控制器 HTTP，配置重载/重启核心时曲线不中断、不丢采样
- **代理组自动测速定时器** — Settings → General → Proxy tests 的 `Auto test interval`（关闭/1/5/15/30 分钟/1 小时），后台每分钟检查是否到期并测速所有分组
- **Dashboard 分组切换** — 状态卡片上的 `Group` 下拉切换要显示的分组，`Node` 下拉随之列出该分组节点（`quick-group` / `quick-node`）
- **日志持久化** — 核心日志同时写入 `logs.jsonl`（按批追加、超过 256KB 自动裁剪到最近 500 行），启动时载入最近 200 行；日志订阅直接来自引擎的 mihomo 日志源，不受应用配置时控制器重启影响
- **快捷键说明** — Settings → About 分类的「Keyboard shortcuts」对话框（`mod+1…6`、`mod+,`、`mod+shift+t`、`mod+q`）
- **连接详情** — 可复制连接主机到剪贴板
- **Settings（`ui.Settings` 表面：8 个分类侧栏 / 窄屏标签 + 全局搜索 `settings-search`，跨分类匹配标题与描述）** — 混合端口、Allow LAN、IPv6、**开机自启（桌面）**、TUN（仅桌面）及细分项（协议栈 stack / auto-route / MTU / strict-route）、日志级别、测速 URL、**界面语言（English / 简体中文，切换后整壳重建）**、**DNS 覆盖**（启用 fake-IP + 自定义 nameserver，写入每个 profile 的 `dns` 段）+ **Sniffer** 嗅探开关、**NTP 覆盖**（启用 + 服务器）、主题（System/Light/Dark）、**强调色（蓝/绿/紫/橙/粉/红，重建 `core.Theme` 并 `SetTheme`）**、日志过滤、Proxy providers 与 **Rule providers** 刷新/更新、**订阅自动更新**（关闭/每小时/每 6 小时/每天）
- **Maintenance** — 重启核心（重新应用当前 profile）、清空 DNS 缓存、清空 fake-IP 池、**DNS 查询**（记录类型可选 A/AAAA/CNAME/TXT/MX，向核心解析器查询并显示结果）、**配置预览**（显示合并后的实际运行 YAML，控制器密钥打码）、**出口 IP 检测**（经本地混合端口请求检测 URL，可自定义地址）、**服务可用性检测**（对可配置的 URL 列表经混合端口并发探测，显示状态与延迟）、**IP 信息查询**（经混合端口请求可配置的 IP 信息 JSON，如 `ip-api.com/json`，显示 IP/国家/城市/ISP/ASN 等字段）
- **Backup** — 导出全部 profile + 设置为单个 JSON（系统保存对话框）；从备份文件恢复（系统文件选择器），恢复后自动重载设置并重新应用活跃 profile
- **Tailscale（tsnet）** — Settings → Tailscale：开关、认证密钥、主机名、控制服务器（Headscale）、出口节点、接受子网路由、UDP、临时节点、通告标签、自动分流；**状态行**（`tailscale-status` / `tailscale-status-text`）从核心日志里读节点状态：`Off` → `Apply Tailscale to load the node` → `Not started yet…`（带「启动节点」按钮）→ `Starting the tsnet node…` → **`Waiting for login; open the link below`** 并显示登录链接（`tailscale-auth-url`）与「复制链接」→ `Connected to the tailnet`。tsnet 首次拨号才启动，所以「启动节点」按钮会触发一次延迟探测来拉起它。启用后把 mihomo 的 `tailscale` 出站（`github.com/metacubex/tailscale/tsnet`，跑在 gvisor 用户态网络栈里）注入每个 profile：节点 `tsnet`、选择器分组 `Tailscale`（可切 `tsnet` 或 `DIRECT`），并前置 `DOMAIN-SUFFIX,ts.net`、`IP-CIDR,100.64.0.0/10`、`IP-CIDR6,fd7a:115c:a1e0::/48` 三条分流规则；开着 DNS 时再为 `+.ts.net` / `ts.net` 写入 `nameserver-policy: ts://tsnet`（MagicDNS）。tsnet 不需要系统 VPN 槽位，所以 Android 上 clash-go 占着 VPN 也能同时连 tailnet，不用再装 Tailscale App

## 运行

```sh
go test ./...            # 单元 + nsgotest 无窗口集成测试（含真实内嵌 mihomo）
nsgo test                # 带 ownership 检查的测试
nsgo check               # vet + 目录/术语检查
nsgo dev                 # 桌面热重载
nsgo build               # 按 nsgo.yaml 构建全部目标到 dist/
```

`nsgo.yaml` 配置的构建目标：`macos_arm64`、`windows_x64`、`ios_simulator`、`android_arm64`。`build.tags` 带 `with_gvisor`，用来编进 mihomo 的 gvisor 出站（Tailscale/tsnet 依赖它）。

## 自动更新配置

`nsgo.yaml` 的 `updates:` 段已配置（`updates.key` 为 `nsgo keygen` 生成的公钥，私钥需在发布环境设置 `NSGO_UPDATES_KEY`）。带私钥的 direct 构建会签名安装包并写出 `nsgo-update.yaml`；应用内 Settings → Updates 提供自动检查开关、发布渠道（默认/beta/nightly）与手动检查。

## 与 FlClash 的差异（明确的边界）

- **核心**：FlClash 用 Rust 的 Concord 核心（mihomo 分支）作为独立进程/FFI；这里直接把上游 **mihomo Go 库**编进同一个二进制，省掉跨进程 IPC 与平台桥接，桌面与移动端行为一致。
- **Web 目标**：mihomo 依赖 Unix 系统调用，无法编译到 js/wasm，因此未列入构建目标。
- **移动端 TUN**：NSGo 暂无 VpnService / NetworkExtension 桥接，移动端以本地混合代理端口工作（TUN 开关只在桌面显示）；要在手机上做系统级 VPN 需要给 NSGo 增加原生 VPN 扩展。
- **系统代理**：NSGo 没有系统代理 API，未实现。
- **MITM / 脚本**：FlClash 的 MITM 抓包与 JavaScript 规则脚本来自其 Concord 核心分支，上游 mihomo 无对应能力，未移植；自定义规则通过规则编辑器与 Override YAML 实现。
- **Tailscale**：用 mihomo 自带的 `tailscale` 出站（`metacubex/tailscale` 的 tsnet，用户态 gvisor 网络栈，需要 `with_gvisor` build tag，已写进 `nsgo.yaml` 的 `build.tags`），由 Settings → Tailscale 注入配置，不依赖 Concord 分支。
- **延迟测试**：逐节点调用 `/proxies/{name}/delay`，限并发 6，结果取控制器 `history` 最后一条。
- **配置写入**：应用设置（端口/模式/日志级别/IPv6/allow-lan/控制器地址+secret）在每次应用 profile 时覆盖写入（`internal/engine/config.go`）。

## 测试

- `internal/clash`：httptest 模拟控制器，覆盖全部 REST 端点与流式解码。
- `engine_test.go`：真实内嵌 mihomo 启动、应用含 Selector 分组的 profile、切节点、切模式、延迟测试、配置合并、profile 存储；Tailscale 注入（`tsnet` 出站、`Tailscale` 分组、三条分网规则、`ts://tsnet` MagicDNS 策略、与 profile 重名时自动加后缀）以及内核能否加载该出站。
- `ui_flow_test.go`：无窗口驱动整个 App —— 启动后核心 Running、切 Global 模式生效、Proxies 页选节点、通过对话框从本地 HTTP 服务器添加订阅并激活；Tailscale 设置页开关后代理页出现 `Tailscale` 分组与 `tsnet` 节点。
- `tailscale_status_test.go`：把 tsnet 的日志行喂给 `tailscaleLogState.applyLog`，核对 starting → login（带链接）→ connected 的状态机，以及无关日志不改状态。
- 需要 `with_gvisor` 的两个 Tailscale 测试在无该 tag 的 `go test ./...` 下自动跳过（用 `nsgo test` 或 `go test -tags with_gvisor ./...` 会真跑）。


## UI/UX 与移动端适配

- **响应式**：≥840pt 宽窗口为侧栏，窄窗口为底部 6 格标签栏；窄屏把 Dashboard 标签简写为「Home / 首页」避免截断（宽屏仍为 Dashboard）。
- **设计语言**（还原 FlClash，配色取自正在运行的 FlClash 窗口，见 `theme.go` 的 `applySurfaces`）：平铺卡片——无边框、无投影，靠底色区分层级；深色页底 `#101010`、卡片 `#212121`、块 `#313131`、文字 `#f7f7ff`，浅色页底 `#f4f4f9` + 白卡片；圆角 16；强调色默认 FlClash 蓝 `#4284f7`（蓝/绿/紫/橙/粉/红可选）。仪表盘按 FlClash 布局：状态卡（`状态` + 绿色 `运行中` 胶囊 + 大号当前节点名 + 分组/类型标签 + 56pt 圆形主按钮：运行中显示暂停、停止时显示播放 + 配置/核心两栏）、出站模式分段控件（规则/全局/直连）、流量卡（↓ 下载 / ↑ 上传 加粗 30pt 数值 + 强调色曲线）、内存与概览卡；宽屏（≥900pt）卡片两列并排。`TestThemeSurfaces` 守住深色 `#101010 / #212121` 与强调色。
- **手机布局回归测试**（`ui_polish_test.go`）：Dashboard 分组/节点选择器在 390pt 内且分两行、Profile 卡片操作按钮换行后不越界、窄/宽标签文案正确。
- **中文词条完整性测试** `TestAllTranslationKeys`：扫描所有 `a.t("…")` key，缺失中文翻译即失败（现覆盖全部 378 个 key）。
- **原生截图**（`ui_screenshots_test.go`）：`CLASH_GO_SHOT=1 nsgo test -target macos -run TestUIScreenshots` 会把六个标签页的 390×844 手机版和 1120×760 的宽屏仪表盘截到 `.nsgo/test/screenshots/macos/`；`CLASH_GO_SHOT_APPEARANCE=dark`、`CLASH_GO_SHOT_LANG=en` 可切换深色与英文。

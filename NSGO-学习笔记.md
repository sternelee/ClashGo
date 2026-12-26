# NSGo 学习笔记（读 llms-full.txt）

> 来源：`llms-full.txt`（nsgo.dev 全站文档，82 页 / 10745 行）。
> 本笔记中的代码片段**已在本仓库 `github.com/nsgo-dev/nsgo v0.7.0` 上编译通过**。

---

## ⚠️ 第一件必须知道的事：文档 ≠ 你锁的版本

`llms-full.txt` 描述的是**当前最新版**（写作时 nightly `v0.7.1-nightly.20261224`）。本仓库 `go.mod` 锁的是 **v0.7.0**，两者 API 有实际差异。照文档抄会直接编译失败。

已实测确认的差异（v0.7.0 中**不存在**）：

| 文档写法 | v0.7.0 实际替代 |
| --- | --- |
| `core.VStack(style, ...)` / `core.HStack` / `core.ZStack` / `core.Spacer()` | `core.View{Style: core.Style{Direction: core.Column/Row, Gap: n}}`；`ui.HStack{Gap, Children}`；`ui.Spacer{}` |
| `core.Format("%d files", n)` | `strconv` / `fmt.Sprintf`（写在 `ContentFunc` 里） |
| `core.ColorBackground` / `core.ColorTextMuted` / `core.ColorSurface` | `ui.ColorsOf(cx).Background()` / `.Muted()` / `.Text()`（或 `core.Style{}` 里的 `StyleFunc`） |
| `ui.VStack{}` | 无，用 `ui.HStack` 或 `core.View` |

证明：

```sh
# v0.7.0 报 undefined，nightly 通过
go build ./...
```

所以：**读文档学思路，写代码以 `go doc` 为准**。

```sh
go doc github.com/nsgo-dev/nsgo/core View
go doc -all github.com/nsgo-dev/nsgo/core | grep '^func '
go doc github.com/nsgo-dev/nsgo/ui List
```

想升级到文档版本（会带上 `VStack` 等新 API）：

```sh
go get github.com/nsgo-dev/nsgo@v0.7.1-nightly.20261224   # 或等正式版
go fix ./...                                               # 旧名字会被自动改写
```

---

## 1. 心智模型

- **组件是普通 Go 结构体**，返回 `core.Node`。`core` 是无样式的原语（`View`/`Text`/`Image`/`Scroll`/`List`/`Input`）；`ui` 是带主题外观的控件；`base` 是有行为无外观的版本。
- **组件只跑一次**。之后一切变化由**信号（signal）**驱动，且**只有读取该信号的绑定重跑**。
- **布局 = CSS flexbox**，默认列方向，和 React Native 一样。`Direction`、`JustifyContent`、`AlignItems`、`Gap`、`Padding`、`FlexGrow`、`Width: core.Pt(220)` / `core.Pct(50)`。
- **样式 = `core.Style` + Tailwind 类**。`Class` 在 `Style` 下面，`Style` 赢。
- **线程规矩很硬**：响应式图属于 engine goroutine，不加锁。从别的 goroutine 读写 `Signal`/`Collection`/`Scope` 是数据竞争（dev/test 构建会 panic）。跨线程只走 `cx.Post(fn)` / `cx.Run(fn)`，或者用 `core.NewResource` / `core.NewAsyncMemo` 让框架代劳。

## 2. 状态

| 用途 | API |
| --- | --- |
| 单值 | `core.NewSignal(cx, v)` / `NewSignalFunc`（切片等不可比较类型必须用 Func 版） |
| 派生缓存 | `core.NewMemo` / `NewMemoFunc`（懒计算，没人读就休眠） |
| 列表（每项独立信号） | `core.NewCollection(cx, keyFn, items)` — 改一项只重跑一行 |
| 选择 | `core.NewSelector`、`ui.NewSelection` |
| 撤销重做 | `core.NewHistory` |
| 落盘 | `core.NewPersisted(cx, key, def, opts)` 或 `cx.Storage().GetItem/SetItem` |
| 外部来源 | `core.From`、`core.Watch`（副作用） |
| 批量写 | `cx.Batch(func(){...})` — 下游效果只跑一次 |

`cx.Cleanup(fn)` 在当前 owner 释放或重跑前执行。

## 3. 异步与网络

`net/http` 全平台可用。**别自己开 goroutine 直接改 signal**，用：

```go
res := core.NewResource[struct{}, []Proxy](cx, nil,
	func(ctx context.Context, _ struct{}, _ core.ResourceInfo) ([]Proxy, error) {
		// 这段跑在独立 goroutine，ctx 会被取消
		return fetch(ctx)
	})
res.Get() / res.Err() / res.Loading() / res.State() / res.Refetch() / res.Mutate()
```

`core.Suspense` 管 pending，`core.Catch` 管错误。链式请求用 `core.NewAsyncMemo`（`source` 里读上一个的 `Get()` 自动串行），刷新时用 `core.NewAsyncTransition` 避免界面闪回 fallback。

## 4. 列表与导航

```go
core.List{
	Count: func() int { return len(items.Get()) },
	Key:   func(i int) any { return items.Get()[i].Name },  // 行会复用，Key 必须稳定
	EstimatedSize: 56,
	Row: func(cx *core.Scope, r core.ListRow) core.Node { ... },  // 在 ContentFunc 里读 r.Index()
	Empty: ..., Header: ..., Footer: ..., OnLoadMore: ..., StickyHeaderIndices: ...,
}
```

导航用 `base.NewNav(cx, route...)` + `nav.Stack(style, pageFn)`，页面用 `ui.NavPage(cx, base.NavPage{...}, ui.NavHeader{...})` 包一层才有背景和头部。桌面侧栏/分栏用 `ui.TabShell`（`Widths` 可让窄窗口变底栏、宽窗口变侧栏）或 `base.SplitView`。

## 5. 主题与颜色

- 想跟主题走（含深色）：**放在 `StyleFunc` 里**，`colors := ui.ColorsOf(cx)`，再用 `colors.Background()/.Text()/.Muted()/.Border()/.Accent()/.Danger()`。
- 硬编码 `core.RGB(0x...)` 在深色模式下会瞎。
- 自定义主题：`theme := core.DefaultTheme(); theme.Light.Accent = ...; cx.SetTheme(theme)`（可作用于子树）。
- v0.7.0 的 `core.Color*` 语义色常量还没有，别用。

## 6. 测试

`nsgotest` 无窗口起整个 app，用选择器当用户：

```go
func TestMain(m *testing.M) { nsgotest.Main(m) }

app := nsgotest.Start(t, Root)
app.Find("id:presses").Text
app.Press("role:button Press me")
app.Type("id:draft", "hello")
app.WaitFor("text:hello", time.Second)
```

选择器：`text:`、`id:`（TestID）、`role:`、`label:`、嵌套用 ` >> `。
时间由测试时钟控制：app 里用 `cx.Now()` 而不是 `time.Now()`，测试里 `app.Advance(d)`。

## 7. 命令

```sh
nsgo dev                 # 本机运行，保存即热重载
nsgo dev -target web     # 浏览器
nsgo dev -target ios_simulator
nsgo test                # 无窗口跑测试
nsgo test -target android
nsgo build               # 按 nsgo.yaml 的 targets 出包到 dist/
nsgo check               # vet + 术语表 + Tailwind 类检查
nsgo doctor              # 本机能构建哪些 target
nsgo dev -devtools       # Elements/State/Profiler/Causal/Recorder 面板
nsgo dev -trace          # 每次更新改了哪些视图、由哪行代码引起
nsgo dev -highlight      # 红了说明重渲染范围太大
```

`nsgo dev -automation` 还能让 agent 直接操作运行中的 app（通过 `nsgo mcp`）。

## 8. 打包

`nsgo.yaml` 管一切：`id`、`version`、`dev.target`、`build.targets`、图标、权限文案、`apple.info`、`android.permissions`。发布走 `nsgo build` → `dist/`，安装包/签名/商店另有 `nsgo publish` 系列。

---

## 9. 已在本仓库验证可编译的最小写法（v0.7.0）

```go
func Screen(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	items := core.NewSignalFunc(cx, []proxy(nil), nil)
	selected := core.NewPersisted(cx, "selected", "", core.PersistOptions{})
	nav := base.NewNav(cx, 0)

	return core.View{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
		nav.Stack(core.Style{FlexGrow: 1}, func(cx *core.Scope, route int, _ func() int) base.NavPage {
			return ui.NavPage(cx, base.NavPage{Title: "Proxies", Children: []core.Node{
				core.List{
					Count: func() int { return len(items.Get()) },
					Key:   func(i int) any { return items.Get()[i].Name },
					Row: func(cx *core.Scope, r core.ListRow) core.Node {
						p := func() proxy { return items.Get()[r.Index()] }
						return core.View{
							Role:    core.RoleButton,
							OnPress: func(core.PressEvent) { selected.Set(p().Name) },
							Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12,
								Padding: core.Symmetric(10, 16)},
							Children: []core.Node{
								core.Text{ContentFunc: func() string { return p().Name },
									Style: core.Style{FontSize: 15, FontWeight: core.FontWeightMedium}},
								ui.Spacer{},
								ui.Badge{TextFunc: func() string { return p().Type }},
								core.Text{ContentFunc: func() string { return strconv.Itoa(p().Delay) },
									Style: core.Style{FontSize: 12, Color: colors.Muted()}},
							},
						}
					},
					Empty: core.Text{Content: "Nothing yet"},
				},
			}}, ui.NavHeader{Trailing: []core.Node{
				ui.IconButton{Icon: lucide.Plus, Label: "Add", Variant: ui.IconButtonGhost, OnPress: func() {}},
			}})
		}),
	}}
}
```

---

## 10. 一句话总结

NSGo = 「Go 写一遍，各平台用自己的原生控件画」。核心是**信号驱动的响应式树 + flexbox 布局**，难点不在语法而在两件事：**跨 goroutine 会崩**，以及**文档版本和你锁的版本对不上**。

---

## 11. 实战产出：`proxy.go`（本仓库可跑）

按第 9 节的最小写法扩成一个真能跑的练手屏，覆盖笔记里几乎每一节：

| 笔记章节 | 在 `proxy.go` 里的落地 |
| --- | --- |
| §2 状态 | `proxies`（`NewSignalFunc`，切片不可比较）、`selected`（`NewPersisted`）、`fast`（`NewMemo` 派生过滤后重算） |
| §3 异步 | `core.NewResource` 加载假数据（400ms），`loaded.Loading()/Err()/Refetch()` 驱动 Badge 与刷新按钮 |
| §3 线程 | `startDelayTest` 在 goroutine 里测延迟，结果用 `cx.Post` 写回信号（直接写会 panic） |
| §4 列表/导航 | `base.NewNav` + `nav.Stack` + `ui.NavPage`，行用 `core.List{Count,Key,Row,Empty}` |
| §5 主题 | 颜色一律 `ui.ColorsOf(cx).Muted()/.Danger()`，不硬编码 RGB |
| §6 测试 | `proxy_test.go`：`WaitFor` 等 Resource 落地、点行验证选择、点图标按钮验证错误文案 |

几处实测细节（文档没写清、踩过才知道）：

1. **`Resource.Get()` 返回 `(T, bool)`**，不是 `T`。笔记 §3 写的 `res.Get()` 单返回值是简写，实际要 `v, ok := res.Get()`。
2. **`Resource` 的值不能直接喂 `Signal.Set` 到列表**：用 `core.WatchFunc(cx, func() []proxy {...}, nil, func(v){ proxies.Set(v) })` 桥接，第二参 `equal` 传 `nil` 表示切片按引用比较——所以 `Refresh` 时务必返回**新切片**，原地改元素不会触发重渲染。
3. **`IconButton.OnPress` 是 `func()`，没有 `PressEvent`**；`core.View.OnPress` 才是 `func(core.PressEvent)`。两者不要混。
4. **图标是函数不是值**：`lucide.Plus` 的类型本来就是 `func() *core.SVG`，正好满足 `Icon func() *core.SVG`；写成 `lucide.Plus()` 反而编译错。
5. **`ui.NavPage(cx, page, header)` 的 header 是必填位置参数**（不是可选）。
6. **测试里 `Press` 只收一个选择器字符串**：`app.Press("role:button", "US-03")` 编译不过；要么 `"role:button US-03"`（role + name），要么 `"text:US-03"`。
7. **`nsgo check` 除了 vet 还会查 Tailwind 类和术语表**，`go vet` 过了不代表 `nsgo check` 过。

跑起来：

```sh
nsgo dev            # 本机窗口
nsgo dev -target web # 浏览器，实测 23.8s 首构建
nsgo test           # 3 个测试全绿
```

---

## 12. 下一步可以练的（按笔记顺序）

1. 把 `fetchProxies` 换成真 Clash API（`net/http` 全平台可用），`Resource` 的 `source` 传当前选中的 profile，体会"source 变了自动重载 + 旧请求被 cancel"。
2. 延迟测量改成 `core.NewAsyncMemo` 链式，刷新用 `core.NewAsyncTransition` 避免闪 fallback。
3. 列表换成 `core.NewCollection`（改一个延迟只重跑一行），对比现在整片 `proxies` 信号重渲染的差异——配 `nsgo dev -trace` 看谁重跑了。
4. 加 `ui.Tabs` 切"全部/快速/超时"三组，用 `ui.NewSelection`。
5. 打包验证：`nsgo build` 出 `dist/`，`nsgo doctor` 看本机能出哪些 target。

# 嵌入与 Agent 接口指南

本文对应仓库当前真实公开 API，说明如何把 GoMolView 嵌入自己的 MyGo 宿主窗口，以及 Agent/外部程序如何通过数据接口驱动轨迹、振动、样式与主题。核心包（`chem`、`trajectory`、`viewer`）不依赖 MyGo；只有 `mygoview` 适配层依赖 MyGo。

## 1. Component 边界：最小视口与外部组合

### 1.1 最小 `Component.View()` 包含什么

`mygoview.New(mygoview.Options{...})` 创建 `*mygoview.Component`，`component.View()` 返回一个 `ui.Bitmap` 支撑的 `ui.Element`，可挂载到当前 MyGo view 上下文。一个最小嵌入视口只包含：

- **位图化学场景视口**：在单个渲染 worker goroutine 上同步渲染 Session 快照，主线程执行 `Bitmap.Update`。默认填充父容器，默认最小尺寸为 `mygoview.MinViewportWidthDIP`（360 DIP）× `mygoview.MinViewportHeightDIP`（214 DIP）。默认样式可链式覆盖，例如 `.Style(style.MinWidth(0), style.MinHeight(0))`。
- **6 个视口内图标按钮**（均为 28×28 DIP，带可访问名称、tooltip 和快捷键；相机转动动画进行中忽略点击与键盘触发）：
  - 右上角竖排 4 个：`Reset view`（恢复默认朝向并适配，保留结构/表示/选择）、`Fit Camera`（保持观察方向做视口感知适配）、`Clear Selection`（清空原子选择并退出键盘原子漫游，不动相机）、`Enter fullscreen` / `Exit fullscreen`（只切换 `Component` 的全屏请求状态）。
  - 右下角竖排 2 个：`Zoom in`、`Zoom out`（160 ms 动画缩放）。
- **条件 HUD（默认隐藏，满足条件才显示）**：
  - 左下角测量摘要：仅当选中末尾 2、3、4 个原子构成距离、角度、二面角测量时显示。
  - 左上角键盘原子漫游 HUD：仅在视口本身获得焦点后按 `Tab`/`Shift+Tab` 进入原子漫游时显示，与 Session 中共享的青色 3D 光标同步。
- **交互与快捷键**：滚轮缩放、主键拖拽旋转、`Shift+drag` 平移、点击拾取默认选中原子/键（`Ctrl+click` 切换多选，均通过 `Session` 选择）；视口或内部按钮聚焦时支持方向键/`WASD` 平移、`IJKL` 旋转、`F5` Reset、`Ctrl+F` Fit、`Ctrl+=`/`Ctrl+-` 缩放、`F11` 全屏请求切换、`Tab`/`Shift+Tab` 漫游原子、`Enter` 对游标原子做选择切换、`Esc` 清选择/退出漫游并把未消费的 Esc 留给宿主。

全屏按钮、`F11`、`FullScreen()`、`SetFullScreen(v)`、`ToggleFullScreen()` 维护的都只是共享的全屏请求信号（MyGo 信号，可在 `Show`/`Watch` 中读取）。`Component` 自己**不会**调用系统窗口全屏 API，也不会因切换全屏而移动相机或清空选择；系统窗口切换与侧边栏显隐由宿主桥接（见第 3 节）。

关闭与生命周期：调用方拥有 `Session` 和 `Renderer`；关闭窗口或移除元素时会触发 MyGo scope 清理并停止对应挂载点的 worker，用完也可显式调用幂等的 `component.Close()`（关闭后 `SetTheme`、`SetRenderOptions` 返回 `mygoview.ErrComponentClosed`，`Invalidate` 为空操作）。所有 MyGo 元素、`View` 调用、`SetTheme`、`SetRenderOptions`、全屏状态方法都必须在主线程执行。

### 1.2 不在最小 Component 内的东西（均由宿主外部组合）

以下功能**不在** `Component.View()` 里，宿主按需在外面并排放置：

- `mygoview.NewControls(mygoview.ControlsOptions{Session: s, Component: c})` → `controls.View()`：表示形式（ball-and-stick / wireframe / CPK）、超胞、结构/性质摘要等设置面板。它不再重复视口里的 Fit/Clear 按钮。
- `mygoview.NewTimelineControls(mygoview.TimelineOptions{Document: doc, Session: s, Component: c})` → `timeline.View()`：轨迹帧步进/滑块/播放、优化曲线（能量、最大梯度）、IR 与 Raman 光谱图、振动模式选择与箭头/几何预览。用完或组件关闭时调用 `timeline.Close()`（取消计时器、清除振动箭头并恢复平衡几何；`View` 自身的 `OnCleanup` 也会清理状态）。
- 优化曲线和 IR/Raman 图的独立数据结构与绘制函数目前是 `mygoview` 内部实现，随 `TimelineControls.View()` 一起挂载，**没有**单独导出的 `NewOptimizationChart` / `NewIRChart` 组件。若 Agent 或宿主想要不同位置、不同样式的优化曲线或 IR/Raman 图，应基于 `trajectory.Document.Frames` 与 `Document.Vibrations.Modes` 自己在外部绘制图表并与视口并列组合。
- 配色边界：`Theme`（第 4 节）只作用于 `Component` 的场景、画布背景和视口内按钮/HUD。`Controls` 与 `TimelineControls` 面板（含其中的优化曲线、IR/Raman 图）使用 MyGo 的 `style.Palette` 主题色，不随 `Component.SetTheme` 改色；宿主/Agent 在视口外自绘的图表颜色完全由宿主/Agent 自己负责。

## 2. Agent 数据接口与 Session 驱动

### 2.1 解析与 `trajectory.Document`

```go
doc, err := trajectory.Parse(ctx, r, trajectory.ParseOptions{})
```

- 协议：`gomolview.trajectory/v1` JSON Lines（UTF-8、不允许 BOM，每行一个完整 JSON 对象），记录顺序固定为 `header` → 连续 `frame`（index 从 0 起严格连续）→ 可选单个 `vibrations` → `end` → EOF。
- 默认安全预算（`ParseOptions` 数值字段为 0 时取默认值，负数报 `ErrInvalidOptions`）：`MaxBytes` 256 MiB、`MaxLineBytes` 16 MiB、`MaxAtoms` 100,000、`MaxFrames` 100,000、`MaxModes` 1,000,000。`Parse` 遵守 `ctx` 取消。
- 严格性：任何模式都拒绝重复 JSON 键和未知记录类型/schema；默认还拒绝未知对象字段，显式设 `ParseOptions{AllowUnknownFields: true}` 才放宽未知字段（不放宽重复键与未知 type/schema）。
- 部分文档语义：生产方标记 `complete=false` 的 `end` 是合法输入（`Complete=false, err=nil`）；干净 EOF 但缺 `end` 或最后一行截断时，返回已解析前缀 `Document`（`Complete=false`）及匹配 `ErrMissingEnd` / `ErrTruncated` 的错误；硬协议错误也可能返回非空的部分 `Document`。**默认约定是 `err != nil` 即拒绝使用**；只有宿主明确选择处理部分结果时才检查 `Complete` / `errors.Is` 后读取前缀。
- 主要字段：
  - `doc.Header`：`Atoms []trajectory.AtomSpec`（`ID`、`Element`、`Label`）、`Units`（长度恒为 Å、能量 Hartree、频率 cm⁻¹ 等）、`Source` 等。
  - `doc.Frames []trajectory.Frame`：`Positions []chem.Vec3`（Å），可选物理量用 `Has*` 标志区分缺失与零值（`Energy/HasEnergy`、`Step/HasStep`、`GradientNorm/HasGradientNorm`、`MaxGradient/HasMaxGradient`）以及 `Converged`。
  - `doc.Vibrations *trajectory.Vibrations`（可为 nil）：`FrameIndex` 指向平衡参考帧，`Modes []VibrationMode`。每个 mode 有 `Index`、`Frequency`、`Kind`（`trajectory.KindVibration` = `"vibration"`，或 `KindRigid` = `"rigid"`，空字符串按普通振动处理）、`Displacement []chem.Vec3`（**无量纲显示方向向量**，不是平衡坐标，也不是以 Å 计的物理振幅），以及 `IRIntensity`（km/mol，`HasIRIntensity`）、`RamanActivity`（Å⁴/amu，`HasRamanActivity`；常量 `trajectory.RamanActivityUnit`）、`ReducedMass`（amu，`HasReducedMass`）。

### 2.2 `Structure` / `DisplacedStructure` 与 `SetTrajectoryFrame` / `SetVibrationVectors`

- `st, err := doc.Structure(frameIndex)`：`frameIndex` 是 `doc.Frames` 的 **0 基切片下标**（合法范围 `0 <= frameIndex < len(doc.Frames)`）。返回全新的不可变结构：原子 `ID` 取 header、`SourceSite` 取行号、`Element`/`Label` 来自 header，`Epoch` 恒为 `0`，`Bonds` 为 nil，`Cell` 为 nil（v1 无晶胞晶格）。位置切片为新分配，不与文档共享内存。
  - 因为 `Document.Structure` 的 `Epoch` 恒为 0，推荐用 `doc.Structure(0)` 创建 `viewer.NewSession`（`NewSession` 采用初始结构的 `Epoch`），后续所有帧即可直接传给 `SetTrajectoryFrame`。
  - 需要球棍/线框键时自行推断一次并挂到各帧（与 `TimelineControls` 做法一致）：
    ```go
    bonds, err := chem.InferBonds(ctx, st0, chem.DefaultLimits(), chem.BondInferenceOptions{})
    if err != nil { /* handle */ }
    st.Bonds = bonds // 对每一帧 Structure(i) 都设置后再 SetTrajectoryFrame
    ```
    `chem.InferBonds` 得到的是**按距离推断的连接**，不是文件中确定的化学键表，宿主展示时不得把推断键或推断键级当作确定化学事实。v1 JSONL 本身也不携带键表。
- `st, err := doc.DisplacedStructure(modeIndex, amplitude)`：
  - `modeIndex` 是 `doc.Vibrations.Modes` 的 **0 基切片下标**（不一定是 mode 的 `Index` 字段值）；参考几何取自 `Vibrations.FrameIndex` 对应的平衡帧。
  - 计算 `pos[i] + amplitude * mode.Displacement[i]`，`amplitude` 必须有限、结果坐标有限；返回新的不可变 `*chem.Structure`（`Epoch` 仍为 0，`Bonds` 为 nil）。显示动画的 `amplitude` 是视觉缩放系数（例如按最大位移范数归一化后乘视觉振幅），不是物理振动的 Å 振幅。
  - 用于几何位移预览：`st.Bonds = bonds` 后调用 `session.SetTrajectoryFrame(st)` 并 `component.Invalidate()`；恢复时传回平衡帧 `doc.Structure(refFrame)`（同样挂好 `Bonds`）。
- `session.SetTrajectoryFrame(structure) error`：
  - 替换为同一模型的另一几何帧，保留相机、style、选择、游标、场景参数（如超胞）、palette、振动箭头位移以及 `ModelEpoch`（`Epoch` 必须等于 Session 当前 model epoch；原子数、顺序、`ID`、`Element`、`SourceSite`、`SymmetryOperation` 与晶格也必须匹配，否则返回包装 `viewer.ErrIncompatibleTrajectoryFrame` 的错误，且 Session 状态不变）。
  - 它**不会**自动清除此前用位移结构写入的坐标——从位移动画恢复平衡几何要用平衡帧调用它。它也不会自动清除 `SetVibrationVectors` 设置的箭头（箭头跨帧保留）。
- `session.SetVibrationVectors(vectors []viewer.AtomDisplacement) error`：
  - 设置/替换原子位移**箭头叠加层**（不移动原子球位置）：每项 `{Atom: chem.BaseCellAtomID, Vector: viewer.Vec3}`，Vector 单位为 Å 的视觉偏移。`nil` 或空切片清除叠加层。
  - 校验：原子数不得超过结构原子数；`Atom` 必须存在且唯一；每个分量有限且绝对值 ≤ `1e6`。叠加层跨 `SetTrajectoryFrame` 保留，由 `SetStructure`/`SetStructureIfEpoch` 清除。做纯箭头模式展示时通常先 `SetTrajectoryFrame` 切到平衡参考帧，再 `SetVibrationVectors(vectors)`，最后 `component.Invalidate()`。
- **为什么每次外部改 Session 后都要 `component.Invalidate()`**：`Session` 的方法可并发调用，但不会主动向 `Component` 推送变更通知。宿主/Agent 在 Session 外部调用 `SetStyle`/`SetStyleIfRevision`、`SetSelection`/`SelectAtoms`、`SetScenePalette`、`SetTrajectoryFrame`、`SetVibrationVectors` 等之后，必须调用 `component.Invalidate()` 调度新帧并通知 `Controls` 等观察者（`Invalidate` 可任意 goroutine 调用，但它不会重绘宿主外部图表）。`Component.SetTheme` / `SetRenderOptions` 自己会发布状态并请求重绘，不需要额外 `Invalidate`；只有紧接着又改了 `Session.Style` 时才再调一次 `Invalidate`。
- 乐观并发与 `Revision`：`Session` 每个变更修订号递增；带 `IfRevision(expected, ...)` 的接口在 `expected` 不等于当前修订号时返回包装 `viewer.ErrStaleRevision` 的错误且不改状态。连续多步更新时，每一步后重新读取 `session.Snapshot().Revision`（或 `SetScenePaletteIfRevision` 返回后刷新 `expected`），不要把第一步的 `expected` 继续传给第二步。后台 Agent goroutine 要把 Session 更新与信号写入调度回主线程时，可在主线程 view 中先取 `uiCtx := ui.Current()`，再 `uiCtx.Post(func() { ... })`。

### 2.3 键与样式更新的最小顺序示例

```go
expected := session.Snapshot().Revision
if err := session.SetScenePaletteIfRevision(expected, viewer.TokyoNightScenePalette()); err != nil {
    // errors.Is(err, viewer.ErrStaleRevision) 时重新读取 Revision 再决定重试
}
expected = session.Snapshot().Revision // 上一步改变了 Revision，必须刷新
st := viewer.PyMOLBallAndStickStyle()    // 或保留当前 style 只改字段
if err := session.SetStyleIfRevision(expected, st); err != nil {
    // handle stale or invalid style
}
component.Invalidate() // Session 不会主动推送；通知位图重绘和外部 Controls
```

## 3. 全屏宿主桥与最小尺寸公式

### 3.1 视口与窗口最小尺寸

`mygoview` 导出：

- `mygoview.MinViewportWidthDIP = 360`
- `mygoview.MinViewportHeightDIP = 214`

`Component.View()` 默认自带 `MinWidth(360)`、`MinHeight(214)`，因此窗口最小尺寸必须按视口外侧的侧边栏一起计算，不能只设 360×214 而让宿主侧栏把视口挤小。

以仓库 CLI 窗口壳为例（左信息侧栏宽 `216` DIP，仅在非全屏显示；右 `Controls`/`Timeline` 侧栏宽 `300` DIP，仅在 `!fullScreen && showControls` 时显示）：

- 非全屏、右侧面板显示：`minW_DIP = 216 + 360 + 300 = 876`，`minH_DIP = 214`
- 非全屏、右侧面板隐藏：`minW_DIP = 216 + 360 = 576`，`minH_DIP = 214`
- 全屏：`minW_DIP = 360`（忽略右侧面板开关状态），`minH_DIP = 214`

通用公式（`sidebarW`、`panelW` 为宿主当前实际可见侧栏宽度 DIP，全屏时宿主通常把二者都设为 0）：

```text
minW_DIP = 360 + (fullScreen ? 0 : sidebarW + panelW)
minH_DIP = 214
minW_native = ceil(minW_DIP * zoom)
minH_native = ceil(minH_DIP * zoom)
```

其中 `zoom = float64(ui.Current().Zoom())`（与仓库 CLI 的 `bindWindowMinimumSize` 一致）。随 MyGo 内容缩放（`Zoom`）变化时用 `ui.Watch` 更新并向上取整后调用 `win.SetMinimumSize(w, h)`；MyGo 的 `SetMinimumSize` 在设置了 `WindowOptions.UseContentSize` 时限制的是页面内容区尺寸，且在系统全屏状态下忽略最小尺寸限制。初始 `mygo.WindowOptions` 建议设 `UseContentSize: true`，`MinWidth`/`MinHeight` 填非全屏初态（例如无右侧面板时 576×214，仅有 Component 无侧栏时 360×214）。如果嵌入方用 `.Style(style.MinWidth(0), style.MinHeight(0))` 关掉了视口自身的最小尺寸，就要相应放宽上述公式。

### 3.2 宿主桥接模式

桥接逻辑必须在 `ui.View` 的 view 函数（或其同步调用的辅助函数）内执行，这样 `ui.Watch`、`ui.Shortcut`、`ui.OnCleanup` 都在正确的 view 作用域中。参考骨架：

```go
// 在 Content: ui.View(func() { bindHost(win, component); ... }) 中调用。
func bindHost(win *mygo.Window, component *mygoview.Component) {
    offEnter := win.OnEnterFullScreen(func() { component.SetFullScreen(true) })
    offLeave := win.OnLeaveFullScreen(func() { component.SetFullScreen(false) })
    ui.OnCleanup(func() { offEnter(); offLeave() })

    if win.IsFullScreen() {
        component.SetFullScreen(true)
    }
    ui.Watch(func() bool { return component.FullScreen() }, func(on, _ bool) {
        if win.IsFullScreen() != on {
            win.SetFullScreen(on)
        }
    })

    ui.Shortcut(0, ui.KeyF11, component.ToggleFullScreen)
    // 画布 OnKey 先消费 Esc（清选择/退出漫游）；只有未消费的 Esc 会走到这里。
    ui.Shortcut(0, ui.KeyEscape, func() {
        if component.FullScreen() {
            component.SetFullScreen(false)
        }
    })
}
```

侧栏显隐用 `ui.Show(func() bool { return !component.FullScreen() }, ...)` 包住左/右侧栏。**不要把 `component.View()` 放进 `ui.Show` 的分支里**：要把它放在常驻的视口容器中，使进出全屏复用同一个已挂载 presenter、相机、选择和渲染 worker（`cmd/gomolview/window.go` 即此结构）。窗口首帧前的底色由 `WindowOptions.BackgroundColor` 控制，应与当前主题的 `RenderOptions.Background` 转成的不透明 `#RRGGBB` 保持一致（例如黑底 `"#000000"`、Tokyo Night `"#1A1B26"`、Houkmol `"#FFFFFF"`）。

## 4. 主题系统：预设、Options 规则与分工

### 4.1 公开主题构造与生命周期方法

`mygoview.Theme` 结构：

```go
type Theme struct {
    ScenePalette  viewer.ScenePalette  // 场景元素色/半径/键色与 3D 叠加色
    RenderOptions viewer.RenderOptions // 画布背景、Scale、Quality、SelectionColor
    Overlay       mygoview.OverlayTheme // 视口内按钮与 HUD 面板颜色
}
```

预设构造函数（返回新值，可直接修改字段副本）：

| 函数 | ScenePalette | 画布背景（`RenderOptions.Background`） | 视口 Overlay 特征 |
| --- | --- | --- | --- |
| `mygoview.DefaultTheme()` | `viewer.DefaultScenePalette()`：Jmol 元素色、Bondi 半径、元素双色键 | 不透明纯黑 `#000000`（`{0, 0, 0, 1}`），`Scale: 1` | `DefaultOverlayTheme()`：半透明黑底按钮/HUD、浅色文字 |
| `mygoview.TokyoNightTheme()` | `viewer.TokyoNightScenePalette()`：元素色与 Bondi 半径不变，游标 `#7DCFFF`、振动 `#BB9AF7`、晶胞线 `#414868` | `#1A1B26`，`Scale: 1` | 背景 `rgba(26,27,38,0.78)`、前景文字 `#C0CAF5` |
| `mygoview.HoukmolTheme()` | `viewer.HoukmolScenePalette()`：CYLview 元素色、Bondi 半径、纯黑键 `BondColorBlack`，游标 `#0072B2`、振动 `#333333`、晶胞线 `#B0B0B0` | 不透明白 `#FFFFFF`（`{1, 1, 1, 1}`），`Scale: 1` | 半透明白底（alpha 0.88）、深色文字 `#1F2430` |

`mygoview.DefaultOverlayTheme()` 也可单独获取。`OverlayTheme` 字段为 `Background`、`HoverBackground`、`Border`、`Foreground`（类型 `style.Color`）。规范化时**未设置（零值，`IsSet() == false`）的颜色回落到 `DefaultOverlayTheme`**，`style.Transparent` 属于已显式设置的颜色会被保留。

运行时方法（均主线程调用）：

- `component.SetTheme(t mygoview.Theme) error`
  - 先规范化零字段（零 `ScenePalette` 归一化为 `DefaultScenePalette()`；零 `RenderOptions` 结构体归一化为 `DefaultTheme().RenderOptions`，否则 `Scale` 不在 `(0,1]` 或 NaN/Inf 时归一化为 1；Overlay 未设置色归一化），再校验 `Background` 各分量在 `[0,1]` 且非 NaN/Inf，失败返回 `ErrInvalidRenderOptions` 且完全不改状态。
  - 通过 `Session.SetScenePalette` 应用 `ScenePalette`（场景编译失败时保留原主题/背景/Overlay/Session palette），随后才发布 `RenderOptions` 与响应式 Overlay 信号并请求重绘。与当前已应用的 `ScenePalette` 相等时不会重复发给 Session，因此**只改背景或 Overlay 不会重建场景、不会增加 `Session` 的 `Revision`**。
  - `SetTheme` 只改 `Component` 的场景 palette、画布背景与视口 Overlay；**不改变 `Session` 的 `viewer.Style` 几何**，也不改宿主窗口/侧栏 `style.Palette`。要切换 Houkmol 的小球细棍几何，需另行 `SetStyle`/`SetStyleIfRevision` 应用 `viewer.HoukmolStyle()`（见第 5 节）。
- `component.SetRenderOptions(opts viewer.RenderOptions) error`
  - 只替换画布渲染选项（背景、`Scale`、`Quality`、`SelectionColor`），不改 `ScenePalette` 和 Overlay，不影响场景编译或 `Session.Revision`。`Scale` 不在 `(0,1]` 时归一化为 1；非法 `Background` 返回 `ErrInvalidRenderOptions` 且不改任何状态。
- **零值与优先级细节（容易踩坑）**：
  - `mygoview.New` 时，若 `Options.Theme` 是零值 `Theme{}`，`Component` 会**保留 Session 当前已有 palette**（不调用 `SetScenePalette`），只采用 DefaultTheme 的渲染/Overlay 默认值；若 `Options.Theme` 非零，则会在 `New` 返回前把其规范化后的 `ScenePalette` 应用到 Session（失败返回 error，Session palette 不变）。
  - 但调用 `component.SetTheme(mygoview.Theme{})` 会把零 `ScenePalette` 规范化为 `DefaultScenePalette()` 并应用到 Session——与 `New` 收到零 `Options.Theme` 的行为不同。
  - **非零 `Options.RenderOptions` 会整体覆盖 `Theme.RenderOptions`**（判断条件为 `opts.RenderOptions != (viewer.RenderOptions{})`），不是逐字段合并。因此自定义 `Scale` 或 `Quality` 时，正确写法是改 `theme.RenderOptions` 后只传 `Options.Theme`：
    ```go
    theme := mygoview.TokyoNightTheme()
    theme.RenderOptions.Scale = 0.75
    component, err := mygoview.New(mygoview.Options{
        Session:  session,
        Renderer: viewer.NewRenderer(),
        Theme:    theme,
        // Options.RenderOptions 留零值！否则例如只写 {Scale: 0.75} 会把背景覆盖成 {0,0,0,0}。
    })
    ```

### 4.2 `ScenePalette` 与 `OverlayTheme`（及 `RenderOptions`）的分工

- `ScenePalette`（`viewer.ScenePalette`）属于**场景编译输入**（存在 `Session` 中）：
  - `ElementColors`（`ElementColorScheme`）、`Radii`（`RadiusScheme`）、`BondColors`（`BondColorScheme`）决定原子球颜色/基础半径与键颜色。
  - `Cursor`、`Vibration`、`CellLine` 分别是 3D 漫游游标、振动箭头、晶胞线的颜色。
  - `Background`、`Selection` 只是给调用方的**建议值**（例如 Tokyo Night 的建议背景 `#1A1B26`、建议选中色 `#E0AF68`），`Session` **从不隐式应用它们**；实际画布背景取 `RenderOptions.Background`，实际逐帧选中高亮色取 `RenderOptions.SelectionColor`（`SelectionColor` 为零时仍用默认金色高亮，预设 `Theme` 不会自动把 `ScenePalette.Selection` 填进 `SelectionColor`）。
  - `Session.SetScenePalette(p)`（无条件，palette 变化时重编译场景并 `Revision+1`）与 `Session.SetScenePaletteIfRevision(expected, p)`（带乐观修订号校验；相同 palette 幂等不递增 Revision）单独可用，不必经过 `Component`。零字段回落默认外观；非法枚举或越界颜色返回错误并保持原状态。
- `RenderOptions` 属于**逐帧光栅参数**：`Background` 是画布背景（straight RGBA，`[0,1]`，不是 premultiplied；`mygoview` 校验其范围），`SelectionColor` 是选中高亮基色覆盖，`Scale` 是相对物理像素的分辨率比例 `(0,1]`（交互中会按像素预算进一步临时下调，停止后恢复）。改背景或 Scale 不触发场景重编译。
- `OverlayTheme` 属于 **Component 内部视口 UI**：只画 6 个角落图标按钮和测量/漫游 HUD 面板。注意主题文档里区分两种“背景”：画布背景在 `RenderOptions.Background`，Overlay 半透明面板背景在 `Overlay.Background`，两者互不替代。
- **外部图表颜色责任**：`Theme` 明确只描述 `Component` 状态。宿主或 Agent 在视口外绘制的图表在 `SetTheme` 后保持原色，更新与重绘外部图表由宿主/Agent 自己负责；`Component.Invalidate()` **不会**重绘外部图表。外部图表想跟随主题时，可读取当前主题的 `RenderOptions.Background`（坐标轴/背景对比）、`Overlay.Foreground`（文字/网格参考）或 `ScenePalette` 色值自行配色，并自行刷新其绘制信号或元素。

## 5. 元素配色、半径表与球棍几何预设

### 5.1 四套元素配色（`viewer.ElementColorScheme`）

通过 `ScenePalette.ElementColors` 选择；设置到 Session 用 `SetScenePalette` / `SetScenePaletteIfRevision`（或通过非零 `Options.Theme.ScenePalette` / `Component.SetTheme`）：

| 常量 | 来源 | 未收录元素的回退色 |
| --- | --- | --- |
| `viewer.ElementColorJmol`（0，默认） | 现有 Jmol CPK 表 | Jmol 粉 `0xFF1493` |
| `viewer.ElementColorRasMol` | Jmol 官方参考表中的经典 RasMol CPK 色 | RasMol 粉 `0xFF1493` |
| `viewer.ElementColorPyMOL` | PyMOL `Color.cpp` / `AtomInfo.cpp` 的原子命名色 | 白色（PyMOL 默认原子色） |
| `viewer.ElementColorCYLview` | CYLview 官方元素色（CYLview20 PeriodicTable 数据） | CYLview dummy 元素色 `(1, 1, 0.5)` |

自定义组合示例（PyMOL 元素色 + Alvarez 半径，保持其余默认）：

```go
p := viewer.DefaultScenePalette() // 也可基于现有 session.ScenePalette() 拷贝
p.ElementColors = viewer.ElementColorPyMOL
p.Radii = viewer.RadiusAlvarez
if err := session.SetScenePalette(p); err != nil {
    // 编译失败时 Session 保持原 palette
}
component.Invalidate()
```

场景级现成 palette 预设（返回 `viewer.ScenePalette`，不含窗口 Overlay）：

- `viewer.DefaultScenePalette()`：Jmol + Bondi + 元素双色键。
- `viewer.TokyoNightScenePalette()`：在 Default 基础上改游标/振动/晶胞线色，并给出建议 `Background`/`Selection`。
- `viewer.HoukmolScenePalette()`：CYLview 元素色 + Bondi 半径 + 纯黑键（`BondColorBlack`）+ 建议白背景。可配合 `session.SetScenePalette` 单独使用，或经 `mygoview.HoukmolTheme().ScenePalette` 使用。

`BondColorScheme` 四值及优先级：`BondColorDefault`（0）在 `Style` 中表示继承 palette 的键色，在 `ScenePalette` 中表示元素双色；`BondColorElements` 按两端原子各染半键色；`BondColorBlack` 纯黑键；`BondColorWhite` 纯白键。**非零的 `Style.BondColors` 优先于 `ScenePalette.BondColors`**。线框（wireframe）模式下只有 `BondColorElements` 画双色线，其余键色方案画纯色线；CPK/space-filling 模式不画键。

### 5.2 三种半径表（`viewer.RadiusScheme`）

通过 `ScenePalette.Radii` 选择：

- `viewer.RadiusBondi`（0，默认）：Bondi 1964 范德华半径，未收录元素回退 `1.70 Å`。
- `viewer.RadiusAlvarez`：Alvarez 2013 范德华半径（Table 1 `r_vdW`，覆盖 Z=1..96 中的 90 个元素）。**Alvarez 未制表的 6 个元素**——`61 Pm`（钷）、`84 Po`（钋）、`85 At`（砹）、`86 Rn`（氡）、`87 Fr`（钫）、`88 Ra`（镭）——以及 `Z > 96` 和未知元素统一回退 **`2.80 Å`**。
- `viewer.RadiusCordero`：Cordero 2008 单键共价半径（Z=1..96，回退 `0.77 Å`）。**Cordero 是共价半径，不是范德华（vdW）半径**；实现中直接把它作为球的基础半径，**不乘 ball-and-stick 的 vdW 比例**。因此在球棍模式下选 Cordero 会得到比 vdW×0.25/0.30 大得多的球；CPK（space-filling）下三种半径都取未乘球棍比例的基础半径再乘 `AtomRadiusScale`。

`viewer.Style` 相关字段：

- `AtomRadiusScale`：球半径整体倍数（`0` 取默认 1；负值或 NaN/Inf 会导致场景编译返回参数错误）。
- `BallAndStickVDWScale`：球棍模式基础球半径比例，0 取默认 `0.30`；对 Bondi/Alvarez 生效，Cordero 不乘该比例。
- `BondRadius`：球棍键圆柱半径（Å），0 取默认 `0.12 Å`。
- `BondColors`：非零（非 `BondColorDefault`）覆盖 palette 键色。

### 5.3 PyMOL / VESTA / Houkmol Style 预设（公开函数）

三个公开构造函数都返回 `viewer.Style`（只含几何与键色，**不会自动改 `ScenePalette` 的元素色表或半径表**），用 `session.SetStyle(style)` 或 `session.SetStyleIfRevision(expected, style)` 应用；若改动发生在 `Component` 已显示之后，再调 `component.Invalidate()`：

| 构造函数 | Representation | `AtomRadiusScale` | `BallAndStickVDWScale` | `BondRadius` | `Style.BondColors` | 说明 |
| --- | --- | --- | --- | --- | --- | --- |
| `viewer.PyMOLBallAndStickStyle()` | BallAndStick | 1 | 0.25 | 0.14 Å | `BondColorWhite` | 对应 PyMOL `preset.ball_and_stick` 几何与白棍；键色强制为白（若只要元素色需自行改 `BondColors`） |
| `viewer.VESTABallAndStickStyle()` | BallAndStick | 1 | 0.40 | 0.12 Å | `BondColorElements` | VESTA 风格球棍：球取所选基础半径的 0.40，默认两端元素色细棍 |
| `viewer.HoukmolStyle()` | BallAndStick | 1 | 0.20 | 0.08 Å | `BondColorBlack` | Houkmol 近似几何：0.20 基础半径小球、0.08 Å 黑色细棍 |

要点：

- 想要“PyMOL 风格”的完整观感通常同时设置几何和元素色，例如 `st := viewer.PyMOLBallAndStickStyle()` 配 `p := viewer.DefaultScenePalette(); p.ElementColors = viewer.ElementColorPyMOL`（白键由 `st.BondColors` 保证）。只调 `PyMOLBallAndStickStyle()` 不会把默认 Jmol 元素色换成 PyMOL 色表。
- 三个预设的 `Representation` 都是 `RepresentationBallAndStick`。若调用方之后还要切换 `wireframe` / `cpk`，像 CLI 一样显式设 `st.Representation = rep` 再 `SetStyleIfRevision` 即可（`BallAndStickVDWScale`/`BondRadius` 对非球棍模式不参与对应几何，CPK 用基础半径）。
- CLI 的对应用法（`-theme` 与 `-representation` 正交）：
  - `gomolview -input water.xyz -out a.png`（默认 `-theme default`：黑色画布/Jmol 配色）
  - `gomolview -input water.xyz -out b.png -theme tokyo-night`
  - `gomolview -input water.xyz -out c.png -theme houkmol`（`HoukmolTheme` + `HoukmolStyle` 几何/palette）
  - `gomolview -input water.xyz -out d.png -theme houkmol -representation wireframe`（Houkmol palette 与 `HoukmolStyle` 字段，表示形式改为线框；`-representation` 支持 `ball-and-stick`、`wireframe`、`cpk`）

### 5.4 Houkmol 是近似（inspired / approximation），不是复刻

`HoukmolTheme()`、`HoukmolScenePalette()`、`HoukmolStyle()` 只是**受 CYLview Houkmol 预设启发（inspired）的视觉近似（approximation）**，不是 CYLview 官方渲染器，也不精确复刻其画面：

- 保留的特征：CYLview 元素色表、纯黑键、偏小的球（`0.20` 基础半径）与细的棍（`0.08 Å`）、白色背景。
- **不包含**的特征：象限线/象限标记（quadrant markings/lines）、雾化效果（fog）、精确材质（例如 CYLview 特定的扁平黑键材质或自定义原子材质/光照模型）。ScenePalette 源码注释也明确不承诺这些效果。
- **不做 Å 换算映射**：CYLview 官方 Houkmol 乘数 `atom_scale = 0.75`、`bond_scale = 0.18` 是 CYLview 内部渲染单位，没有简单的 Å 换算关系。GoMolView 的 `BallAndStickVDWScale = 0.20` 和 `BondRadius = 0.08 Å` 是为了视觉相似人工选取的比例，不能解释为由 `0.75`/`0.18` 换算出的物理尺寸。文档、UI 或对外说明中应写“Houkmol-inspired 近似”，不要写“完全复刻 CYLview Houkmol”。

## 6. 最小可编译嵌入示例

下面示例读取一个 `gomolview.trajectory/v1` JSONL 文件（例如 `testdata/trajectory/` 下的 JSONL 或宿主自产 JSONL），把 `Component.View()` 嵌入 MyGo 窗口，外部左侧放侧栏按钮演示：帧切换（`Structure` + `SetTrajectoryFrame` + `Invalidate`）和 Houkmol 切换（`SetTheme` + `HoukmolStyle`），并完整接入全屏宿主桥与随缩放变化的最小窗口尺寸。

编译运行（在仓库根目录，纯 Go 无 cgo）：

```sh
# 将下方代码保存为 your_example.go 后（在仓库根目录执行）：
CGO_ENABLED=0 go run ./your_example.go testdata/trajectory/water_optimization.jsonl
```

示例代码：

```go
package main

import (
	"context"
	"log"
	"math"
	"os"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/mygoview"
	"github.com/OwenChan-0216/gomolview/trajectory"
	"github.com/OwenChan-0216/gomolview/viewer"
)

const sidebarDIP = 216

func bindHostWindow(win *mygo.Window, component *mygoview.Component) {
	offEnter := win.OnEnterFullScreen(func() { component.SetFullScreen(true) })
	offLeave := win.OnLeaveFullScreen(func() { component.SetFullScreen(false) })
	ui.OnCleanup(func() {
		offEnter()
		offLeave()
	})

	if win.IsFullScreen() {
		component.SetFullScreen(true)
	}
	ui.Watch(func() bool { return component.FullScreen() }, func(on, _ bool) {
		if win.IsFullScreen() != on {
			win.SetFullScreen(on)
		}
	})

	ui.Watch(func() [2]int {
		widthDIP := float64(mygoview.MinViewportWidthDIP)
		if !component.FullScreen() {
			widthDIP += sidebarDIP
		}
		zoom := float64(ui.Current().Zoom())
		return [2]int{
			int(math.Ceil(widthDIP * zoom)),
			int(math.Ceil(float64(mygoview.MinViewportHeightDIP) * zoom)),
		}
	}, func(size, _ [2]int) {
		win.SetMinimumSize(size[0], size[1])
	})

	ui.Shortcut(0, ui.KeyF11, component.ToggleFullScreen)
	ui.Shortcut(0, ui.KeyEscape, func() {
		if component.FullScreen() {
			component.SetFullScreen(false)
		}
	})
}

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: example <trajectory.jsonl>")
	}
	ctx := context.Background()
	f, err := os.Open(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	doc, err := trajectory.Parse(ctx, f, trajectory.ParseOptions{})
	_ = f.Close()
	if err != nil {
		log.Fatal(err)
	}

	st0, err := doc.Structure(0)
	if err != nil {
		log.Fatal(err)
	}
	// Bonds inferred by distance, not file-guaranteed chemical connectivity.
	bonds, err := chem.InferBonds(ctx, st0, chem.DefaultLimits(), chem.BondInferenceOptions{})
	if err != nil {
		log.Fatal(err)
	}
	st0.Bonds = bonds

	session, err := viewer.NewSession(st0, viewer.Camera{}, viewer.Style{})
	if err != nil {
		log.Fatal(err)
	}

	theme := mygoview.DefaultTheme()
	theme.RenderOptions.Scale = 1 // 写进 Theme.RenderOptions，Options.RenderOptions 保持零值
	component, err := mygoview.New(mygoview.Options{
		Session:  session,
		Renderer: viewer.NewRenderer(),
		Theme:    theme,
	})
	if err != nil {
		log.Fatal(err)
	}
	defer component.Close()

	currentFrame := 0
	status := ui.NewSignal("")
	setFrame := func(idx int) {
		st, err := doc.Structure(idx)
		if err == nil {
			st.Bonds = bonds
			err = session.SetTrajectoryFrame(st)
		}
		if err != nil {
			status.Set(err.Error())
			return
		}
		currentFrame = idx
		status.Set("")
		component.Invalidate() // Session 不主动推送变更
	}
	applyHoukmol := func() {
		if err := component.SetTheme(mygoview.HoukmolTheme()); err != nil {
			status.Set(err.Error())
			return
		}
		hs := viewer.HoukmolStyle()
		if err := session.SetStyleIfRevision(session.Snapshot().Revision, hs); err != nil {
			status.Set(err.Error())
			return
		}
		status.Set("")
		component.Invalidate() // SetTheme 不改几何 Style，这里补发样式变更通知
	}

	mygo.App.WhenReady(func() {
		var win *mygo.Window
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:           "GoMolView Minimal Embed",
			Width:           960,
			Height:          640,
			UseContentSize:  true,
			MinWidth:        sidebarDIP + mygoview.MinViewportWidthDIP,
			MinHeight:       mygoview.MinViewportHeightDIP,
			BackgroundColor: "#000000", // 与 DefaultTheme RenderOptions.Background 一致
			Content: ui.View(func() {
				bindHostWindow(win, component)
				ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0)).Children(func() {
					ui.Show(func() bool { return !component.FullScreen() }, func() {
						ui.Column().Style(
							s.Width(sidebarDIP), s.Height(s.Fill), s.Shrink(0), s.Gap(8), s.Padding(8),
						).Children(func() {
							ui.Button("Next frame").Label("Next frame").OnClick(func() {
								if len(doc.Frames) > 1 {
									setFrame((currentFrame + 1) % len(doc.Frames))
								}
							})
							ui.Button("Houkmol").Label("Houkmol").OnClick(applyHoukmol)
							ui.Show(func() bool { return status.Get() != "" }, func() {
								ui.Text(func() string { return status.Get() }).Style(s.FontSize(12))
							})
						})
					})

					// 常驻容器：不要放进 ui.Show，保证进出全屏复用同一 presenter 与相机。
					ui.Column().Style(s.Grow(1), s.Basis(0), s.Height(s.Fill), s.MinWidth(0)).Children(func() {
						component.View()
					})
				})
			}),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
```

提示：若宿主还要挂 `Controls` 或 `TimelineControls`，把它们放在与左侧栏相同的外部面板位置（`ui.Show(func() bool { return !component.FullScreen() }, ...)` 内，并在 `main` 中相应加上右侧面板宽度到 `MinWidth` 与最小尺寸 `Watch` 公式里）即可。切到 Houkmol 时如果还要同步原生窗口首帧底色，可在创建 `WindowOptions` 时直接使用所选主题的 `Background` 转 `#RRGGBB`。

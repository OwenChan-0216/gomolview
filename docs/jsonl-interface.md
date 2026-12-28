# GoMolView JSONL 交换协议草案：`gomolview.trajectory/v1`

状态：草案（v1 proposal），协议边界不变；根包 `trajectory` 提供参考 Go parser/导出实现（默认严格校验）。
关联代码契约：`chem/model.go`、`chem/extxyz.go`、`viewer/session.go`。

## 1. 定位与边界

- JSONL 是**未来 Agent / QC 宿主与 GoMolView 之间唯一结构化数据交换格式**。QC 宿主（如外部 chem_pi）负责解析 xtb/oxtb/其他程序的日志与输出文件，将其归一化为本协议；GoMolView 仓库内**不解析也不耦合任何 QC 程序的原始日志格式**。
- 本地用户直接在查看器中打开 XYZ / ExtXYZ / CIF 等已有文件属于查看器本地加载路径，**不经过本桥接边界**。
- 本格式按 JSON Lines / NDJSON 约定组织：UTF-8 文本，每个非空行是一个完整 JSON 对象。它**不是**任何官方或社区统一的化学 JSONL schema（目前也不存在官方统一的化学 JSONL 标准）；它是 GoMolView 自有的版本化协议，schema 标识为 `"gomolview.trajectory/v1"`。
- 本文件只定义**轨迹与振动数据的交换格式**，不定义 Agent 会话控制 RPC（如相机、选择、ExpectedRev 控制命令属于另一层接口）。

## 2. 编码、行与 JSON 约束

1. 编码为 UTF-8，**不允许 BOM**（UTF-8 BOM 视为非法输入）。
2. 每行包含且仅包含一个完整 JSON 对象（RFC 8259 object），即顶层以 `{` 开始、以 `}` 结束。生产方不得输出跨行 pretty-print JSON。行分隔符为 LF（`\n`）或 CRLF（`\r\n`）；最后一行允许没有末尾换行符，但其 JSON 对象本身必须语法完整。
3. 空白行：生产方**不得**输出空白行；解析器**可以**跳过仅含空格/制表符的空白行，且行号计数按物理行号记录以便报错定位。
4. JSON 对象内**禁止重复键**；Go `trajectory.Parse` 在所有模式下（包括宽松未知字段模式）都拒绝任意嵌套层级的重复键（含转义后等价的键名）。
5. 所有数值字段必须是有限 IEEE-754 双精度可表示数：
   - RFC 8259 本身不允许 `NaN`、`Infinity`、`-Infinity` 字面量；解析器还必须拒绝字符串形式的 `"NaN"`/`"Inf"` 以及超出 `float64` 范围的数值（如 `1e999`，Go `encoding/json` 解析到 `float64` 时会产生错误）。
   - 解码后仍需用 `math.IsNaN` / `math.IsInf` 做防御性检查。
6. 整数类型字段（`atomCount`、`id`、`index`、`frameCount`、`step`、`frameIndex`、mode `index` 等）必须是 JSON 整数 token（不含小数点/指数导致非整数值，字符串形式的数字也拒绝；Go 中直接解码到 `int` / `uint32` 即可拒绝 `1.5` 与 `"1"`）。整数不得为负数（除非字段说明明确允许）。
7. 未知对象字段与未知记录类型的处理策略不同（见第 7 节）：
   - 未知 `type` 记录类型、未知 `schema` 版本：**拒绝**（协议错误）。
   - 已知记录类型内的未知字段：协议草案为同版本内可选扩展保留“忽略未知字段”的兼容语义；但**当前 Go `trajectory.Parse` 默认采用严格模式，拒绝未知字段**（可通过 `errors.Is(err, ErrUnknownField)` 判定）。只有调用方显式设置 `ParseOptions{AllowUnknownFields: true}` 时才忽略未知字段；宽松模式也不会放开重复键或未知 `type`/`schema`。

## 3. 记录序列与状态机

单文件/单流恰好承载 **1 个 document**，记录顺序固定：

```text
header  ->  frame (index=0)  ->  frame (index=1) ...  ->  [vibrations]  ->  end  ->  EOF
```

- `header`：恰好 1 个，必须是第一条非空记录。
- `frame`：至少 1 个。`index` 从 `0` 开始严格连续递增（`0, 1, ..., K-1`），不得重复、跳号、倒序。`K` 即总帧数。
- `vibrations`：可选，**至多 1 个**。若存在，必须位于所有 `frame` 之后、`end` 之前。通过 `frameIndex` 引用已经发出的平衡参考帧（通常即最后一帧优化收敛结构）。
- `end`：恰好 1 个，必须是最后一条非空记录。`end` 之后到 EOF 之间不得有任何非空白内容。
- v1 **不支持**在同一流中拼接多个 document，也不支持多个 `docId` 交错复用（multiplexing）。

## 4. 记录字段定义

### 4.1 `header`

| 字段 | 类型 | 必填 | 约束与语义 |
| --- | --- | --- | --- |
| `type` | string | 是 | 固定 `"header"` |
| `schema` | string | 是 | 固定 `"gomolview.trajectory/v1"`；解析器遇到其他值必须拒绝 |
| `docId` | string | 是 | 非空 document 标识（如 UUID、任务 ID）；同一 document 内不变，新 document 应使用新 `docId` |
| `title` | string | 否 | 人类可读标题 |
| `source` | object | 是 | 来源信息，见下 |
| `units` | object | 是 | 显式单位声明，见下；数值解释以它为准 |
| `atomCount` | int | 是 | 原子数 `N`，`N >= 1`，且不超过解析器 `MaxAtoms` |
| `atoms` | array | 是 | 长度恰为 `N` 的原子描述数组，定义跨帧不变的原子顺序与身份，见下 |
| `charge` | int | 否 | 分子总电荷（单位 `e`） |
| `unpairedElectrons` | int | 否 | 未配对电子数（>= 0），等价于自旋多重度的 `S = (multiplicity-1)` |

`source` 字段：

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `program` | string | 是 | 来源程序名，如 `"oxtb"`、`"xtb"`、`"orca"`（由宿主填写） |
| `version` | string | 是 | 来源程序版本字符串，如 `"0.6.0"` |
| `engineVersion` | string | 否 | 底层引擎版本，如 `"6.8.0"` |
| `method` | string | 否 | 方法/级别标签，如 `"GFN2-xTB"`（仅作元数据展示，不驱动解析） |
| `command` | string | 否 | 产生数据的命令行摘要（脱敏后） |

`units` 字段（v1 显式声明单位字符串；解析器必须核对，不支持的值一律报错，不得静默按其他单位解释）：

| 键 | 必填 | v1 唯一允许值 | 含义 |
| --- | --- | --- | --- |
| `length` | 是 | `"angstrom"` | 坐标长度单位 Å（埃） |
| `energy` | 是 | `"hartree"` | 能量单位 Hartree（Eh） |
| `frequency` | 是 | `"cm^-1"` | 振动频率单位波数 cm^-1 |
| `gradient` | 否 | `"hartree/bohr"` | `gradientNorm` 与 `maxGradient` 单位（Eh/bohr）；缺省同此值 |
| `irIntensity` | 否 | `"km/mol"` | `irIntensity` 单位 km/mol；缺省同此值 |
| `ramanActivity` | 否 | `"angstrom^4/amu"` | `ramanActivity` 单位 Å⁴/amu（Å⁴·amu⁻¹）；缺省同此值 |

补充：`reducedMass` 的单位在 v1 中固定为原子质量单位 **amu**（不写进 `units`）。

`atoms[i]` 元素对象：

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `id` | uint32 | 是 | 稳定原子 ID，`0 <= id <= 4294967295`，在 `atoms` 内唯一；跨帧身份锚点 |
| `element` | string | 是 | 化学元素符号（如 `"O"`、`"H"`），须能被元素符号解析器识别为已知元素 |
| `label` | string | 否 | 显示/自定义标签（如 `"H1"`）；缺省时默认等于 `element` |

### 4.2 `frame`

| 字段 | 类型 | 必填 | 约束与语义 |
| --- | --- | --- | --- |
| `type` | string | 是 | 固定 `"frame"` |
| `index` | int | 是 | 流内帧序号，从 0 连续递增；解析器维护 `expectedIndex` 并强制相等 |
| `positions` | array | 是 | 长度为 `N`（`atomCount`）的数组，每项为 `[x, y, z]` 三个有限浮点数；顺序严格对应 `header.atoms` |
| `energy` | float | 否 | 该帧总能量，单位 `units.energy`（v1 为 Hartree） |
| `converged` | bool | 否 | 优化收敛标志：源优化器是否在此几何下报告收敛；缺省视为 `false`。仅对优化轨迹有收敛语义，普通轨迹快照无特殊含义 |
| `step` | int | 否 | 源程序的优化步/循环计数（如 `0` 表示初始结构、`1..k` 表示第 1..k 步），`>= 0`。与流内连续 `index` 解耦：某些源会省略中间步，因此显示步数用 `step`，流顺序与数组下标用 `index` |
| `gradientNorm` | float | 否 | 有限数，`>= 0`，单位 `hartree/bohr`（源程序报告的梯度范数/ RMS 或范数列，定义以源为准；不与 `maxGradient` 混用） |
| `maxGradient` | float | 否 | 有限数，`>= 0`，单位 `hartree/bohr`（源优化器报告的最大梯度分量绝对值 / 最大梯度判据，如 oxtb landscape 表的 `gmax` 列；与 `gradientNorm` 独立，可只提供其一或都不提供） |

**原子身份不变量**：所有 `frame` 共享 `header.atoms` 的 `N`、顺序、`id`、`element` 与 `label`。任何一帧都不得增减、重排或改换元素。原子的增删或顺序重排**必须开启新 document**（新文件/新流、新 `header` 与新 `docId`），协议不做也不允许解析器做隐式原子匹配（如最近邻匹配或按元素贪心配对）。

### 4.3 `vibrations`

| 字段 | 类型 | 必填 | 约束与语义 |
| --- | --- | --- | --- |
| `type` | string | 是 | 固定 `"vibrations"` |
| `frameIndex` | int | 是 | 参考平衡帧的 `frame.index`，`>= 0` 且必须指向本流中已经出现的某一帧（语义上应为简谐频率计算所在的平衡结构，通常 `converged=true` 的末帧） |
| `modes` | array | 是 | 振动模式数组，非空；长度 `M` 满足 `1 <= M <= 3N`（例如保留全部模式时为 `3N`，源程序投影掉平动转动后为 `3N-6` 或 `3N-5`） |

`modes[j]` 元素对象：

| 字段 | 类型 | 必填 | 约束与语义 |
| --- | --- | --- | --- |
| `index` | int | 是 | 稳定模式序号，`>= 1`；在 `modes` 内唯一，且数组按 `index` 严格升序排列（通常沿用源程序 1..3N 编号） |
| `frequency` | float | 是 | 频率（波数），单位 `cm^-1`，有限数。**虚频约定：负值表示虚频**，物理含义为大小为 `|frequency|` 的虚频（如 `-412.5` 表示 `412.5i cm^-1`）。近零数值噪声（如 `-5e-5 cm^-1`）可保留原值，消费端应按阈值或 `kind` 区分，不要当成物理虚频 |
| `kind` | string | 否 | `"vibration"`（默认）或 `"rigid"`（平动/转动等刚性近零模式，显式标记后便于 UI 默认隐藏或折叠） |
| `displacement` | array | 是 | **长度为 `N` 的数组，每项为 `[dx, dy, dz]` 三个有限浮点数**——即每 mode 恰有 `3N` 个位移标量；向量顺序与 `header.atoms` 一一对应 |
| `irIntensity` | float | 否 | 红外强度，有限数且 `>= 0`，单位 `units.irIntensity`（默认 `km/mol`） |
| `ramanActivity` | float | 否 | 拉曼散射活性（Raman activity，非散射截面），有限数且 `>= 0`，单位 `units.ramanActivity`（默认 `"angstrom^4/amu"`，即 Å⁴/amu）；缺省省略时 `HasRamanActivity=false`，显式 `0` 为合法强度零值 |
| `reducedMass` | float | 否 | 约化质量，有限数且 `> 0`，单位固定 amu |

**位移向量的物理含义（重要）**：
`displacement` 只是 **normal-mode 显示方向向量**，不是物理振幅、也不是平衡坐标（单位是**无量纲方向量**，虽然数值类比长度）。推荐生产方做确定性归一化（如最大分量绝对值归一化为 1），v1 不强制具体归一化系数。UI 预览时用 `positions[i] + s * displacement[i]` 渲染动画，`s` 是纯粹视觉缩放滑杆系数，**不代表真实原子振动位移（Å）或物理振幅**。校验时必须验证 `len(displacement) == atomCount`、每个三元组长度为 3、所有分量有限（合计恰为 `3N` 个有限数）。

### 4.4 `end`

| 字段 | 类型 | 必填 | 约束与语义 |
| --- | --- | --- | --- |
| `type` | string | 是 | 固定 `"end"` |
| `frameCount` | int | 是 | 实际发出的 `frame` 总数，必须等于 `K`（且 `>= 1`） |
| `complete` | bool | 是 | 生产方是否正常完整结束。`true` 表示数据与轨迹完整交付；`false` 表示提前中止/取消/部分写入（已发帧仍可作为部分预览） |
| `reason` | string | 否 | 结束原因短文本或标签，如 `"completed"`、`"cancelled"`、`"producer_error"` |

## 5. 流式语义、边界情况与错误处理

解析器应以**流式逐行**方式工作（读一行 -> 校验 -> 立即/增量交付状态快照），同时支持 `context.Context` 取消并丢弃过期结果（遵循 `AGENTS.md` 不变量）。已发布的结构/快照视为只读，不得原地修改已发布给 viewer 的切片。

| 场景 | v1 规定行为 |
| --- | --- |
| 正常 EOF 且完整 | 收到 `end` 且 `complete=true`、`frameCount` 与实际帧数一致、之后无非空白内容直到 EOF：文档状态为 **complete**。 |
| 收到 `end` 但 `complete=false` | 只要 `frameCount` 与实际已收帧数一致且 `end` 语法合法：不是语法错误，但文档状态为 **incomplete（生产者主动标记未完成）**。可将已收帧作为部分结果展示，必须显示不完整标记；不得当作完整收敛轨迹或完整计算结果上报。若 `frameCount` 不匹配则按协议错误处理。 |
| 截断尾记录（最后一行 JSON 不完整，如无闭合 `}`、半个字符串、半个数字） | 该残缺行**整体丢弃**，绝不部分解析或修补括号。若之前已成功解析 `k` 帧，这 `k` 帧可作为有效前缀预览（状态标记 **truncated / incomplete**），整体文档返回未完成/截断错误，**绝不能**报告为 `complete`。若残缺行出现在 `end` 之后，直接报协议错误。 |
| 干净 EOF 但缺 `end`（或只有部分帧，EOF 前最后完整行是 `frame`/`vibrations`） | 文档状态为 **incomplete（缺少终止记录）**。已完整解析的帧前缀可用于只读预览，但流本身判定为提前中断。 |
| 缺 `header`（首条非空记录不是 `header`，或缺 `schema`） | 立即拒绝，返回缺 header/格式错误；不得尝试用后续 `frame` 猜测原子列表。 |
| `header.schema` 未知/不支持 | 立即拒绝（如 `ErrUnsupportedSchema`），不做跨版本猜测降级。 |
| 未知 `type` 记录类型 | 默认返回协议错误（`ErrUnknownRecordType`）。不静默跳过未知记录类型，以免跳过未来版本中改变解释语义的记录。 |
| 重复帧 / 跳号帧 / 倒序帧 / 非整数 `index` | 硬协议错误（`ErrNonContiguousFrame`）。解析器立即停止，不重排已收帧、不补齐缺失帧。异步产生的乱序结果应由外部宿主在写入 JSONL 前排序好。 |
| 帧 `positions` 长度不等于 `atomCount`、内层不是 3 元组、坐标非有限 | 硬协议错误（该行不交付，流终止）。 |
| 原子增删或重排需求 | 不属于流内可表达事件；生产方必须关闭当前 document（写 `end`）并另起带新 `docId` 的新 document。消费端检测到元素不符也应拒绝。 |
| `vibrations` 规则违例 | 出现多个 `vibrations`、`frameIndex` 指向未发出的帧、`mode.index` 重复或乱序、`len(modes)` 不在 `1..3N`、或位移/频率/IR 强度/拉曼活性/约化质量校验失败：硬协议错误。 |
| `end` 之后还有非空白内容或第二个 `header` | 协议错误（单流单 document）。 |
| 非有限数（`NaN`/`Infinity` 字面量、`"NaN"` 字符串、`1e999` 溢出） | 拒绝该行，返回数值/协议错误。 |

**大小上限（由实现限制，解析器必须在分配内存前检查）**：建议 Go parser 提供类似 `chem.Limits` 的配置结构（零值取默认值，负值非法）：

| 限制项 | 建议默认值 | 检查时机 |
| --- | --- | --- |
| `MaxBytes`（整个流最大字节数） | 256 MiB（按场景配置） | 底层 reader 包装（如 `io.LimitedReader` 或 bounded reader）流式累计 |
| `MaxLineBytes`（单行最大字节数） | 16 MiB（且不超过剩余 `MaxBytes`） | 读行时检查；注意 Go `bufio.Scanner` 默认上限仅 64 KiB，必须显式配置或改用受控 `bufio.Reader` |
| `MaxAtoms` | 100,000 | 解析 `header` 时先校验 `atomCount` 与 `len(atoms)`，再分配 `O(N)` / `O(3N)` 切片 |
| `MaxFrames` | 100,000 | 每收到一个 `frame` 先递增计数并比较，超限即报错 |
| `MaxModes` | 不超过 `min(3*atomCount, 配置上限)`（Go 配置上限默认 1,000,000） | 解析 `vibrations` 时先检查 `len(modes)` 再分配 |

负的 `ParseOptions` 数值上限一律报错（`ErrInvalidOptions`）；零值取上表默认。上限超限可通过 `errors.Is(err, ErrLimitExceeded)` 判定。

## 6. 与 `chem` / `viewer` 模型的对应及 Selection 保持

- `header.atoms[i].id` 映射为 `chem.Atom.ID`（即 `chem.BaseCellAtomID`）；行下标 `i` 对应 `chem.Atom.SourceSite`（`SourceSiteID(i)`）。`element` 经元素符号解析为 `chem.Element`，`label` 用于显示（注意 `chem.ParseExtXYZ` 会把 `Atom.Label` 设为 `species` token，见第 7 节说明）。
- `positions[i]` 写入 `chem.Atom.Position`（`chem.Vec3`，单位已是 Å），`Cell` 为 `nil`（v1 不含周期晶胞），`Bonds` 由查看器按规则推断或由宿主另行提供（推断键 `BondSourceInferred` 不得冒充确定化学键）。
- **copy-on-write，绝不原地修改已发布的 `chem.Structure`**：`Structure` 及其切片一经发布即视为只读（渲染快照可能正被其他 goroutine 读取）。同一 document 内切换/播放帧时，调用 `Document.Structure(frameIndex)` 获得**新分配**的 `*chem.Structure`（新的 `Atoms` 切片与坐标，稳定的 `Atom.ID`、`SourceSite`（行下标）、`Element`、`Label` 和相同 `Epoch`），再调用 `Session.SetTrajectoryFrame(structure)`。
- `Session.SetTrajectoryFrame` 仅接受与当前 session **相同 `ModelEpoch`** 且原子数、顺序、`ID`、`Element`、`SourceSite`、晶格一致的帧；它编译新场景而不修改旧 `Structure`，保留 `Camera`、`Style`、`Selection`、`SceneParams`、`ModelEpoch` 以及当前振动位移 overlay，编译或身份校验失败时保持 session 完全不变。它**不会**触发 `SetStructure` 的 Selection 清空与 `ModelEpoch` 推进。
- 振动位移显示使用 `Session.SetVibrationVectors([]viewer.AtomDisplacement{...})` 设置箭头 overlay（`Vector` 为用于显示的 Å 偏移，原子性替换或传空清空，`SetStructure` 会清空）。若需要预览几何位移结构本身，可调用 `Document.DisplacedStructure(modeIndex, amplitude)`（`modeIndex` 为 `Vibrations.Modes` 的 0 起始切片下标；返回基于 `vibrations.frameIndex` 计算 `pos + amplitude*displacement` 的新 `Structure`）。`amplitude` 是视觉缩放系数，不代表物理振幅。
- 若必须跨 document 加载新原子集合，走 `Session.SetStructure`（重置 Selection、推进 `ModelEpoch` 以防过期异步结果误写，并清空振动位移 overlay）。新 document 不得复用旧 document 的 `ModelEpoch` 身份假设。若希望跨 document 恢复用户选择，由调用方显式按稳定 `Atom.ID` 映射后重新调用 `SetSelection`，协议本身不做自动迁移。

## 7. 与 multi-ExtXYZ 的相互转换

multi-ExtXYZ 是多个标准 ExtXYZ 帧的简单拼接，每帧结构为：

```text
<N>
<key=value 注释行>
<N 行 atom>
```

### 7.1 JSONL → multi-ExtXYZ（仅几何与帧元数据）

每帧按下表生成：

| JSONL 来源 | ExtXYZ 输出 |
| --- | --- |
| 原子数 `N` | 第 1 行整数 `N` |
| 固定属性 | 注释行首项 `Properties=species:S:1:pos:R:3:id:I:1` |
| `atoms[i].element` | 每行第 1 列 `species`（**必须用 `element` 元素符号**，不能用自定义 `label`，否则 `chem.ParseExtXYZ` 可能报 unknown species） |
| `positions[i]` | 每行第 2–4 列笛卡尔坐标（Å） |
| `atoms[i].id` | 每行第 5 列 `id`（非负 uint32，跨帧一致，`ParseExtXYZ` 将其映射到 `Atom.ID`） |
| `frame.energy`（若有） | 注释行 `energy=<value>` 并**同时写 `energy_unit="hartree"`** |
| `frame.index` | 注释行 `frame_index=<index>` |
| `frame.step`（若有） | 注释行 `step=<step>` |
| `frame.converged`（若有） | 注释行 `converged=T` 或 `converged=F`（兼容 `parseExtXYZBool`） |
| `frame.gradientNorm`（若有） | 注释行 `gradient_norm=<value>`（Eh/bohr） |
| `frame.maxGradient`（若有） | 注释行 `max_gradient=<value>`（Eh/bohr） |
| `header` 标识（可选） | 注释行 `doc_id="<docId>"` |

单位注意事项：ASE 等外部工具的 ExtXYZ `energy` 惯例常默认 **eV**，而本协议与示例使用 **Hartree**。显式写入 `energy_unit="hartree"` 可避免单位误读；不支持该键的外部工具只能把 `energy` 当作普通标签，转换说明中必须注明。`chem.ParseExtXYZ` 目前忽略 `energy` 等未识别元数据键，但严格校验注释语法并拒绝重复键，因此所有值须符合其引号/裸值语法（布尔写 `T`/`F`）。

关于周期信息：v1 无晶胞，注释行不写 `Lattice`，也不写非假 `pbc`（满足 `ParseExtXYZ` 对非周期结构的约束）。

关于振动信息——**普通 multi-ExtXYZ 无法表达振动模式**（频率、位移本征向量、IR 强度、Raman activity、约化质量均无标准位置）：

1. 普通 multi-ExtXYZ 导出对 `vibrations` 是**有损的**：只导出几何帧与标量元数据。
2. **禁止**把每个振动模式编码成额外帧混入 multi-ExtXYZ（那会污染轨迹帧计数与动画插值）。
3. 若源 JSONL 含 `vibrations`，导出器必须给出明确诊断/标志（如返回 `DroppedVibrations=true` 或警告事件），并在 `vibrations.frameIndex` 对应的注释行加上 `has_vibrations=T` 标记。完整模式数据须通过保留原 `.jsonl` 或伴随 sidecar 文件获取。消费方看到 `has_vibrations=T` 时若只加载了 `.xyz`，可提示“该结构还有未包含在此文件中的振动数据”。

### 7.2 multi-ExtXYZ → JSONL

由于 `chem.ParseExtXYZ` 只解析**单帧**且拒绝尾随非空内容，解析 multi-ExtXYZ 时需先按 `N + 2` 行切分每一帧，再逐帧调用 `ParseExtXYZ`（受 `ctx` 与 `Limits` 约束）。首帧的 `Atom.ID`、`Element` 顺序用于构造 `header.atoms`，`docId` 由调用方生成（或取注释中的 `doc_id`），每帧包装为 `frame` 并补齐连续 `index`，结尾写 `end{complete:true}`。若注释中存在 `energy` 但无 `energy_unit="hartree"`，解析器不能默认其单位就是 Hartree（应仅在确认单位后填入 `energy`，否则省略该可选字段并给诊断）。multi-ExtXYZ 不携带可恢复的 `vibrations`。

## 8. 短而完整的示例

下面是一个可直接按本规范解析的完整流（`N=2`，2 帧，1 个附加振动模式，第 2 帧为平衡参考帧）。文件中恰好为以下 5 行，每行一个完整 JSON 对象：

```jsonl
{"type":"header","schema":"gomolview.trajectory/v1","docId":"demo-co-001","title":"CO demo","source":{"program":"xtb","version":"6.8.0"},"units":{"length":"angstrom","energy":"hartree","frequency":"cm^-1"},"atomCount":2,"atoms":[{"id":0,"element":"C","label":"C1"},{"id":1,"element":"O","label":"O1"}]}
{"type":"frame","index":0,"step":0,"energy":-15.1234,"converged":false,"positions":[[0.0,0.0,0.0],[1.18,0.0,0.0]]}
{"type":"frame","index":1,"step":1,"energy":-15.2345,"converged":true,"positions":[[0.0,0.0,0.0],[1.13,0.0,0.0]]}
{"type":"vibrations","frameIndex":1,"modes":[{"index":1,"frequency":2185.3,"kind":"vibration","displacement":[[0.0,0.0,0.0],[-1.0,0.0,0.0]],"irIntensity":48.2,"ramanActivity":36.5,"reducedMass":6.8584}]}
{"type":"end","frameCount":2,"complete":true}
```

虚频写法示例（片段，非独立流）：`{"index":3,"frequency":-412.5,"displacement":[[0.0,0.2,0.0],[0.0,-0.8,0.0],[-0.1,0.4,0.0]]}` 表示频率为 `412.5i cm^-1` 的虚频模式（要求该 document `atomCount=3`）。

## 9. v1 明确不覆盖的内容

为避免误用，v1 **明确不包含**以下能力：

- **不是官方统一化学 JSONL schema**：不承诺与第三方工具自动互通；跨工具交换仍需由宿主做适配转换。
- **周期性与晶体学**：无 `Lattice`、`pbc`、空间群/对称操作、分数坐标、超胞展开或 `CellOffset` 周期实例映射（周期晶体请走本地 CIF/ExtXYZ 加载或未来版本扩展）。
- **键拓扑与键级**：不含 `Bonds`、键级或文件提供/推断来源标记；查看器侧的键推断规则与 `BondSource` 区分由 viewer 负责。原子间距离变化（包括断键/成键几何变化）只要原子数与顺序不变即可放在同一 document 中。
- **原子增减、重排或身份变更**：同 document 内禁止；跨 document 也不做自动原子身份匹配。
- **MD 专用量与任意逐帧属性**：不含速度（velocities）、时间步（time/fs）、动能/温度专用字段（时间步长、温度等可在宿主侧记录，但不属于 v1 强类型字段），也不含任意嵌套 `properties` map（保持强类型、字段可枚举）。
- **非平衡帧振动 / 多组振动**：每个 document 至多一个 `vibrations`，且挂在一个参考帧上；不支持每帧各挂一组频率或任意轨迹帧的非简谐光谱。
- **拉曼退偏比、拉曼散射截面、极化率导数原始张量、本征矢复相位/对称投影标签**：未列入 `modes` 字段（`irIntensity`、`ramanActivity`、`reducedMass` 之外的振动光谱量需要时由后续版本扩展；拉曼活性与红外强度一样由外部 QC 计算后经本协议传入，查看器内部不计算 Hessian、偶极导数或极化率导数）。
- **多 document 串联、多 `docId` 复用、乱序/并行帧、随机访问索引表**：协议是严格向前的单文档流。
- **QC 日志解析规则**：xtb/oxtb 输出的正则/表格解析属于外部宿主（chem_pi 等）职责，GoMolView 只消费归一化后的本格式。
- **Agent 控制面协议**：SessionID/RequestID、ExpectedRev/ModelEpoch 条件写、相机/选择/样式命令、PNG 导出授权目录等属于 Agent 控制 RPC 层（参见 `docs/reference/GoMolView_Development_Plan.md` Phase 5），不在本数据交换格式内。

## 10. Go parser 实现要点（供后续开发参考）

- 逐行读取时先用轻量 envelope ``struct { Type string `json:"type"` }`` 解码判断记录类型，再按当前状态机分发到对应 struct 解码；状态机显式跟踪阶段（`wantHeader` / `inFrames` / `afterVibrations` / `afterEnd`）与 `expectedIndex`。
- 使用 `json.Decoder` 并限制单行 reader；**当前 Go parser 默认严格模式**调用 `DisallowUnknownFields()` 拒绝未知字段，并在所有模式下先拒绝重复键；显式 `AllowUnknownFields: true` 才忽略未知字段。未知 `type` 与 `schema` 始终拒绝。
- 当前根包 `trajectory` 已实现 `Parse(ctx, r, opts)`、`(*Document).Structure(frameIndex)`、`(*Document).DisplacedStructure(modeIndex, amplitude)` 与 `WriteExtXYZ(ctx, w, doc)`。合法 `end{complete:false}` 返回 `doc.Complete=false` 且 `err=nil`；干净 EOF 缺 `end` 返回可用帧前缀与 `ErrMissingEnd`；最后一行 JSON 截断时整体丢弃该行并返回帧前缀与 `ErrTruncated`。以上情况 `doc.Complete` 均为 `false`，`WriteExtXYZ` 在有振动时设置 `ExportReport.DroppedVibrations=true` 并在参考帧写 `has_vibrations=T`。本解析器不解析 oxtb/xtb 原始日志。
- 每个数值字段解码后检查 `math.IsNaN` / `math.IsInf`；`int` / `uint32` 字段直接依赖 Go 解码器拒绝浮点小数与字符串。
- 错误类型建议导出哨兵错误（`ErrMissingHeader`、`ErrUnsupportedSchema`、`ErrUnknownRecordType`、`ErrNonContiguousFrame`、`ErrInvalidShape`、`ErrNonFiniteNumber`、`ErrMissingEnd`、`ErrTruncated`、`ErrLimitExceeded` 等）以便用 `errors.Is` 判定稳定错误类别，并携带行号上下文。
- 遵循仓库要求：解析过程 honor `context.Context` 取消；交付给 `viewer` 的 `chem.Structure` 切片视为不可变；不引入第三方 JSONL 依赖（标准库 `encoding/json` + `bufio` 足够）。

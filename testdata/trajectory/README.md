# Water optimization and harmonic frequency sample (`gomolview.trajectory/v1`)

本目录提供一份小型真实量子化学（半经验 GFN2-xTB）测试数据，用于后续 JSONL 流式 parser、帧切换 Selection 保持以及振动模式展示的回归测试。所有数值来自本机实际运行 `oxtb` 的输出，未手工编造结构或频率。

生成日期：2026-12-28（本机环境日期）。

## 文件清单

| 文件 | 说明 | 大小量级 |
| --- | --- | --- |
| `water_optimization.jsonl` | `gomolview.trajectory/v1` 完整流：1 个 `header` + 6 个连续 `frame` + 1 个 `vibrations`（9 个模式，挂在末帧，含 IR 与 Raman activity）+ 1 个 `end` | ~5 KiB |
| `water_optimization.xyz` | 同一轨迹导出的 6 帧 multi-ExtXYZ（`N + 2` 行一帧）；含能量等注释元数据，**不含**振动位移/频率（有损几何导出） | ~2 KiB |
| `README.md` | 本说明（来源、命令、字段约定、校验摘要） | - |

原始 QC 日志、`hessian`、`xtbout.json`、转换脚本与中间产物均保留在生成时的 `/tmp` 独立目录（几何优化与原始 Hessian 在 `/tmp/oxtb_water_final`，Raman 运行目录为 `/tmp/oxtb_water_raman_060`，Raman 专用 tblite 构建在 `/tmp/o-xtb060-tblite-build`，源码解包在 `/tmp/oxtb060-src`），**未提交到仓库**。仓库内不新增也不耦合任何 xtb/oxtb 日志解析器；按协议边界，日志解析属于外部 QC 宿主职责。

## 程序版本与运行环境

- 可执行文件：`/home/owenchan/.local/bin/oxtb`
- 版本横幅：`OxTB version 0.6.0`，底层 `xTB version 6.8.0`（`xtbout.json` 报告 `6.8.0 (9a7007300e579ffe80a473ec65d2e5c9a08b5c71)`），编译信息 `Compiled on 2026/12/23 from 9a70073`。
- 计算方法：`GFN2-xTB`（oxtb 默认 Hamiltonian），净电荷 `0`，单重态（`--uhf 0`），电子温度 `300.0 K`（默认）。
- 线程限制：环境变量 `OMP_NUM_THREADS=2`，命令行显式传 `-P 2`（最大数值 Hessian 位移步数小，水分子计算墙钟时间 < 0.2 s）。
- `--opt` 在 oxtb 0.6.0 中走 landscape L-BFGS 优化器（日志提示 `pass --method ancopt for the legacy ANCopt optimiser`），收敛阈值 `max gradient = 3.0e-4 Eh/bohr`。

## 初始结构与精确运行命令

初始输入为手工构造的粗糙但合理的水分子（键长约 0.97 Å，键角约 103.35°），文件 `water_in.xyz`：

```xyz
3
rough initial water geometry (O-H ~ 0.97 A, angle ~ 104 deg)
O   0.000000   0.000000   0.000000
H   0.970000   0.000000   0.000000
H  -0.224000   0.944000   0.000000
```

在独立目录 `/tmp/oxtb_water_final` 中依次执行（先优化、再对优化末结构做谐振频率）：

```sh
cd /tmp/oxtb_water_final
export OMP_NUM_THREADS=2

/home/owenchan/.local/bin/oxtb water_in.xyz --opt --chrg 0 --uhf 0 -P 2 > opt.out 2> opt.err
# 确认正常终止后，对优化输出 xtbopt.xyz 计算 Hessian 与频率：
/home/owenchan/.local/bin/oxtb xtbopt.xyz --hess --json -P 2 > hess.out 2> hess.err
```

为什么分两步而不是 `--ohess`：本机 oxtb 0.6.0 的 `--ohess`（landscape 套件）频率任务未计算偶极导数，输出的 IR 强度全为 0；先 `--opt` 再 `--hess` 可同时得到优化轨迹、非零 IR 强度、约化质量以及 `--json` 机器可读输出，且两条命令都正常退出。

正常终止与收敛证据：

- 两条命令退出码均为 `0`；`opt.err` 与 `hess.err` 内容均为 `normal termination of oxtb`（oxtb 将正常终止标记写入 stderr）。
- 优化生成 `.xtboptok` 标记文件；`opt.out` 含 `landscape: converged`、`converged:      T`、`steps:          5`、收敛判据 `(gmax,grms,dmax,drms):  T T T T`。
- `hess.out` 热力学设置块报告 `# imaginary freq.                       0`（0 个虚频）；`projected vibrational frequencies` 与 `Frequency Printout` 打印 `eigval : -0.00 -0.00 -0.00 0.00 0.00 0.00` 和 `1539.64 3642.60 3650.94`；日志末尾有 `* finished run on 2026/12/28 at ...` 正常结束计时块。
- 几何一致性：`--hess` 的输入 `xtbopt.xyz` 与优化轨迹 `xtb.trj` 最后一帧坐标逐原子一致（误差 < 1e-12 Å），`g98.out` 的 `Standard orientation` 坐标也与最终帧一致。`xtbout.json` 记录的产生 `hess` 结果的输入即 `xtbopt.xyz`。

### Raman activity 的实际运行、版本与单位证据

`ramanActivity` 来自对**同一个优化末几何 `xtbopt.xyz`**（与 JSONL 第 6 帧坐标逐原子一致）实际运行的 Hessian + Raman 计算，不来自任何估算或内部重算。协议层只消费该 QC 结果；查看器内部不计算 Hessian、偶极导数或极化率导数。

1. **预装 `~/.local/bin/oxtb` 的限制（实测失败记录）**：
   预装二进制 `/home/owenchan/.local/bin/oxtb` 虽然产品版本为 `OxTB 0.6.0 / xTB 6.8.0`，但编译配置 `WITH_TBLITE:BOOL=OFF`。在 `/tmp` 独立目录实测：
   - `OMP_NUM_THREADS=2 /home/owenchan/.local/bin/oxtb xtbopt.xyz --hess --raman --json -P 2`：退出码 `1`，报错 `prog_main: Raman activities are not implemented with this method`（目录 `/tmp/oxtb-raman-QI7x5L`）。
   - 加 `--ptb`（`--hess --raman --ptb`）：退出码 `1`，报错 `PTB not available without 'tblite'. Compiled without support for 'tblite' library.`。
   0.6.0 源码 `src/prog/main.F90` 的 Hessian 分支只有在 `set%mode_extrun == p_ext_ptb` 时才进入 GFN2-xTB Hessian + PTB 拉曼路径；`--ptb` 设置该模式但在 `WITH_TBLITE=OFF` 构建中于参数解析阶段被拒绝。因此必须显式同时传 `--raman` 与 `--ptb`，并使用带 tblite 的 oxtb 构建。

2. **同版本 0.6.0 源码的独立 tblite 构建（全部在 `/tmp`，不覆盖预装二进制）**：
   本机 git 工作树 `/home/owenchan/work_path/coding/fortran/o-xtb` 停在旧提交，故未使用；改用预装发布包对应的官方源码包 `/home/owenchan/oxtb-builds/0.6.0/oxtb-0.6.0-source.tar.gz` 解包到 `/tmp/oxtb060-src/o-xtb-0.6.0`（`OXTB_PRODUCT_VERSION "0.6.0"`，`project VERSION "6.8.0"`），编译：
   ```sh
   export PATH="/home/owenchan/programs/cmake/bin:$PATH"
   cmake -S /tmp/oxtb060-src/o-xtb-0.6.0 -B /tmp/o-xtb060-tblite-build \
     -DCMAKE_BUILD_TYPE=Release -DWITH_TBLITE=ON -DWITH_TESTS=OFF -DWITH_OpenMP=ON \
     -DCMAKE_INSTALL_PREFIX=/tmp/o-xtb060-tblite-install
   cmake --build /tmp/o-xtb060-tblite-build --target oxtb -j 6
   ```
   生成 `/tmp/o-xtb060-tblite-build/oxtb`，`--version` 横幅为 `OxTB version 0.6.0` / `xTB version 6.8.0`。因源码来自 release tarball（无 `.git`），其 `xtbout.json` 的 `xtb version` 字段写作 `"6.8.0 (unknown-commit)"`。

3. **精确 Raman 运行命令与正常终止证据**：
   ```sh
   mkdir -p /tmp/oxtb_water_raman_060
   cp /tmp/oxtb_water_final/xtbopt.xyz /tmp/oxtb_water_raman_060/
   cd /tmp/oxtb_water_raman_060
   OMP_NUM_THREADS=2 MKL_NUM_THREADS=2 \
     /tmp/o-xtb060-tblite-build/oxtb xtbopt.xyz --hess --raman --ptb --json -P 2 > hess.out 2> hess.err
   ```
   - 退出码 `0`；`hess.err` 含 `normal termination of oxtb`（另有一行 gfortran 运行时浮点标志汇总 `Note: The following floating-point exceptions are signalling: IEEE_DIVIDE_BY_ZERO IEEE_DENORMAL`，非错误终止）；`hess.out` 末尾有正常 wall-time/cpu-time 汇总块。
   - `xtbout.json` 的 `program call` 为 `/tmp/o-xtb060-tblite-build/oxtb xtbopt.xyz --hess --raman --ptb --json -P 2`，`method` 为 `"GFN2-xTB"`。

4. **Raman 字段、单位与三个输出文件交叉核对（不猜字段）**：
   - `xtbout.json` 键名为 `"Raman activities / A^4/amu"`，长度 9 的数组为：模式 1–6 全为 `0.0`（源码 `write_json_intensities` 将 `|nu| < 1e-2 cm^-1` 的刚性模式清零），模式 7–9 全精度值为 **`3.16224008`、`36.68887077`、`13.96112734`**。
   - `vibspectrum` 表头列为 `Raman activity`，单位行明确标注 **`(Å⁴*amu⁻¹)`**，模式 7–9 打印 `3.16224`、`36.68887`、`13.96113`（5 位小数打印，与 JSON 全精度一致）。注意同表相邻列 `Raman scatt. cross-section` 单位是 `(Å²*sr⁻¹)`（模式 7–9 约 `0.12305E-14`、`0.36578E-14`、`0.13858E-14`），那是拉曼散射截面，**不是**本协议 `ramanActivity` 表示的拉曼活性，二者不可混用。
   - `g98.out` 中 `Raman Activ --` 对全部模式打印 `0.0000`：这是 oxtb 的 `g98fake` 函数在 `src/wrmodef.f90`（第 264 行）硬编码写入 `zero` 占位（`' Raman Activ --',(zero,j=ka,kb)`），并非真实计算结果，**不能**从 `g98.out` 读取 Raman activity。`g98.out` 的 `Frequencies`、`Red. masses` 与 `Atom AN` 简正坐标仍可用于模式对应核对。
   - 由上述输出确定 v1 唯一允许单位字符串为 `"angstrom^4/amu"`（对应 Å⁴/amu；与协议既有 `angstrom`、`cm^-1` 的 ASCII 单位写法一致），`units.ramanActivity` 缺省时同此值。

5. **为何保留原 IR 与频率、只并入 `ramanActivity`**：
   - 在 0.6.0 的 PTB 拉曼路径下，`src/hessian.F90` 用 GFN2-xTB 计算 Hessian（日志 `Hessian matrix computed using GFN2-xTB.`），但**振动强度改用 PTB 计算**（日志 `Calculating vibrational intensities using PTB ...`），因此该次运行的 IR 强度变为 `416.61842495`、`90.55624967`、`259.08128476` km/mol，与原先原生 GFN2 偶极导数 IR 不同。
   - 按“IR 沿用已有原生 GFN2 数据，Raman 使用真实新数据”的原则，JSONL 中 `frequency`、`displacement`、`reducedMass`、`irIntensity` 均保持原生 `--hess` 结果不变，仅按 `mode.index = 7/8/9` 一一对应并入上述 `xtbout.json` 的 `ramanActivity`（刚性模式 1–6 同样按 `xtbout.json` 写入显式 `0.0`）。
   - 模式一一对应有严格证据：Raman 运行的 7–9 号频率为 `1539.63917812`、`3642.60455565`、`3650.93892743 cm^-1`，与原原生 Hessian 频率 `1539.63917987`、`3642.60456397`、`3650.93892813` 偏差均 `< 8e-6 cm^-1`；约化质量打印值均为 `1.0851 / 1.0434 / 1.0844`；两次 `g98.out` 的 `Atom AN` 简正坐标在打印精度下完全相同（模式 8 为对称伸缩、模式 9 为非对称伸缩，顺序未交换）。

## JSONL 字段约定与来源映射

遵循 `docs/jsonl-interface.md`（`schema = "gomolview.trajectory/v1"`）：

- `header`：
  - `docId = "oxtb-water-opt-freq-20261228"`，`source.program = "oxtb"`，`source.version = "0.6.0"`，`source.engineVersion = "6.8.0"`，`source.method = "GFN2-xTB (geometry, frequencies, IR); PTB (Raman)"`，明确区分原生 IR 与 PTB Raman 的强度来源。
  - `units`：`length = "angstrom"`（Å），`energy = "hartree"`（Eh），`frequency = "cm^-1"`，`gradient = "hartree/bohr"`，`irIntensity = "km/mol"`，`ramanActivity = "angstrom^4/amu"`（Å⁴/amu）；`reducedMass` 按规范固定为 amu。
  - `atomCount = 3`，原子顺序固定为 `O, H, H`：`id` 分别为 `0, 1, 2`，`element` 分别为 `"O", "H", "H"`，`label` 分别为 `"O", "H1", "H2"`（演示 `label` 与元素符号 `element` 可不同）。`charge = 0`，`unpairedElectrons = 0`。
- `frame`（共 6 帧，`index` 为 0..5，`step` 为 0..5）：
  - 坐标直接取自 `--opt` 写出的 `xtb.trj`（该文件含初始结构 + 5 个优化步共 6 帧，其自带注释标签 `iter: 1..6`）。
  - `index = 0`（`step = 0`）为初始结构：`energy = -5.070089618521 Eh` 取自 `opt.out` 初始单点 `SUMMARY` 的 `total energy`；该帧省略 `gradientNorm` 与 `maxGradient`（初始 SUMMARY 的梯度定义与优化迭代表不同，避免混用或伪造首帧 `maxGradient`）。
  - `index = 1..5`（`step = 1..5`）分别为第 1..5 优化步后的几何：坐标对应 `xtb.trj` 的第 2..6 帧，`energy` 与 `gradientNorm` 分别取自 `opt.out` `convergence history` 表 `iter = 1..5` 行的 `energy` 和 `gnorm`（Eh/bohr）；`maxGradient` 取自 `opt.out` 优化迭代表（表头含 `gmax/(Eh/bohr)`）的 `gmax` 列，依次为 `4.394769e-3`、`3.171913e-3`、`2.421719e-3`、`1.335327e-4`、`6.382351e-5` Eh/bohr，与 `gradientNorm` 定义不同、分别保留。末帧 `energy` 与 `xtbopt.xyz` 注释行 `energy: -5.070544445714` 完全一致。
  - `converged`：前 5 帧为 `false`，第 6 帧（`index = 5`）为 `true`（源报告收敛）。
- `vibrations`：
  - `frameIndex = 5`，挂在最终收敛平衡帧上，频率计算参考几何与该帧 `positions` 完全一致。
  - 保留源输出的全部 `3N = 9` 个模式（`index` 为 1..9，严格升序）：
    - `index = 1..6` 标记 `"kind": "rigid"`（平动/转动刚性模式）。其 `frequency` 直接保留 `xtbout.json` 的原始近零数值（`|nu| < 1e-4 cm^-1`，如 `-5.243e-5`，属数值 Hessian 在零附近的舍入噪声，**不应当作物理虚频**，故用 `kind` 显式区分）。
    - `index = 7..9` 标记 `"kind": "vibration"`（3 个分子内部简正振动），预期非线性三原子分子 3 个高频振动全部为正，无物理虚频。
  - 每个 mode 含：`index`、`frequency`、`kind`、`displacement`（3 个三维向量，合计 3N=9 个分量）、`reducedMass`、`irIntensity`、`ramanActivity`。原生的 `irIntensity`、`reducedMass` 与 9 个 `frequency` 直接取自原始 `--hess --json` 生成的 `xtbout.json`（精度高于 `vibspectrum` 文本表）；`ramanActivity` 取自上方 Raman 专用运行 `xtbout.json` 的 `"Raman activities / A^4/amu"`（刚性模式为 `0.0`，内部 3 模式为 `3.16224008`、`36.68887077`、`13.96112734`）。模式 7–9 的原生频率、IR 强度、约化质量与原生 `--hess` 的 `vibspectrum` 及 `g98.out` 交叉核对一致；模式 1–6 的 IR 强度在 `xtbout.json` 与 `vibspectrum` 中均为 `0.0`（`hess.out` 文本末尾汇总段对前 6 个模式列出了未清零的偶极导数原始数值，本数据采用 JSON 与 `vibspectrum` 一致的 `0.0`）。
  - `displacement` 推导与显示约定：`oxtb` 的 JSON 不含全精度位移向量，`g98.out` 的普通模式列只给两位小数且打印的是质量加权简正坐标。因此转换脚本在 `/tmp` 中读取 oxtb 写出的数值 `hessian`（`hess.out` 说明其为 non-mass-weighted, projected Hessian，单位 Eh/bohr²），用标准同位素质量（O = 15.99491461957 u，H = 1.00782503223 u）构造质量加权 Hessian，在末帧几何上再用脚本显式的 Eckart 投影矩阵投去残余平动/转动分量并对角化得到特征向量 `L`，再换算为笛卡尔方向向量 `d = L / sqrt(m)`；每个模式各自按最大分量绝对值归一化为 1，并固定最大分量符号为正（消除本征向量整体正负号任意性）。所得向量顺序与 `header.atoms` 一致。
  - 位移仅作 normal-mode 显示方向向量（无量纲）：UI 动画以 `pos + s * disp` 显示时，`s` 只是视觉缩放系数，**不是物理振幅**。刚性模式的 6 个 `displacement` 共同张成刚体平动/转动子空间（在简并零本征值下基向量可任意旋转组合）。
- `end`：`{"type":"end","frameCount":6,"complete":true}`。

### 位移向量交叉核对

- 从投影 Hessian 解出的质量加权特征向量 `L` 与 `g98.out` 中三位内部模式的两位小数向量最大偏差为 `0.00495`（在 `±0.005` 舍入范围内），确认特征向量方向与 oxtb 输出一致。
- 笛卡尔位移 `d = L / sqrt(m)` 用公式 `mu_k = 1 / sum(d^2)` 反算的 3 个内部模式约化质量与 `xtbout.json` 相差不超过 `0.00012 amu`（`1.08498 / 1.04326 / 1.08430` vs `1.08509 / 1.04338 / 1.08441`），验证了质量加权到笛卡尔换算与 `sqrt(amu)` 标度正确。

## multi-ExtXYZ 字段约定（`water_optimization.xyz`）

由同一组 6 个 `frame` 导出，每帧为 `N + 2` 行：

- 第 1 行：`3`。
- 末帧第 2 行注释行原文：
  `Properties=species:S:1:pos:R:3:id:I:1 energy=-5.070544445714 energy_unit="hartree" frame_index=5 step=5 converged=T gradient_norm=9.555944000e-05 max_gradient=6.382351e-05 has_vibrations=T`
- 原子行格式：`element x y z id` 对应的列顺序为 `species`（元素符号 `O`/`H`）+ 3 个坐标 + `id`（0/1/2）。`Properties` 声明 `species:S:1:pos:R:3:id:I:1`。
- `index = 1..5` 注释行额外含 `max_gradient=<value>`（Eh/bohr），第 0 帧省略 `gradient_norm` 与 `max_gradient`。
- 能量单位显式写为 `energy_unit="hartree"`（避免外部 ASE 风格读取器默认按 eV 解释 `energy`）。`chem.ParseExtXYZ` 本身忽略 `energy` 等未识别元数据键，但会解析 `species`、`pos` 与 `id`（`id` 进入 `Atom.ID`），且不设置晶胞（`Cell == nil`）。
- 振动未写入 `.xyz`（普通 multi-ExtXYZ 无法表达）：按规范在参考帧 `frame_index=5` 注释行标记 `has_vibrations=T`，导出属有损几何导出；完整振动数据以同目录 `.jsonl` 为准。

## 数值 sanity check 与一致性摘要

| 检查项 | 结果 |
| --- | --- |
| 初始 O–H 键长 / H–O–H 键角 | 0.970000 Å、0.970212 Å / 103.3487° |
| 末帧 O–H 键长 / H–O–H 键角 | 0.959283 Å、0.959191 Å / 107.2273°（接近四面体角，符合 GFN2-xTB 水分子平衡结构量级） |
| 初末总能量 | `-5.070089618521` → `-5.070544445714 Eh` |
| 优化能量降幅 | `0.000454827193 Eh ≈ 0.2854 kcal/mol`；6 帧能量单调下降（无反升） |
| 最大梯度收敛情况 | 最终 `maxGradient`（`max gradient` / `gmax`）= `6.382351e-5 Eh/bohr < 3.0e-4` 阈值，5 步收敛，0 虚频 |
| 6 个刚性模式频率 | 均 `|nu| <= 5.3e-5 cm^-1`，`kind="rigid"` |
| 3 个内部振动（index 7/8/9）频率 | `1539.639180`、`3642.604564`、`3650.938928 cm^-1`（弯曲、对称伸缩、非对称伸缩） |
| 内部振动约化质量（amu） | `1.08509420`、`1.04337980`、`1.08440955` |
| 内部振动 IR 强度（km/mol） | `133.242561`、`6.826576`、`16.445942`（原生 GFN2，均 >= 0） |
| 内部振动 Raman activity（Å⁴/amu，`angstrom^4/amu`） | `3.16224008`、`36.68887077`、`13.96112734`（来自 GFN2 Hessian + PTB 极化率导数实跑，`xtbout.json` 与 `vibspectrum` 一致） |

交付前执行的机器自检（全部通过）：

1. `water_optimization.jsonl` 恰好 9 行，每行均为可独立解析的合法 JSON 对象（UTF-8 无 BOM），无 `NaN`/`Infinity`，所有浮点数有限。
2. 记录顺序严格为 `header` → `frame`（`index = 0..5` 连续）→ `vibrations` → `end`；`end.frameCount == 6`、`end.complete == true`。
3. 每帧 `len(positions) == atomCount == 3` 且每个坐标为 3 元组；原子元素序列跨帧与 `header.atoms` 一致，ID 唯一。
4. `vibrations.frameIndex == 5`，与末帧参考几何一致；`modes` 共 9 个（满足 `1..3N`），`mode.index` 为 1..9 唯一升序；每个 `displacement` 恰含 `3N = 9` 个有限分量；`irIntensity >= 0`、`ramanActivity >= 0`（且 `units.ramanActivity == "angstrom^4/amu"`）、`reducedMass > 0`。
5. `water_optimization.xyz` 含 6 帧（30 行），用仓库真实 `chem.ParseExtXYZ` 逐帧解析全部成功，得到的 `Atom.ID` 序列与坐标和 JSONL 对应帧一致。

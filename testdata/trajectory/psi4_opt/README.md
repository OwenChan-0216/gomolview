# Psi4 真实几何优化样本（`psi4_opt_converged`）

本目录提供来自 **chem_pi 真实 Psi4 优化输出**的 `gomolview.trajectory/v1` JSONL 与 multi-ExtXYZ 样本，用于验证非 oxtb 软件链路（`psi4` → 宿主提取 → JSONL → `trajectory.Parse` / `chem.ParseExtXYZ` / CLI / TimelineControls）。所有元素、坐标、能量和优化步号均直接来自真实程序日志，`maxGradient` 由日志中对应帧的笛卡尔梯度分量按明确公式计算（见下），未手工编造或补插中间帧。

## 文件与哈希（SHA-256）

| 文件 | 说明 | SHA-256 |
| --- | --- | --- |
| `psi4_opt_converged.jsonl` | v1 JSONL：`header` + 4 个 `frame`（`index=0..3`）+ `end`（`frameCount=4, complete=true, reason="completed"`），共 6 行，1432 字节 | `69c3907d3b89644227cf7e1503affb1f3945901b288a95f98ad9f6ac99f24238` |
| `psi4_opt_converged.xyz` | 由 `trajectory.WriteExtXYZ` 从上述 JSONL 解析结果直接导出的 4 帧 multi-ExtXYZ（每帧 `N+2=5` 行，共 20 行），1118 字节 | `fb26dd6c4ec49e204223ea17859529fce4ad81ae98a68a1b7eb0c37666e5cd54` |

原始大日志与一次性提取脚本**未复制进仓库**（原始日志约 52 KB，保留在 chem_pi 原路径；提取脚本在转换机器的 `/tmp/psi4_jsonl_work/psi4_to_jsonl.py`）。按架构边界，GoMolView 仓库内不实现也不耦合 Psi4 原始日志解析器；该脚本是一次性宿主侧转换工具。

## 原始来源、程序版本与运行条件

- 来源仓库/路径（只读，未修改 chem_pi 任何代码、Session 或配置）：
  `/home/owenchan/work_path/coding/python/chem_pi/tests/fixtures/archive/psi4_opt_converged/psi4_opt_converged.out`
- 输入文件：`同目录/psi4_opt.in`，SHA-256 `839bda5eef2fb03bb8b5babd9bc254d5db0fdb9de07230e8e37da8e5d8b116bd`。
- 原始日志 SHA-256：`55acd5d60cf4262d2b92ea434251c47cc69ce8b47bec76b96e406ce7c06829fe`；同目录 `.exitcode` 为 `0`。
- 对应 chem_pi fixture manifest ID：`psi4_opt_converged`（`tests/fixtures/manifest.yaml`），生成 recipe：`scripts/gen_psi4.sh` 中 `psi4 psi4_opt.in psi4_opt_converged.out`；manifest 记录 `opt.converged: true`、终止横幅 `exiting successfully`、`raw_extracts` 优化能量 `-74.9659010658407`（容差 `1e-6`）。
- 程序版本横幅：`Psi4 1.3.2 release`（`source.program="psi4"`, `source.version="1.3.2"`）。优化器为日志内嵌 `OPTKING 2.0`。
- 计算级别：闭壳层 `RHF Reference`（输入 `optimize('scf')`），基组 `STO-3G`（`Name: STO-3G`），故 `source.method = "RHF/STO-3G"`；电荷 `0`、自旋多重度 `1`（`unpairedElectrons = 0`）。
- `source.command` 记录脱敏后的命令摘要 `"psi4 psi4_opt.in psi4_opt_converged.out"`（不含主机名、PID、用户路径）。

### 许可、隐私与分发约束

- 依据 chem_pi `tests/fixtures/LICENSE.md` 第 1 节：`psi4_*` 输出是开源程序 Psi4 在 chempi 自撰输入上的本地生成结果，chempi 作者对生成数值数据作 **CC0-1.0** 贡献（SPDX: `CC0-1.0`）；本样本提取自该 CC0 数据。Psi4 程序本体许可以及日志中原有的版权/引用声明不因此被重新许可（本样本未复制版权横幅或引文段落，仅提取数值与程序版本字符串）。
- 严格遵循分发约束：**未使用任何标记为专有/受限的 ORCA、Gaussian、VASP 输出或 POTCAR**。
- 隐私处理：原始日志含运行时间、PID、`Host: node001` 与机器名 `ThinkBook16` 等运行环境信息；JSONL/ExtXYZ 仅包含坐标、能量、标量梯度判据、元素与脱敏来源元数据，不包含上述主机名、PID、绝对路径或本机用户名。原样保留的 `command` 仅为输入/输出文件名。

## 轨迹结构、帧数与逐帧数值

Psi4 OptKing 以内部坐标步运行：每次外层迭代先用 SCF + `DirectJKGrad` 在给定几何上计算能量与梯度，再由 OptKing 打印 `Convergence Check` 并产生下一步几何。日志中共有 **4 次已评估的 SCF+梯度几何**（每次几何在 SCF 输出中重复打印两次，去重后恰为 4 个唯一几何），OptKing 步号 `step` 为 `1, 2, 3, 4`（源程序把初始结构的首次收敛检查计为 step 1，与 v1 流内连续 `index = 0..3` 解耦）。日志不含第 5 个未评估的建议几何作为独立能量帧，故**不伪造也不追加**第 5 帧：第 4 帧本身就是已评估且收敛的末帧。

- 帧数 `K = 4`；`end.frameCount = 4`，`end.complete = true`，`doc.Complete = true`。
- 末帧总能量（`@RHF Final Energy` 与日志末尾 `Final energy is`）：`-74.96590106584067` Eh（日志 `Final energy is` 打印值 `-74.9659010658407`）。
- 收敛信息：日志打印 `**** Optimization is complete! (in 4 steps) ****`、`OPTKING Finished Execution` 与 `*** Psi4 exiting successfully. Buy a developer a beer!`，退出码 `0`。因此前 3 帧 `converged=false`，末帧（`index=3, step=4`）`converged=true`。

| `index` | `step` | `energy` (Eh, `@RHF Final Energy`) | `converged` | `maxGradient` (Cartesian `max(abs(g))`, Eh/bohr) |
| --- | --- | --- | --- | --- |
| 0 | 1 | `-74.96302313852718` | `false` | `0.061427758406` |
| 1 | 2 | `-74.9657668442534` | `false` | `0.010316738933` |
| 2 | 3 | `-74.96587154443694` | `false` | `0.00329678784` |
| 3 | 4 | `-74.96590106584067` | `true` | `0.000357655091` |

## 字段提取与交叉校验规则

- `atoms`：元素与顺序直接取自每次 SCF 的 `==> Geometry <==` 表（`O, H, H`），稳定分配 `id = 0, 1, 2`；未自定义 `label`（默认等于元素符号）。所有帧共享同一原子身份、顺序与 `id`。
- `positions`：取自第 `i` 次 SCF 的 `Geometry (in Angstrom)` 表（12 位小数，Å），未使用 OptKing 未经 Psi4 质心对齐重印的 `Structure for next step` 中间坐标块（后者与下一帧 SCF 几何仅差一个刚体质心平移）。
- `energy`：取自对应 SCF 段的 `@RHF Final Energy:`（14 位小数，Eh），并与 OptKing `==> Optimization Summary <==` 的 `Total Energy` 列交叉核对（差 `< 1e-11` Eh，属打印位数差异）。
- `maxGradient`：从对应第 `i` 次 SCF 梯度计算打印的 `-Total Gradient:` 笛卡尔梯度块（每原子一行，共 3 行 × 3 个分量，日志明确为笛卡尔梯度，单位 Hartree/bohr）计算 `max(abs(all Cartesian components))`——对该块全部 `3N = 9` 个分量取绝对值的最大值：
  - 位置归属核对：第 `i` 个 `-Total Gradient:` 块严格位于第 `i` 个 `@RHF Final Energy` 之后、下一次 SCF 几何之前（`i = 0..3` 一一对应，不跨帧错位）；行首原子序号严格为 `1, 2, 3`，顺序对应 `O, H, H`。
  - 逐帧计算结果（括号内为完整 9 个分量的最大项位置，核对所有分量得出，非摘录猜测）：
    - frame 0：`max(|±0.061427758406|, |±0.023641338214|, |±0.030713879203|) = 0.061427758406` Eh/bohr（O 的 Z 分量最大）；
    - frame 1：`max(|0.010316738933|, |±0.000641514396|, |±0.005158369466|) = 0.010316738933` Eh/bohr（O 的 Z 分量最大）；
    - frame 2：`max(|0.000571957255|, |±0.003296787840|, |±0.000285978628|) = 0.00329678784` Eh/bohr（H 的 Y 分量绝对值 `0.003296787840` 最大，JSON 以最短往返浮点表示为 `0.00329678784`）；
    - frame 3：`max(|0.000357655091|, |±0.000029850051|, |±0.000178827545|) = 0.000357655091` Eh/bohr（O 的 Z 分量最大）。
  - 单位与 v1 `units.gradient = "hartree/bohr"` 完全一致（笛卡尔梯度分量，Eh/bohr），不存在内部坐标单位混合问题；**没有用梯度范数或 RMS Force 冒充 `maxGradient`**。
- `gradientNorm`：**省略**（不填），只填由全部笛卡尔分量确定的独立 `maxGradient`（符合 v1 “可只提供其一”约定）。OptKing 的 `RMS Force` 属内部坐标 RMS（`0.03228605, 0.00524258, 0.00301456, 0.00016981`），未写入任何导出字段。
- OptKing 内部坐标判据仅用于 `converged` 交叉验证：OptKing `Convergence Check` 与 `Optimization Summary` 报告的内部坐标 `MAX Force`（`0.03749825, 0.00811183, 0.00353045, 0.00022024`）仅作参考——末步 `0.00022024` 低于其 `3.00e-04` 收敛阈值而前 3 步均高于该阈值，与日志 `**** Optimization is complete! (in 4 steps) ****` 横幅一致，共同支持仅末帧 `converged=true`。这些内部坐标判据值**不写入** `maxGradient` 或其他导出字段。
- 几何一致性交叉核对：
  - OptKing `---Fragment 1 Geometry and Gradient---` 打印的 Bohr 坐标乘以 `0.529177210903 Å/bohr` 后，与各帧 SCF 埃坐标最大偏差 `3.48e-10 Å`（Bohr 打印 10 位小数的舍入量级），验证原子顺序未变、几何对应正确。
  - 末帧坐标与日志末尾 `Final optimized geometry`（12 位小数）逐分量最大偏差为 **`0.0 Å`**。
  - 由坐标算得的键长/键角与 OptKing 内部坐标打印一致：初始 O–H `0.957776 Å`、H–O–H `104.47984°`（OptKing `R(1,2)=1.809934 bohr / 0.957776 Å`，`B=104.479839°`）；末帧 O–H `0.989552 Å`、H–O–H `99.98046°`（OptKing `R=0.989552 Å`，`B=99.980457°`）。
  - 能量单调下降：初末能量差 `-0.0028779273 Eh ≈ -1.806 kcal/mol`。

### 单位一致性说明

本样本 `maxGradient` 直接来自 Psi4 SCF 梯度输出 `-Total Gradient:` 的笛卡尔分量，单位即 Hartree/bohr（Eh/bohr），与 v1 `units.gradient="hartree/bohr"` 一致，无数值换算、无单位标签错配。需注意区分的是：OptKing 自身的收敛判定（决定 `converged` 标志的优化器判据）在其内部键长/键角混合坐标 au 下进行，与导出的笛卡尔 `maxGradient` 是两个不同物理量，二者分别如实记录/交叉核对，不混用。

## multi-ExtXYZ 说明

`psi4_opt_converged.xyz` 由 `trajectory.WriteExtXYZ` 生成（与测试内重导出逐字节一致）：

- 注释行含 `Properties=species:S:1:pos:R:3:id:I:1`、`energy=<Eh>`、`energy_unit="hartree"`、`frame_index`、`step`、`converged=T/F`、`max_gradient=<value>` 与 `doc_id`。
- 本轨迹无振动模式（纯优化日志），故 `DroppedVibrations=false`、无 `has_vibrations=T` 标记。
- `energy_unit="hartree"` 供支持该键的读取器识别单位（ASE 等工具默认可能按 eV 解释 `energy`）；`chem.ParseExtXYZ` 忽略未识别的 `energy`/`max_gradient` 元数据键，但会校验注释语法并解析 `species`、`pos` 与 `id`。因 `chem.ParseExtXYZ` 只解析单帧并拒绝尾随非空内容，交叉验证需按每 `N+2` 行切分后逐帧调用。

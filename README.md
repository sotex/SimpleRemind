# 简单提醒（SimpleRemind）

一款 Windows 优先的桌面常驻托盘提醒工具：平时收在托盘里，到点按你选的方式提醒，其余时间不打扰。基于 [NSGo](https://github.com/nsgo-dev/nsgo) v0.7.0 + Go 1.27.5 构建，数据全部保存在单个 SQLite 文件，中文时间解析全离线。

## 功能

- **灵活的规则**：一次性定点、每天 / 每周几 / 每月几号、工作日、间隔（带锚点与月末钳制）、农历每年、cron、RRULE。cron / RRULE / ics 只在语义完全等价时转成结构化规则，不能无损时保留原式并说明原因。
- **多种输入方式**：可视化构建器、离线中文自然语言（如「工作日 9-18 点每半小时」「明天 14:00 开会」「每 2 天」「农历八月十五」）、cron / RRULE / ics 导入、JSON 导出导入，实时预览接下来几次触发。
- **多日历**：公历、中国法定节假日与调休（holiday-cn 内嵌 2024–2027）、农历、自定义日历；日历条件支持工作日 / 休息日 / 节假日 / 调休补班 / 周末 / 平日 / 农历某天 / 指定日期。
- **分级提醒渠道**：系统通知（带推迟与完成按钮）、应用内提示、桌面悬浮卡片、桌面小宠物（提醒时跑出、多帧动画、可拖拽、右上角 `X` 关闭本次）、置顶横幅 HUD、屏保式全屏接管（大字体、整屏、`Esc` 退出）。默认打扰上限 L2，可逐条提高；勿扰时段（默认 23:00–08:00，可跨零点）期间静默，结束后汇总错过的内容。
- **跨平台降级**：Windows 为 Tier 1，macOS Tier 2，Linux Tier 3；不可交付的窗口类渠道在触发时兜底为系统通知，避免静默丢提醒。
- **隐私与便携**：不依赖在线模型或账号，所有数据在一个 `simple-remind.db` 中，拷走即备份；开机自启默认关闭，需在设置中显式开启。

## 快速开始

环境要求：**Go 1.27.5+**（`go.mod` 已声明 `nsgo` 工具，无需全局安装）。

```bash
go run .                      # 开发运行
go test ./...                 # 全部测试
go tool nsgo check            # 目录与 vet 检查
```

## 构建与代码签名

```bash
# Windows PowerShell（推荐）
scripts\build.ps1                              # 测试 → vet → check → 构建 + 打包 + 自动签名
scripts\build.ps1 win -Fast -NoInstallers      # 快速构建 Windows 裸包
scripts\build.ps1 -Output dist\diag-win        # 指定输出目录

# Bash / Git Bash / macOS / Linux
./scripts/build.sh
./scripts/build.sh win mac linux --fast --no-installers
./scripts/build.sh --output dist/diag-win windows_x64
```

脚本会自动为 Windows 产物写入 Authenticode 签名（使用 NSGo 内置的纯 Go 签名器，不依赖 Windows SDK），签名证书按以下优先级解析：

| 优先级 | 来源 | 行为 |
|---|---|---|
| 1 | `-Certificate` / `SIGN_CERTIFICATE` / `certs/signing.pfx` | 正式签名，默认带 RFC 3161 时间戳；密码用 `SIGN_CERTIFICATE_PASSWORD` |
| 2 | `-SignCommand` / `SIGN_COMMAND` | 外部签名命令（云签名、硬件令牌等），`%1` 为待签文件路径 |
| 3 | 未配置证书 | 自动生成本地自签名证书 `certs/dev-selfsigned.pfx` 并签名 |

辅助参数：`-NoSign` 跳过签名，`-RequireSign` 要求必须有正式证书（CI 发布用），`-TimestampURL` 覆盖时间戳服务（设 `none` 关闭）。

> **注意**：自签名证书链不受 Windows 信任，不能消除 SmartScreen 首次运行警告；正式发布请放入 CA 颁发的 `.pfx`（EV 证书对信誉积累最有效）。`certs/`、`*.pfx`、`*.p12` 均已加入 `.gitignore`。macOS 产物需要在 Mac 上用 Xcode 的 `codesign` 构建签名。

产物位于 `dist/`：Windows `.exe` 与 `setup.exe`、Linux `.deb` / `.pkg.tar.gz` / AppImage、macOS `.app` / `.dmg`（需 Mac）。

## 数据与备份

品牌构建的数据文件位于 `%APPDATA%\cn.simpleremind.app\simple-remind.db`（开发运行 `go run .` 使用 `%APPDATA%\default\`）。数据库采用 `journal_mode=DELETE`，不产生 `-wal` / `-shm` 伴生文件，备份直接复制这一个文件即可；设置页也提供 JSON 导出导入。

## 项目结构

```
main.go                     入口（NSGo 固定构建模块根目录）
internal/
  domain/                   RuleSpec、规则引擎、cron/RRULE/ics、渠道与设置模型
  calendar/                 节假日、调休、农历与自定义日历注册表
  nlp/                      离线中文时间解析
  scheduler/                到期队列（与时钟解耦，错过的提醒仍交付）
  store/                    单文件 SQLite 与 JSON 导入导出
  platform/                 NSGo 适配薄层与平台降级
  app/                      状态、主窗口、编辑器、设置与渠道投递
scripts/                    构建、打包与自动签名脚本
tools/devsign/              本地开发自签名证书生成
docs/                       设计文档与各里程碑实现说明
```

## 文档

- [设计文档 v2.0](docs/设计文档.md) —— 当前唯一设计事实来源
- [交付总结](docs/交付总结.md) —— M1–M6 全景总结、决策记录与已知限制
- `docs/M1-实现说明.md` ~ `docs/M6-实现说明.md` —— 各里程碑实现细节

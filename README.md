<div align="center">

# Mimi

**基于 Mihomo 内核的轻量级GUI**

[![Go Version](https://img.shields.io/badge/Go-1.24.7-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Wails Version](https://img.shields.io/badge/Wails-v3-00D5FF?logo=wails&logoColor=white)](https://wails.io/)
[![License](https://img.shields.io/badge/license-AGPL--3.0-blue.svg)](LICENSE)
[![Platform](https://img.shields.io/badge/platform-Windows%20%7C%20macOS-lightgrey)](https://github.com/go-burn/mimi/releases)

[功能特性](#-功能特性) · [快速开始](#-快速开始) · [使用指南](#-使用指南) · [开发文档](#-开发文档)

</div>

---

## 📖 简介

Mimi 是一款轻量桌面应用,基于强大的 [Mihomo](https://github.com/MetaCubeX/mihomo) 内核,使用 [Wails v3](https://wails.io/) 框架构建,提供**原生系统托盘体验**与**极速启动**性能。

本项目仅用于本地网络管理与调试。

### ✨ 核心优势

| 特性 | 说明 |
|------|------|
| 🚀 **秒级启动** | 异步初始化架构,托盘图标即时显示 |
| 🎯 **系统集成** | 原生系统代理 + 自动启动 + TUN 模式 |
| 🔄 **智能更新** | GitHub 自动更新,无需手动下载 |
| 🎨 **跨平台** | Windows (amd64/arm64) & macOS (arm64) |
| 🛡️ **透明代理** | TUN 模式系统级流量拦截 |
| ⚙️ **灵活配置** | JavaScript 配置预处理 (config.js) |

---

## ✨ 功能特性

### 核心功能

- **Mihomo 内核集成**
  - 内置配置预处理器 (config.js 支持)
  - 代理组智能选择与延迟测试

- **历史流量分析**
  - 按域名、IP、目标 GeoIP 标签、节点、节点地区、代理链、规则类型和进程查看分钟流量排行
  - 提供筛选范围内的总量指标、时间趋势、路径构成和 Top 排行报表
  - 总览直接展示代理流量 Top 域名与节点地区消耗，并可跳转到完整排行
  - 历史统计区分 `PROXY`、`DIRECT` 和 `REJECT`，便于核对 Clash / Mihomo 规则效果
  - 根据代理流量、GeoIP、ASN 和命中规则生成 DIRECT 优化候选及精确域名规则
  - 分钟级聚合写入本地 SQLite，默认保留 30 天；过期数据每日清理并增量回收磁盘空间
  - 内置 Web 流量面板，无需额外部署前端或数据库

- **系统集成**
  - 系统代理一键开启/关闭
  - TUN 模式支持 (需管理员权限)
  - 开机自启动管理
  - 系统托盘常驻

- **配置管理**
  - 支持 JavaScript 配置预处理 (config.js)
  - 配置文件热重载
  - 配置验证与错误提示

### 平台特性

| 功能 | Windows | macOS |
|------|---------|-------|
| 系统代理 | ✅ | ✅ |
| TUN 模式 | ✅ | ✅ |
| 自动启动 | ✅ | ✅ |
| NSIS 安装包 | ✅ | - |
| .app 应用包 | - | ✅ |

---

## 🚀 快速开始

### 📥 下载安装

**[📦 前往 Releases 页面下载最新版本](https://github.com/go-burn/mimi/releases)**

根据您的操作系统选择对应的安装包:

**🪟 Windows**
- `mimi-vX.X.X-windows-amd64-installer.exe` - 安装程序 (推荐,适用于 Intel/AMD 处理器)
- `mimi-vX.X.X-windows-amd64.zip` - 便携版
- `mimi-vX.X.X-windows-arm64.zip` - 便携版

**🍎 macOS**
- `mimi-vX.X.X-darwin-arm64.app.tar.gz` - Apple Silicon (M1/M2/M3/M4)

**安装说明:**
- **Windows**: 下载 `.exe` 文件双击安装,或解压 `.zip` 文件直接运行
- **macOS**: 下载后解压,移动到"应用程序"文件夹,首次打开前运行 `xattr -cr /Applications/mimi.app`

---

## 📖 使用指南

### 快速配置

#### 1️⃣ 准备配置文件

在项目根目录找到 `config.js` 模板文件,修改订阅信息:

```javascript
// config.js
const subscriptions = {
};
```

#### 2️⃣ 应用配置

1. **启动应用** - 系统托盘将显示 Mimi 图标
2. **右键托盘图标** → `配置管理` → `修改覆写` → 粘贴修改后的 `config.js` 内容并保存
3. **右键托盘图标** → `配置管理` → `刷新配置` → 等待配置加载完成

macOS 上，Mimi 依次尝试用 Cursor、VS Code、Sublime Text、Winc、CotEditor、BBEdit、Zed、GoLand、IntelliJ IDEA 和 Atom 打开 `config.js`。如果都无法打开，则使用系统的文本编辑（TextEdit）。

![使用示例](img.png)

#### 3️⃣ 启用代理

**系统代理模式 (推荐新手)**:
- 右键托盘图标 → 勾选 `系统代理`
- 所有系统流量将通过代理

**TUN 模式 (需管理员权限)**:
- 右键托盘图标 → 勾选 `TUN 模式`
- 提供更强的流量拦截能力

#### 4️⃣ 切换全局模式和选择代理节点

- 打开托盘菜单（macOS 左击，Windows 右击），勾选 `全局模式` 后，下次打开菜单可在 `GLOBAL` 组里选择节点或策略组。取消勾选切回规则模式，可在各代理组里选择节点。
- 托盘开关即时生效。重新加载配置或重启时，Mihomo 按 `config.js` 中的 `mode` 启动相应模式。
- 在 macOS 和 Windows 上，执行 `更新订阅` 后，重新打开托盘菜单即可看到最新节点。

#### 5️⃣ 查看历史流量并优化 DIRECT 规则

1. 右键托盘图标，直接点击 `历史流量` 打开报表窗口
2. 优先查看 `DIRECT 审计`，验证后复制 `DOMAIN,域名,DIRECT` 规则到 `config.js`
3. 在流量排行中按域名、IP、节点、代理链、规则类型或进程核对流量去向

---

### 高级配置

<details>
<summary><b>⚙️ config.js 配置详解</b></summary>

config.js 是一个 JavaScript 预处理器,允许你动态生成 Mihomo 配置:

```javascript
// 自定义代理节点
const customProxies = [
];

// 自定义规则
const customRules = [
    "DOMAIN-SUFFIX,example.com,DIRECT",
    "IP-CIDR,192.168.0.0/16,DIRECT",
];

function main(params) {
    // 在这里自定义配置处理逻辑
    params.proxies.push(...customProxies);
    params.rules.unshift(...customRules);
    return params;
}
```

完整配置示例请参考项目根目录的 `config.js` 文件。

#### 可选的 HTTPS 域名故障转移

在 `main(params)` 返回前设置 `params.domainFallback`，保存后从 Mimi 托盘重新加载配置。删除这段设置并重新加载可恢复原有路由。

```js
params.domainFallback = [{
    domain: "api.example.com",
    targets: [
        { target: "192.0.2.10", proxy: "新加坡 01" },
        "edge.example.net",
        { target: "192.0.2.10", proxy: "香港 02" },
        "api.example.com",
        "192.0.2.10",
    ],
    path: "/v1/models",
    expectedStatus: 401,
    interval: 30,
    timeout: 5000,
    passiveCheck: {
        enabled: true,
        interval: 5,
        minBytes: 262144,
        maxRetransmitRate: 0.05,
        failThreshold: 3,
        cooldown: 120,
    },
}];
```

规则模式下，Mimi 在普通规则之前匹配指定域名的 TCP 443 新连接，按 `targets` 顺序选择可用线路。所有线路保留客户端的原始 TLS 握手，目标服务都应能为原域名提供有效证书。

- 字符串表示直连该域名或 IP。填写原域名时使用正常 DNS 解析。原来的纯字符串数组仍然可用。
- `{ target, proxy }` 表示经指定节点访问目标域名或 IP，健康检查也走同一节点。请将示例中的 `proxy` 替换为 Mimi 显示的完整节点名，包括订阅前缀和表情。支持静态节点和订阅节点，不能填写策略组名称。
- 节点缺失或重名时会跳过该线路。订阅刷新后按名称重新查找节点。需要直连兜底时，在数组末尾显式添加地址字符串。

Mimi 默认每 30 秒发起一次不带凭据的 HTTPS HEAD 检查，超时 5000 毫秒，默认检查 `/` 并期待 200。示例中的接口未登录时应返回 401。连续三次失败后跳过该线路，连续三次成功后恢复优先级。全部不可用时 Mihomo 会尝试第一条线路。已有连接不会迁移或自动重放。可在控制器查看 `fallback:api.example.com` 的 `now` 字段。

**被动监测**默认关闭，仅统计字符串指定的直连线路。代理节点可能复用底层连接，因此带 `proxy` 的线路仅使用主动检查。设置 `passiveCheck.enabled: true` 后，其余字段省略时采用示例中的默认值。直连线路分别汇总业务连接的 TCP 发送和重传字节增量，短连接关闭前也采样，主动探测不参与统计。不会额外上传测试数据。

- 每 `interval` 秒评估一次。发送量低于 `minBytes` 的窗口跳过，不增加也不清空计数。
- 连续 `failThreshold` 个有效窗口的重传字节占发送字节的比例超过 `maxRetransmitRate` 时，Mimi 记录告警并将该线路降级 `cooldown` 秒。有效窗口达标会清零连续异常次数。
- 冷却期间主动探测继续运行。冷却结束且主动检查正常时，该线路按原优先级重新参与新连接选路。

此指标只反映本机到线路入口的上行 TCP 重传，无法直接测出下行丢包或 CDN 回源质量。系统不提供计数时保留主动检测。删除 `passiveCheck` 或将 `enabled` 改为 `false` 后重新加载即可关闭。

#### 可选的 Codex 网关错误监测

小型 HEAD 请求可能持续正常，但实际的 Responses 请求在 CDN 回源时失败。此时可在单个 `domainFallback` 对象中添加 `codexCheck`。以下是四条线路的示例，`servers` 与 `targets` 一一对应。

```js
codexCheck: {
    enabled: true,
    baseURL: "https://api.example.com/v1",
    servers: ["ESA", "cloudflare", "openresty", ""],
    cooldown: 300,
},
```

- `baseURL` 填 Codex 当前提供商实际使用的 `base_url`，不含末尾的 `/responses`。通过本机转发时填专属于该域名的本机 HTTP 路由。路由变化后需要同步修改。不要包含密钥、查询参数或片段。
- `servers` 填能识别各条线路的 HTTP `Server` 响应头，忽略大小写。无法判别时填空字符串跳过该线路。Mimi 用最近一次成功业务拨号的线路和响应头联合判断，不能精确关联并发的每个请求。多条线路共用同一响应头时，旧连接的延迟响应仍有误判风险。
- 启用后每 2 秒只读查询 `~/.codex/logs_2.sqlite`，只匹配本轮使用该线路以来、最近 120 秒内的 `POST /responses`。出现两次 502、503、504 或 521–524 即冷却该线路，期间穿插的成功请求不清零。429、无响应头的断流和非匹配路由不计入。默认冷却 300 秒，允许 1～86400 秒。新连接继续按原优先级选择，旧连接不迁移。
- 不解密 TLS，不记录请求正文或路由。依赖 Codex 当前的日志文件、表结构和 DEBUG 响应头格式，日志缺失或格式变化可能导致不触发。原主动检查和 TCP 监测独立运行。默认关闭，移除 `codexCheck` 或设为 `enabled: false` 后重新加载即可停用。

#### 订阅请求头

Mimi 在执行 `config.js` 后，会为 HTTP 类型的 `proxy-providers` 补上 `User-Agent`，格式为 `mihomo/<内核版本>`，例如 `mihomo/1.19.35`。版本随内置 Mihomo 更新。若已设置订阅的 `header["User-Agent"]` 或全局 `global-ua`，Mimi 会保留你的设置。已有脚本若写死了版本号，删除对应的 `User-Agent` 即可使用默认值。

</details>

<details>
<summary><b>🔧 配置文件位置</b></summary>

应用配置文件存储位置:

**Windows**:
```
%APPDATA%/mimi/
├── mihomo/
│   ├── config.yaml      # Mihomo 主配置
│   ├── Country.mmdb     # GeoIP 数据库
│   └── cache.db         # 缓存
├── traffic.sqlite        # 分钟级历史流量统计
└── logs/
    └── mimi.log          # 应用日志
```

**macOS**:
```
~/.config/mimi/
├── mihomo/
│   ├── config.yaml
│   ├── Country.mmdb
│   └── cache.db
├── traffic.sqlite        # 分钟级历史流量统计
└── logs/
    └── mimi.log
```

</details>

---

## 👨‍💻 开发文档

### 启动流程

应用采用**两阶段启动**设计,确保快速响应:

```mermaid
graph TB
    A[应用启动] --> B[阶段一: 快速初始化]
    B --> B1[初始化应用目录]
    B --> B2[初始化日志系统]
    B --> B3[创建系统托盘]
    B3 --> C[用户可见托盘图标]

    B3 --> D[阶段二: 后台异步初始化]
    D --> D1[初始化 Mihomo 内核]
    D --> D2[处理 config.js]
    D --> D3[应用配置]
    D --> D4[启动流量统计与内置面板]
    D --> D5[启动代理监控]
    D --> D6[启动更新检查]
    D6 --> E[应用完全就绪]
```

### 开发规范

流量采集通过 `trafficmonitor.Source.Range` 同步逐条读取连接，每轮每个连接 ID 只访问一次。首次采样建立基线，之后按增量聚合。每分钟在一个 SQLite 事务中逐行写入已结束的分钟分组，提交成功后释放对应分组，写入失败则保留数据供下次采样重试。

下面的基准分别测量 1,000 个节点的托盘菜单数据准备、1,000 条连接的采集与持续采样，以及 1,000 个分组的创建与写库。菜单基准不启用重命名脚本，也不创建原生控件。采集基准使用相同的代理链和 GeoIP 标签，写库基准使用内存数据库。`B/op` 表示每次操作的 Go 内存分配量，进程常驻内存需单独测量。

```bash
go test . ./trafficmonitor -run '^$' -bench 'Benchmark(ProxyMenu|TrafficSource|Sample|NewBuckets|FlushBuckets)$' -benchmem
```

#### 更新图标

编辑 [build/appicon.svg](build/appicon.svg) 后，在项目根目录运行 `wails3 task common:render:icons`，用 librsvg 的 `rsvg-convert` 生成应用和托盘 PNG，再由 Wails 生成 ICNS 和 ICO。日常构建可直接使用已提交的 PNG。

macOS 菜单栏使用独立的单色模板，由系统着色。模板在 22 点画布内居中放置 19 点图标，保留原有点击区域。Windows 根据系统主题切换深浅两版，Linux 沿用彩色应用图标。

#### 代码风格

```bash
# 格式化代码
go fmt ./...

# 静态检查
go vet ./...

# 运行测试
go test ./...
```

#### 提交规范

遵循 [Conventional Commits](https://www.conventionalcommits.org/):

```
feat: 添加新功能
fix: 修复 Bug
docs: 文档更新
style: 代码格式调整
refactor: 重构
perf: 性能优化
test: 测试相关
chore: 构建/工具链相关
```

#### 分支策略

- `main`: 稳定分支,仅接受 PR 合并
- `feature/*`: 新功能开发
- `fix/*`: Bug 修复
- `docs/*`: 文档更新

---

## 🤝 贡献指南

我们欢迎并感谢任何形式的贡献! 无论是报告 Bug、提出新功能建议,还是提交代码改进。

### 如何贡献

#### 🐛 报告问题

发现 Bug? 请[创建 Issue](https://github.com/go-burn/mimi/issues/new) 并提供:

- **操作系统版本** (Windows 11 22H2, macOS 14.2 等)
- **应用版本** (在托盘菜单 "关于" 中查看)
- **复现步骤** (详细描述如何触发问题)
- **日志文件** (位于 `{AppData}/mimi/logs/app.log`)

#### 💡 功能建议

有好的想法? 欢迎在 [Discussions](https://github.com/go-burn/mimi/discussions) 中分享!

#### 🔧 提交代码

1. **Fork 本仓库**
2. **创建特性分支**
   ```bash
   git checkout -b feature/amazing-feature
   ```
3. **编写代码并测试**
   ```bash
   go fmt ./...
   go vet ./...
   go test ./...
   ```
4. **提交更改** (遵循 [Conventional Commits](https://www.conventionalcommits.org/))
   ```bash
   git commit -m "feat: add amazing feature"
   ```
5. **推送到分支**
   ```bash
   git push origin feature/amazing-feature
   ```
6. **创建 Pull Request**

### Pull Request 检查清单

- [ ] 代码通过 `go fmt` 和 `go vet` 检查
- [ ] 添加了必要的测试
- [ ] 更新了相关文档
- [ ] 提交信息遵循规范
- [ ] 确保跨平台兼容性 (Windows/macOS)

---

## 📄 许可证

本项目采用 **[GNU Affero General Public License v3.0 (AGPL-3.0)](LICENSE)** 开源协议。

```
GNU Affero General Public License v3.0

Copyright (C) 2025 Mimi Contributors

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.
```

### AGPL-3.0 主要条款

- ✅ **自由使用**: 可自由运行本软件
- ✅ **自由修改**: 可修改源代码以满足需求
- ✅ **自由分发**: 可分发原版或修改版
- ⚠️ **强制开源**: 分发修改版时必须提供源代码
- ⚠️ **网络使用条款**: 如果通过网络提供服务，也必须公开源代码
- ⚠️ **衍生作品**: 基于本项目的衍生作品必须使用相同协议

详细协议内容请查看 [LICENSE](LICENSE) 文件。

---

## ❓ 常见问题

<details>
<summary><b>Q: 为什么 macOS 提示"无法验证开发者"?</b></summary>

**A**: 这是 macOS 的安全机制。解决方法:

1. 打开 `系统偏好设置` → `安全性与隐私`
2. 在 "通用" 标签页中点击 "仍要打开"
3. 或使用命令行移除隔离标记:
   ```bash
   xattr -cr /Applications/mimi.app
   ```

</details>

<details>
<summary><b>Q: TUN 模式需要管理员权限吗?</b></summary>

**A**: 是的。TUN 模式需要创建虚拟网卡,需要管理员/root 权限:

- **Windows**: 应用会自动弹出 UAC 提权对话框
- **macOS**: 会弹出系统授权对话框,输入密码即可

</details>

<details>
<summary><b>Q: 如何查看应用日志?</b></summary>

**A**: 日志文件位置:

- **Windows**: `%APPDATA%\mimi\logs\app.log`
- **macOS**: `~/Library/Application Support/mimi/logs/app.log`

也可在命令行启动应用查看实时日志:
```bash
# macOS
/Applications/mimi.app/Contents/MacOS/mimi

# Windows
C:\Program Files\mimi\mimi.exe
```

</details>

<details>
<summary><b>Q: 支持 Linux 吗?</b></summary>

**A**: 目前暂不支持 Linux。如果您愿意贡献 Linux 平台支持,欢迎提交 PR!

</details>

<details>
<summary><b>Q: 如何更新到最新版本?</b></summary>

**A**: 应用内置自动更新功能:

1. 后台每小时自动检查更新
2. 发现新版本时,托盘菜单会显示 "🔄 检查更新 (有新版本)"
3. 点击菜单项确认更新,应用会自动下载并重启

也可手动从 [Releases](https://github.com/go-burn/mimi/releases) 下载最新版本。

</details>

---

## 🙏 致谢

本项目的诞生离不开以下优秀的开源项目:

| 项目 | 说明 |
|------|------|
| [Mihomo](https://github.com/MetaCubeX/mihomo) | 强大的代理内核,支持多种协议 |
| [Wails](https://wails.io/) | 使用 Go 构建桌面应用的现代框架 |
| [goja](https://github.com/dop251/goja) | Pure Go JavaScript 引擎 |

感谢所有贡献者和用户的支持! ❤️

---

## 📞 联系与支持

- **问题反馈**: [GitHub Issues](https://github.com/go-burn/mimi/issues)
- **功能讨论**: [GitHub Discussions](https://github.com/go-burn/mimi/discussions)
- **开发文档**: 查看上方 [开发文档](#-开发文档) 章节

---

<div align="center">

### Star History

[![Star History Chart](https://api.star-history.com/svg?repos=go-burn/mimi&type=Date)](https://star-history.com/#go-burn/mimi&Date)

---

**[⬆ 回到顶部](#mimi)**

Made with ❤️ using [Wails](https://wails.io/) and [Mihomo](https://github.com/MetaCubeX/mihomo)

**如果这个项目对你有帮助,请给一个 ⭐ Star!**

</div>

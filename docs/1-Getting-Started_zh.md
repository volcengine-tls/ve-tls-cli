# 1. 快速开始

[← 返回 README](../README_ZH.md) | [English](1-Getting-Started.md) | [下一篇：认证 →](2-Authentication_zh.md)

## 1. 选择版本

`volclog` 是默认版本，面向 agent、CI 和自动化，暴露 `configure`、`doctor`、`skill`、`tool`、`workflow`、`raw`、`login`、`logout` 和 `sso`。

`volclog-human` 额外提供面向人工交互的 shortcut 层。只有在你明确需要 shortcut 时才安装它；否则继续使用 `volclog`。

## 2. 准备工作

- 已具备可用的终端环境
- 一种受支持的认证方式（见[认证](2-Authentication_zh.md)）——第 4 节的静态 AK/SK 示例明确需要 Access Key ID 和 Secret Access Key
- 已明确目标 `region`，例如 `cn-beijing`
- 已明确对应的 TLS endpoint，例如 `https://tls-cn-beijing.volces.com`

`region` 必须显式提供。CLI 不会从 endpoint 或域名反推 region。

## 3. 安装

预构建二进制发布于 Linux、macOS 和 Windows，支持 amd64 与 arm64。

下方的二进制和 npm 命令分别安装对应渠道的最新正式版。升级时可重复执行原安装方式对应的命令，升级前请查看发布说明中的迁移步骤。 [最新正式版](https://github.com/volcengine-tls/ve-tls-cli/releases/latest)

### 3.1 安装二进制

Unix 安装脚本需要 `curl`、`tar`，以及 `sha256sum` 或 `shasum` 之一。Windows 安装脚本需要 PowerShell。

从 GitHub 的最新正式版下载安装脚本。

```bash
base_url="https://github.com/volcengine-tls/ve-tls-cli/releases/latest/download"
curl -fsSLO "${base_url}/install-binary.sh" &&
  VOLCLOG_BASE_URL="${base_url}" bash install-binary.sh
```

Unix 安装脚本默认将二进制写入 `$HOME/.local/bin`。请确保该目录在 `PATH` 中：

```bash
export PATH="$HOME/.local/bin:$PATH"
```

如需安装人工交互版，加上 `--edition human`：

```bash
base_url="https://github.com/volcengine-tls/ve-tls-cli/releases/latest/download"
curl -fsSLO "${base_url}/install-binary.sh" &&
  VOLCLOG_BASE_URL="${base_url}" bash install-binary.sh --edition human
```

在 Windows 上，使用 GitHub 最新正式版提供的 PowerShell 安装脚本。

```powershell
$baseUrl = "https://github.com/volcengine-tls/ve-tls-cli/releases/latest/download"
Invoke-WebRequest -Uri "$baseUrl/install.ps1" -OutFile install.ps1
powershell -ExecutionPolicy Bypass -File .\install.ps1 -BaseUrl $baseUrl
```

Windows 安装脚本默认将二进制写入 `$env:LOCALAPPDATA\Programs\volclog`。请将其加入 `PATH`：

```powershell
$env:PATH = "$env:LOCALAPPDATA\Programs\volclog;$env:PATH"
```

如需安装指定版本，将 `base_url` 或 `$baseUrl` 设为 `https://github.com/volcengine-tls/ve-tls-cli/releases/download/<tag>`，并把 `<tag>` 换成目标 Release 的实际标签。 [全部发布版本](https://github.com/volcengine-tls/ve-tls-cli/releases)

### 3.2 通过 npm 安装

需要 Node.js 18+。通过公开 npm registry 安装当前正式版本：

```bash
npm install -g @volcengine-tls/volclog@latest --registry https://registry.npmjs.org/
```

如需人工交互版：

```bash
npm install -g @volcengine-tls/volclog-human@latest --registry https://registry.npmjs.org/
```

Agent 测评或指定版本安装时，在独立 prefix 中固定目标版本。将 `<semver>` 替换为实际要求的版本号。按安装后的绝对路径运行，检查 `version` 字段后再继续。

```bash
volclog_prefix="$PWD/.volclog-rc"
volclog_version='<semver>'
npm install --prefix "$volclog_prefix" "@volcengine-tls/volclog@${volclog_version}" --registry https://registry.npmjs.org/
"$volclog_prefix/node_modules/.bin/volclog" version
```

人工交互版使用 `@volcengine-tls/volclog-human` 包和 `volclog-human` 命令。`@rc` 跟随候选版，`@latest` 跟随正式版。回退时在同一 prefix 重装指定旧版，并用该路径验版。`volclog upgrade --version <semver>` 检查指定 Release，加 `--yes` 才执行升级。

当机器默认使用其他 npm 源时，可用 `--registry` 显式选择。企业镜像需包含目标包版本。安装脚本还会从 GitHub Release 下载对应的二进制和校验文件。如果环境使用获准的资产镜像，可在安装时将 `VOLCLOG_BASE_URL` 设为该版本资产所在目录的 URL。

### 3.3 从源码构建

需要 Go 1.22+。在仓库根目录运行，并安装到用户可写目录：

```bash
git clone https://github.com/volcengine-tls/ve-tls-cli.git
cd ve-tls-cli
mkdir -p "$HOME/.local/bin"
go build -o "$HOME/.local/bin/volclog" ./cmd/volclog
export PATH="$HOME/.local/bin:$PATH"
```

如需人工交互版：

```bash
git clone https://github.com/volcengine-tls/ve-tls-cli.git
cd ve-tls-cli
mkdir -p "$HOME/.local/bin"
go build -tags=human -o "$HOME/.local/bin/volclog-human" ./cmd/volclog
export PATH="$HOME/.local/bin:$PATH"
```

## 4. 配置静态 AK/SK

本示例使用静态 AK/SK 凭证。其他受支持的认证方式见[认证](2-Authentication_zh.md)。原有静态 AK/SK 配置方式完整保留；省略 `--mode` 即可继续使用：

```bash
volclog configure set \
  --profile default \
  --ak '<access-key-id>' \
  --sk '<secret-access-key>' \
  --region cn-beijing \
  --endpoint https://tls-cn-beijing.volces.com
```

## 5. 用 doctor 验证

本地 doctor 只检查配置和凭证，不发起网络请求：

```bash
volclog --profile default doctor
```

在线 doctor 会对 TLS endpoint 做一次最小化的连通性检查：

```bash
volclog --profile default doctor --online
```

## 6. 第一条只读请求

列出项目，确认 CLI 能正常访问 TLS 并完成签名：

```bash
volclog --profile default tool exec project.describe-projects
```

## 7. 下一步

- [认证](2-Authentication_zh.md) — 全部凭证提供方与登录流程
- [配置](3-Configuration_zh.md) — profile、region、endpoint 与输出控制
- [使用](4-Usage_zh.md) — `tool`、`workflow`、`raw`、dry-run、过滤与 file delivery

---

[← 返回 README](../README_ZH.md) | [English](1-Getting-Started.md) | [下一篇：认证 →](2-Authentication_zh.md)

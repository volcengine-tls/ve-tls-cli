# 1. Getting Started

[← Back to README](../README.md) | [中文](1-Getting-Started_zh.md) | [Next: Authentication →](2-Authentication.md)

## 1. Choose an edition

`volclog` is the default edition for agents, CI, and automation. It exposes `configure`, `doctor`, `skill`, `tool`, `workflow`, `raw`, `login`, `logout`, and `sso`.

`volclog-human` adds the human shortcut layer for interactive terminal work. Install it only when you explicitly need shortcuts; otherwise stick with `volclog`.

## 2. Prerequisites

- A terminal environment for your operating system
- One supported authentication method (see [Authentication](2-Authentication.md)) — the static AK/SK example in section 4 specifically requires an Access Key ID and Secret Access Key
- An explicit target `region` such as `cn-beijing`
- The matching TLS endpoint such as `https://tls-cn-beijing.volces.com`

`region` must be provided explicitly. The CLI does not infer region from endpoint or hostname.

## 3. Installation

Prebuilt binaries are published for Linux, macOS, and Windows on amd64 and arm64.

The binary and npm commands below install the latest stable release from their respective channels. To upgrade, rerun the command for your installation method and check the release notes for any migration steps. [Latest release](https://github.com/volcengine-tls/ve-tls-cli/releases/latest)

### 3.1 Install the binary

The Unix installer requires `curl`, `tar`, and either `sha256sum` or `shasum`. The Windows installer requires PowerShell.

Download the installer from the latest GitHub Release.

```bash
base_url="https://github.com/volcengine-tls/ve-tls-cli/releases/latest/download"
curl -fsSLO "${base_url}/install-binary.sh" &&
  VOLCLOG_BASE_URL="${base_url}" bash install-binary.sh
```

The Unix installer writes the binary to `$HOME/.local/bin` by default. Ensure that directory is on your `PATH`:

```bash
export PATH="$HOME/.local/bin:$PATH"
```

To install the human edition, add `--edition human`:

```bash
base_url="https://github.com/volcengine-tls/ve-tls-cli/releases/latest/download"
curl -fsSLO "${base_url}/install-binary.sh" &&
  VOLCLOG_BASE_URL="${base_url}" bash install-binary.sh --edition human
```

On Windows, use the PowerShell installer from the latest GitHub Release.

```powershell
$baseUrl = "https://github.com/volcengine-tls/ve-tls-cli/releases/latest/download"
Invoke-WebRequest -Uri "$baseUrl/install.ps1" -OutFile install.ps1
powershell -ExecutionPolicy Bypass -File .\install.ps1 -BaseUrl $baseUrl
```

The Windows installer writes the binary to `$env:LOCALAPPDATA\Programs\volclog` by default. Add it to your `PATH`:

```powershell
$env:PATH = "$env:LOCALAPPDATA\Programs\volclog;$env:PATH"
```

To install a specific binary version, set `base_url` or `$baseUrl` to `https://github.com/volcengine-tls/ve-tls-cli/releases/download/<tag>` and replace `<tag>` with the exact release tag. [All releases](https://github.com/volcengine-tls/ve-tls-cli/releases)

### 3.2 Install via npm

Requires Node.js 18+. Install the stable release from the public npm registry:

```bash
npm install -g @volcengine-tls/volclog@latest --registry https://registry.npmjs.org/
```

For the human edition:

```bash
npm install -g @volcengine-tls/volclog-human@latest --registry https://registry.npmjs.org/
```

For an Agent evaluation or any version-specific request, pin the requested version in a separate prefix. Replace `<semver>` with the requested version. Run the executable by its installed path and check the `version` field before continuing.

```bash
volclog_prefix="$PWD/.volclog-rc"
volclog_version='<semver>'
npm install --prefix "$volclog_prefix" "@volcengine-tls/volclog@${volclog_version}" --registry https://registry.npmjs.org/
"$volclog_prefix/node_modules/.bin/volclog" version
```

For the human edition, use the `@volcengine-tls/volclog-human` package and the `volclog-human` executable. `@rc` follows the candidate channel and `@latest` follows the stable channel. To roll back, reinstall the chosen older version into the same prefix and verify the executable there. `volclog upgrade --version <semver>` checks a specific release. Add `--yes` to apply the upgrade.

`--registry` selects the npm source explicitly when the machine has a different default. An enterprise mirror must contain the requested package version. Postinstall also downloads the matching binary and checksum from GitHub Release. If your environment uses an approved mirror for those assets, set `VOLCLOG_BASE_URL` to the base URL for that release's assets during installation.

### 3.3 Build from source

Requires Go 1.22+. Run from the repository root and install to a user-writable directory:

```bash
git clone https://github.com/volcengine-tls/ve-tls-cli.git
cd ve-tls-cli
mkdir -p "$HOME/.local/bin"
go build -o "$HOME/.local/bin/volclog" ./cmd/volclog
export PATH="$HOME/.local/bin:$PATH"
```

For the human edition:

```bash
git clone https://github.com/volcengine-tls/ve-tls-cli.git
cd ve-tls-cli
mkdir -p "$HOME/.local/bin"
go build -tags=human -o "$HOME/.local/bin/volclog-human" ./cmd/volclog
export PATH="$HOME/.local/bin:$PATH"
```

## 4. Configure static AK/SK

This example uses static AK/SK credentials. For other supported authentication methods, see [Authentication](2-Authentication.md). The legacy static AK/SK flow is fully preserved; omit `--mode` to keep it:

```bash
volclog configure set \
  --profile default \
  --ak '<access-key-id>' \
  --sk '<secret-access-key>' \
  --region cn-beijing \
  --endpoint https://tls-cn-beijing.volces.com
```

## 5. Verify with doctor

Local doctor checks configuration and credentials without making network calls:

```bash
volclog --profile default doctor
```

Online doctor performs a minimal live connectivity check against the TLS endpoint:

```bash
volclog --profile default doctor --online
```

## 6. First read-only request

List projects to confirm the CLI can reach TLS and sign requests correctly:

```bash
volclog --profile default tool exec project.describe-projects
```

## 7. Next steps

- [Authentication](2-Authentication.md) — all credential providers and login flows
- [Configuration](3-Configuration.md) — profiles, regions, endpoints, and output controls
- [Usage](4-Usage.md) — `tool`, `workflow`, `raw`, dry-run, filtering, and file delivery

---

[← Back to README](../README.md) | [中文](1-Getting-Started_zh.md) | [Next: Authentication →](2-Authentication.md)

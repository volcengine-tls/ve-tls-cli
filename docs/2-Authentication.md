# 2. Authentication

[← Previous: Getting Started](1-Getting-Started.md) | [中文](2-Authentication_zh.md) | [Next: Configuration →](3-Configuration.md)

This guide describes every authentication method supported by `volclog`, and how to choose, configure, verify, refresh, and clean up login state for each.

Regardless of the method, the goal is always the same: obtain a set of credentials that can sign TLS requests. The methods differ in who supplies the credentials, whether interactive login is required, whether credentials refresh automatically, whether they are written to a local cache, and whether they suit a personal terminal or a workload.

## 1. How to choose an authentication method

| Method | Recommended scenario | User must supply | Storage and refresh |
| --- | --- | --- | --- |
| Static AK/SK | Compatible with existing setups, fixed local identity | AK, SK | Saved to a profile, or injected via environment variables / secrets file; not rotated automatically |
| Manual STS | Temporary credentials already obtained from another system | Temporary AK, temporary SK, Session Token | Injected by the user; a fresh full triple must be obtained after expiry |
| [VE credentials](#23-reuse-ve-credentials) | Reuse an identity already configured in `ve` | A usable VE profile | Retrieved by the official VE SDK when needed |
| Console Login | Interactive use on a local or remote terminal with a least-privilege IAM user | Browser login authorization | Encrypted state in a private local cache, refreshed automatically near expiry |
| SSO | Enterprise unified identity; accounts and roles assigned by SSO | SSO Start URL, account and role | OAuth and STS state written to a local secure cache; refreshed automatically near expiry |
| RAM Role ARN | Use an existing identity to assume a role in a target account | Source AK/SK, target account ID, role name | Temporary STS cached only within the current process; re-AssumeRole automatically near expiry |
| OIDC | VKE, CI, or other workloads that provide an OIDC Token | OIDC Token file, role TRN | Token file re-read on every refresh; temporary STS cached only within the current process |
| ECS Role | Running on an ECS instance that has an instance role attached | ECS role name | Obtained through the instance metadata service; temporary credentials cached only within the current process |

Simple selection guidance:

- You already have stable AK/SK and want to keep using them the same way: keep using static AK/SK.
- You already have a short-lived AK/SK/Session Token triple: use manual STS.
- You are an individual working interactively on a local or remote terminal: prefer Console Login.
- Your enterprise assigns accounts and roles through a unified identity portal: use SSO.
- You need to switch from one RAM identity to another account or role: use RAM Role ARN.
- Your workload can obtain an OIDC Token: use OIDC.
- Your program runs directly on an ECS instance with an attached instance role: use ECS Role.

Do not guess account IDs, role names, Start URLs, token paths, regions, or endpoints from examples. These values must be provided by the user or the environment administrator.

## 2. Understand profiles before you start

A profile stores one identity together with its TLS runtime configuration. Business commands select a profile in this order:

1. The `--profile NAME` explicitly passed on the command;
2. The `current_profile` in the configuration file;
3. The profile named `default`.

View and switch profiles:

```bash
volclog configure list
volclog configure show --profile NAME
volclog configure use NAME
```

You can also make a single command use a specific profile:

```bash
volclog --profile NAME doctor
volclog --profile NAME tool exec project.describe-projects
```

Unless you genuinely want to change the default identity for subsequent commands, always pass `--profile` explicitly during the verification phase.

### 2.1 Region and endpoint

The CLI resolves region and endpoint separately. Global `--region` and `--endpoint` and the `context.region` and `context.endpoint` fields for `tool exec` or `workflow exec` are per-invocation overrides. When the same field is set in both places, the values must agree. The CLI requires both a region and an endpoint and never derives one from the other.

| Profile selection | Credential source | Region and endpoint precedence |
| --- | --- | --- |
| Explicit `--profile` or `context.profile` | The named profile's static credentials or dynamic provider | Invocation overrides → profile → project defaults |
| Implicit profile with a dynamic provider | The selected provider, such as SSO, Console Login, RAM Role ARN, OIDC, or ECS Role | Invocation overrides → `VOLCENGINE_REGION` / `VOLCENGINE_ENDPOINT` → profile → project defaults |
| Implicit static mode with both environment AK and SK | Environment AK/SK and optional token | Invocation overrides → `VOLCENGINE_REGION` / `VOLCENGINE_ENDPOINT` → project defaults |
| Implicit static mode without a complete environment pair | Profile credentials, including `cred_ref`. The signing client can fill missing AK/SK and token from the environment when AK or SK is missing. | Invocation overrides → profile → project defaults |

Implicit selection uses `current_profile`, or `default` when it is empty. An explicit profile must exist and supply its own static credentials or dynamic provider. With an explicit profile, use invocation overrides or saved settings to supply the target. For example, supply the region and endpoint for a profile that lacks them:

```bash
volclog --profile NAME --region cn-beijing \
  --endpoint https://tls-cn-beijing.volces.com doctor --online
```

Project defaults follow the working directory. See [Configuration](3-Configuration.md#5-runtime-precedence) for timeout precedence and selector conflicts, including the conflict between an explicit profile and `--secrets-file`.

### 2.2 Configuration checks and live access verification

The offline check does not proactively request workload temporary credentials just to verify:

```bash
volclog --profile NAME doctor
```

It is suitable for checking:

- whether the profile exists;
- whether the auth mode and required fields are complete;
- whether region and endpoint can be resolved;
- whether the OIDC Token file is accessible;
- whether the login cache exists or needs refresh;
- whether any insecure authentication options are enabled.

For `mode=ve`, offline `doctor` reports `ok: false` for `ve_credentials_verified`. Exit code `0` confirms that the local TLS checks passed.

For live verification, use:

```bash
volclog --profile NAME doctor --online
```

`doctor --online` performs network checks and sends a minimal read-only TLS request. Only a successful online check proves that the current identity can actually access TLS.

You can also run a read-only command directly:

```bash
volclog --profile NAME tool exec project.describe-projects
```

Never print real AK, SK, Session Token, OAuth Token, or OIDC Token during verification.

### 2.3 Reuse VE credentials

Install the Volcengine CLI (`ve`) and use a `volclog` version that lists `--mode ve` in `volclog configure set --help`. In this mode, the official VE SDK supplies the credentials. The selected TLS profile supplies the request region and endpoint. This example uses `dev` as the VE profile and `tls-beijing` as the TLS profile. [Volcengine CLI documentation](https://docs.volcengine.com/docs/cli-toolkit/what-is-cli?lang=en)

#### Step 1. Select a VE profile

If you need a console session for `dev`, run the following command and complete browser authorization.

```bash
ve login --profile dev --region cn-beijing
```

On a remote host or in an Agent session, add `--no-browser`. The login command prints an authorization link and a user code. An Agent should relay both to the user as soon as they appear and keep the original command running until it reports successful login.

With usable credentials in `dev`, select it in VE.

```bash
ve configure profile --profile dev
```

#### Step 2. Enable VE authentication for a TLS profile

For an existing TLS profile with a region and endpoint, run `volclog configure set --profile tls-beijing --mode ve` once. For a new TLS profile, supply both values for your target. This example uses the public Beijing endpoint. [TLS regions and endpoints](https://docs.volcengine.com/docs/torch-log-service/endpoint?lang=en)

```bash
volclog configure set --profile tls-beijing \
  --mode ve \
  --region cn-beijing \
  --endpoint https://tls-cn-beijing.volces.com
```

The TLS profile stores `mode=ve`. Select it in later commands with `--profile tls-beijing`, or set it as the current TLS profile with `volclog configure use tls-beijing`.

#### Step 3. Check the configuration and verify access

Check that `auth_mode` is `ve` and that the TLS region and endpoint are correct. Run the online check with a VE identity that has permission to list log projects.

```bash
volclog configure show --profile tls-beijing
volclog --profile tls-beijing doctor --online
```

#### Switch VE accounts

To use an existing VE profile named `prod`, select it with `ve configure profile --profile prod`. Then run the TLS command with the same target profile. The SDK resolves the VE identity again when the next command starts.

```bash
volclog --profile tls-beijing tool exec project.describe-projects
```

Through the VE proxy, use `ve volclog` in place of `volclog`.

If a command uses a different VE identity than expected, check the SDK's selection order. It uses `VOLCENGINE_PROFILE`, then `VOLCSTACK_PROFILE`, then the current VE profile, then `default`. The SDK reads `~/.volcengine/config.json` by default and uses `VOLCENGINE_CLI_CONFIG_FILE` when set. If credential retrieval fails, check the selected VE profile and refresh its login if needed before running the online check again.

## 3. Static AK/SK

### 3.1 When to use

- Compatible with existing AK/SK usage;
- A fixed identity used locally over a long period;
- An automation environment that already has a secure secret injection mechanism;
- No need for automatic login or rotation for now.

### 3.2 Write to a profile

```bash
volclog configure set \
  --profile default \
  --ak '<access-key-id>' \
  --sk '<secret-access-key>' \
  --region cn-beijing \
  --endpoint https://tls-cn-beijing.volces.com
```

`--mode ak` can be supplied explicitly, or omitted:

```bash
volclog configure set \
  --profile prod \
  --mode ak \
  --ak '<access-key-id>' \
  --sk '<secret-access-key>' \
  --region cn-beijing \
  --endpoint https://tls-cn-beijing.volces.com
```

Omitting `--mode` preserves the legacy static AK/SK behavior exactly. Adding new providers does not change existing AK/SK access semantics.

If there is no current profile yet, the first successfully configured profile becomes the current one. When a current profile already exists, configuring another profile does not switch automatically; switch on demand:

```bash
volclog configure use prod
```

### 3.3 Use a shared credential reference

When the same AK/SK needs to access multiple regions or endpoints, you can save the credentials as a shared reference:

```bash
volclog configure set \
  --profile tls-bj \
  --cred-ref shared-account \
  --ak '<access-key-id>' \
  --sk '<secret-access-key>' \
  --region cn-beijing \
  --endpoint https://tls-cn-beijing.volces.com
```

Subsequent profiles only reference that credential:

```bash
volclog configure set \
  --profile tls-sg \
  --cred-ref shared-account \
  --region ap-southeast-1 \
  --endpoint https://tls-ap-southeast-1.volces.com
```

### 3.4 Use a secrets file

For CI, agents, or one-off execution, prefer a permission-controlled secrets file instead of writing credentials into a profile.

For example `/secure/path/volclog.env`:

```dotenv
VOLCENGINE_ACCESS_KEY_ID=<access-key-id>
VOLCENGINE_ACCESS_KEY_SECRET=<secret-access-key>
VOLCENGINE_REGION=cn-beijing
VOLCENGINE_ENDPOINT=https://tls-cn-beijing.volces.com
```

Restrict permissions and use it explicitly:

```bash
chmod 600 /secure/path/volclog.env
volclog --secrets-file /secure/path/volclog.env doctor --online
```

`--profile` and `--secrets-file` are mutually exclusive runtime selectors; do not use both in the same command.

### 3.5 Use environment variables

```bash
export VOLCENGINE_ACCESS_KEY_ID='<access-key-id>'
export VOLCENGINE_ACCESS_KEY_SECRET='<secret-access-key>'
export VOLCENGINE_REGION='cn-beijing'
export VOLCENGINE_ENDPOINT='https://tls-cn-beijing.volces.com'

volclog doctor --online
```

Environment variables should only be injected into processes that genuinely need them. Avoid echoing secrets in shared shells, build logs, or debug output.

### 3.6 Verify and clean up

```bash
volclog --profile prod doctor
volclog --profile prod doctor --online
```

Delete a profile you no longer use:

```bash
volclog configure delete prod
```

Before deleting a shared credential, confirm that no other profile still references it:

```bash
volclog configure cred delete shared-account
```

Static AK/SK is not rotated automatically. When a key is invalidated or disabled, the user must update the profile, secrets file, or environment variables.

## 4. Manual STS temporary credentials

### 4.1 When to use

Use manual STS when the user has already obtained temporary credentials from another authorization system, but does not need `volclog` to request or refresh them.

A valid STS credential triple must contain all of:

- A temporary Access Key ID;
- A temporary Secret Access Key;
- A Session Token.

All three must come from the same issuance; do not mix a Session Token with a different AK/SK pair.

### 4.2 Write to a temporary profile

```bash
volclog configure set \
  --profile temp-sts \
  --ak '<temporary-access-key-id>' \
  --sk '<temporary-secret-access-key>' \
  --token '<session-token>' \
  --region cn-beijing \
  --endpoint https://tls-cn-beijing.volces.com
```

Verify:

```bash
volclog --profile temp-sts doctor --online
```

This method saves the temporary triple to the profile. After the credentials expire, obtain a new triple and overwrite it.

### 4.3 One-off injection

Secrets file:

```dotenv
VOLCENGINE_ACCESS_KEY_ID=<temporary-access-key-id>
VOLCENGINE_ACCESS_KEY_SECRET=<temporary-secret-access-key>
VOLCENGINE_TOKEN=<session-token>
VOLCENGINE_REGION=cn-beijing
VOLCENGINE_ENDPOINT=https://tls-cn-beijing.volces.com
```

```bash
chmod 600 /secure/path/volclog-sts.env
volclog --secrets-file /secure/path/volclog-sts.env doctor --online
```

Or inject for a single command only:

```bash
VOLCENGINE_ACCESS_KEY_ID='<temporary-access-key-id>' \
VOLCENGINE_ACCESS_KEY_SECRET='<temporary-secret-access-key>' \
VOLCENGINE_TOKEN='<session-token>' \
VOLCENGINE_REGION='cn-beijing' \
VOLCENGINE_ENDPOINT='https://tls-cn-beijing.volces.com' \
volclog tool exec project.describe-projects
```

`volclog` does not renew manual STS credentials. After expiry, you must obtain a new complete triple from the issuer.

## 5. Console Login

### 5.1 When to use

- An individual working interactively on a local terminal;
- Does not want to configure long-term AK/SK;
- Can complete console authorization through a browser;
- Working on a remote development machine, but can complete cross-device authorization in a local browser.

### 5.2 Prerequisites

- Confirm the user account has the target TLS resource permissions;
- Know the TLS region and endpoint;
- On an interactive terminal, Console Login defaults to a local loopback callback with PKCE. A non-TTY or `--non-interactive` run selects Device Code without opening a browser before the flow starts. For an interactive remote terminal or unavailable loopback, use `--device-code`; `--no-browser` (or `--remote`) also selects Device Code.

`login --region --endpoint` writes both TLS runtime values into the target profile. Every copyable login example below supplies both values explicitly so the Console login endpoint cannot be mistaken for the TLS business endpoint. Supply both when initializing a new profile; omit a value only when an existing profile already stores it and should preserve it. `--login-endpoint` selects the Console OAuth service and is independent of the TLS business endpoint.

| Mode | Mode flags | Runtime requirements | Advantage | Recommended scenario |
| --- | --- | --- | --- | --- |
| Local browser callback + PKCE (interactive default) | None | The CLI can listen on a random loopback port and the browser can call back to the same machine | No user-code entry and the fewest steps | A local desktop terminal |
| Device Code + browser auto-open | `--device-code` | The CLI has outbound HTTPS access and the machine can open a browser | No callback listener while retaining browser auto-open | A firewall or sandbox blocks local callbacks |
| Device Code + no browser | `--device-code --no-browser`, non-TTY, or `--non-interactive` | The session stays alive and shows stderr live. The CLI can reach the sign-in service and the user can open the official page | Terminal and browser can run on different machines | A persistent remote terminal with a user available to authorize |

### 5.3 Local browser callback login (interactive default)

```bash
volclog login \
  --profile console-dev \
  --region cn-beijing \
  --endpoint https://tls-cn-beijing.volces.com
```

On an interactive terminal, this command binds a random loopback callback port and opens the browser with PKCE. A non-interactive run instead selects Device Code without opening a browser. After the user confirms PKCE authorization, the browser returns the result directly to the CLI; no device code or terminal code paste is required. After a successful login, the profile switches to `mode=console-login`, stores the login session binding, and patches only explicitly supplied TLS runtime values. Existing identity and runtime fields that were not supplied remain unchanged. A new profile does not receive an implicit default region.

The interactive default has the fewest interaction steps and is best when the browser and CLI run on the same machine. It is unsuitable when the browser is local but the CLI runs on a remote SSH host: the browser's `127.0.0.1` is the local machine, not the remote host. Some IDE or Agent sandboxes also block random-port listeners or browser launching. On an interactive terminal, explicitly select Device Code under those conditions; a failed PKCE attempt does not trigger an automatic fallback. Non-TTY selection happens before the flow starts.

The Console authorization service defaults to `https://signin.volcengine.com`. Use `--login-endpoint` to select another compatible Console OAuth root. The login endpoint must be a clean HTTPS root URL without user information, query, fragment, or a non-root path. It is normalized and stored with the login cache so automatic refresh continues to use the same authorization service. Existing caches without this field continue to use the default address. The `--endpoint` flag always means the TLS business endpoint.

### 5.4 Device Code and no-browser login

Explicitly select Device Code when loopback is unavailable or cross-device authorization is preferred:

```bash
volclog login \
  --profile console-dev \
  --region cn-beijing \
  --endpoint https://tls-cn-beijing.volces.com \
  --device-code
```

The CLI prints the verification URL and user code and polls for authorization. In interactive mode it makes a best-effort attempt to open the browser; non-interactive mode does not. The user enters the short-lived `user code`; the OAuth `device_code` remains internal to the CLI and authorization service and is never printed. Add `--no-browser` when the development machine cannot display a browser page directly:

```bash
volclog login \
  --profile console-dev \
  --region cn-beijing \
  --endpoint https://tls-cn-beijing.volces.com \
  --device-code \
  --no-browser \
  --timeout 90s
```

Follow the terminal prompts:

1. Copy the printed verification URL, not the login command;
2. Open that URL in a browser on the same machine or another device;
3. Enter the printed user code on the official authorization page and confirm authorization; enter the Console password only on that browser page;
4. Leave the original terminal running while `volclog` polls over outbound HTTPS; no code is pasted back into the terminal.

`--no-browser` and the compatibility alias `--remote` both imply `--device-code`. Neither PKCE nor Device Code falls back to the other after a failure; retry explicitly with `--device-code` when an interactive loopback attempt fails. Automatic non-TTY Device Code selection occurs before starting either flow.

Non-interactive session replacement that requires confirmation returns `interaction_required`; use another `--profile` or an interactive terminal. There is no `--force` override. Darwin and Linux interactive prompts use cancellable polling; a Windows console without read-deadline support returns `interaction_required`, so provide explicit selectors to avoid prompting. Runtime verification of this change has been performed on Darwin only.

For Agent-assisted login, choose a session that can keep the original process running and show stderr to the user as it arrives. Set `--timeout` to a whole-login budget that fits the session and gives the user time to authorize. The user enters the short-lived code on the official page using the terminal output.

If the host stops the process early or only shows output after it exits, ask the user to run a fresh login in a foreground terminal. Use the same machine, user, config path, and explicit profile, Region, and Endpoint that the TLS commands will use. Choose the interactive browser callback when loopback is available, or run Device Code in that persistent terminal. After login, verify the intended profile with `volclog --profile NAME doctor`. For unattended CI and workloads, use an automatically rotated identity such as OIDC or ECS Role.

Read the final JSON error on stderr. For failures with a known stage, `stage` and `hint` identify the next step.

| `stage` | What to check |
| --- | --- |
| `setup`, `device_code_request` | Check local configuration, the Console sign-in endpoint, and outbound HTTPS. |
| `wait_for_user` | Start a fresh login in a persistent terminal with time for the user to authorize. |
| `browser_callback` | Check loopback access or use Device Code in a persistent terminal. |
| `token_poll`, `token_exchange`, `token_response` | Check authorization and sign-in service connectivity. Use a fresh login for an expired code and share `requestId` with support when available. |
| `session_confirmation` | Confirm the session replacement in an interactive terminal or select another profile. |
| `cache`, `config_update` | Check local paths and permissions. Inspect the intended profile before retrying. |

### 5.5 Credential security and least-privilege boundary

- The CLI never reads the Console password. Enter passwords and multi-factor authentication data only on the official HTTPS browser page.
- Successful stdout contains only the profile, provider, region, endpoint, expiry, and masked AK. Raw AK, SK, SecurityToken, OAuth tokens, authorization codes, PKCE verifiers, and the internal device code must never appear in stdout, stderr, errors, or traces.
- Device Code must write the verification URL and short-lived user code to stderr so the user can authorize. The user code is not persisted, but a terminal host may record stderr; never paste it into chats, tickets, CI logs, or other durable locations.
- Console Login encrypts the temporary STS credentials and any `refresh_token` and `id_token` returned by the server. The cache defaults to `login/cache/` under the configuration directory. The CLI atomically replaces `<session-hash>.enc` under a session lock, with `0600` permissions on Unix and private ACLs on Windows. The profile records the login-session binding and TLS runtime configuration.
- On **Linux, SSH hosts, and default Docker containers**, the cache uses a random key stored in `master.key` in the same `0700` directory. The key file has `0600` permissions. The same OS user can reuse the session from separate commands and after reconnecting over SSH. Reusing a session in a replacement container requires the cache directory and the profile's session binding on persistent storage accessible to the same user. Anyone who can read both the key and the ciphertext can recover the session. Treat the entire cache directory and its backups, image layers, or mounted volumes as credentials.
- On **macOS**, the release uses the login Keychain for the cache directory key. If the Keychain is locked or the executable changes, use Keychain Access to unlock it and authorize the executable for the `volclog.console-login` item. On **Windows**, user-scoped DPAPI protects the session. Reuse depends on the same OS user and platform protection context.
- A login failure never falls back to AK/SK from the environment or profile and never switches authorization flows automatically, preventing silent use of another identity.
- Console Login receives only the permissions already held by the signed-in account; it does not elevate privileges. Grant the minimum required permissions and use `doctor --online` or a read-only API to verify the effective access boundary.
- Run `volclog logout --profile NAME` after use to clear the login cache. An Agent may guide the user to the official authorization page, but must never ask the user to paste a password, user code, AK/SK, or token into a conversation.

### 5.6 Use and verify

```bash
volclog configure use console-dev
volclog --profile console-dev doctor
volclog --profile console-dev doctor --online
```

These commands read the TLS region and endpoint saved in the `console-dev` profile during login, so they do not need those values again. A successful login does not mean the target TLS permissions are already granted. Only a successful `doctor --online` confirms that the current temporary identity can complete TLS read-only access.

#### Authorize the macOS executables in Keychain Access

For a global npm installation, use the following paths to find the executables for the editions you use. The `file` output should identify a Mach-O executable. For other installations, select the executable you run directly.

```bash
npm_packages="$(npm root -g)"
file "$npm_packages/@volcengine-tls/volclog/.volclog/bin/volclog"
file "$npm_packages/@volcengine-tls/volclog-human/.volclog-human/bin/volclog-human"
```

1. Open **Keychain Access** from Spotlight. Select and unlock the **login** keychain, then find the item you use. The Console Login cache uses `volclog.console-login`. A configuration file with encrypted static credentials uses `volclog.static-credentials`.
2. Double-click the item and open **Access Control**. Use **+** to add each executable you use. Press **Shift–Command–G** in the file picker to open the directory containing the binary. You can add both `volclog` and `volclog-human` to the same item. Save the changes. If macOS prompts for access to that item, you can also select **Always Allow** for the executable requesting access. [Apple Keychain Access instructions](https://support.apple.com/en-gb/guide/mac-help/kychn002/26/mac/26)

Run the check for each edition you authorized with the same Console Login profile, config file, and cache directory.

```bash
volclog --profile console-dev doctor
volclog-human --profile console-dev doctor
```

If the session is still valid, `credentials.present: true` confirms that the executable can read the cache. An upgrade that replaces an executable can require authorization again. If access is denied and the old executable is still listed, remove that entry and add the current binary. Save the changes and repeat the check.

### 5.7 Refresh and re-login

Console Login hard expiry is derived from the cached token's `IssuedAt` plus `ExpiresIn` (the lifetime returned by the Console service). When the temporary credentials are within 60 seconds of that hard expiry, business commands attempt to use the cached refresh material to automatically obtain new credentials. These lifetimes are set by the Console service and are not user-configurable CLI parameters; the CLI does not derive or assume a separate fixed authorization TTL such as 48 hours.

Re-login is required when:

- The local cache is missing, corrupt, or has been cleaned up;
- The refresh material is missing, expired, or revoked;
- The server returns an error that cannot continue silent refresh;
- The CLI returns `ReauthRequired`.

Recovery command:

```bash
volclog login \
  --profile console-dev \
  --region cn-beijing \
  --endpoint https://tls-cn-beijing.volces.com
```

Business commands never open a browser in the background.

### 5.8 Log out

Console logout is session-scoped. `volclog logout --profile NAME` uses the named profile only to resolve its `login-session`; it then deletes that session's cache and clears the `login-session` binding on every console-login profile still bound to that same session, not only the named profile. If multiple profiles share a login session, logging out one of them clears the shared session for all of them.

Log out of a specific profile (resolves and clears its session):

```bash
volclog logout --profile console-dev
```

`logout --all` iterates every known console-login profile, groups them by login-session, and clears each session.

```bash
volclog logout --all
```

When upgrading from a release that stored plaintext sessions, close the older processes and run `volclog login --profile NAME` with the original profile name and account. Use the original configuration and `VOLCLOG_LOGIN_CACHE_DIRECTORY` if you customized those paths. The new release saves the encrypted session and profile binding, then removes the matching legacy `<session-hash>.json` file. Other profiles that share the session can keep using their existing settings. If the new session was saved and legacy cleanup failed, check the cache directory permissions and sign in again to retry cleanup. Confirm ownership before removing any legacy files for sessions you no longer use. Logout retains the shared Linux or macOS directory key.

Logging out deletes the local login cache and clears the login-session binding on affected profiles, but does not delete the profiles or the TLS runtime configuration retained in them. It also does not remove any dormant static `AccessKeyID`, `SecretAccessKey`, `SecurityToken`, or `CredRef` fields that may remain from a previous static configuration.

There is currently no dedicated field-level CLI command that scrubs only dormant static fields. If your security policy requires physical removal of these values, do not assume that `logout` is sufficient. Preserve the non-secret runtime values you still need (region, endpoint, timeout), then either delete and recreate the profile through a clean dynamic setup, or remove the fields through your approved secure configuration-management process. A shared credential referenced by other profiles must not be deleted; only delete an unneeded shared credential after confirming it is no longer referenced. See [Configuration](3-Configuration.md) for the full storage and cleanup model.

## 6. SSO

### 6.1 When to use

- Enterprise unified identity portal;
- Need to select an account and role after login;
- Multiple profiles can reuse the same SSO Session;
- Want daily business commands to automatically refresh OAuth and STS temporary credentials.

### 6.2 Information to prepare

- An SSO Session name, chosen by the user;
- The SSO Start URL, provided by the enterprise identity administrator;
- The region where the SSO service runs;
- A target profile; when creating it for the first time, initialize both the TLS region and endpoint;
- The target account ID and role name; these can also be selected interactively during first configuration;
- The region and endpoint used for TLS.

The SSO Session's region is used for SSO login; the TLS profile's region is used for TLS request signing. They have different meanings and must not be substituted for each other.

### 6.3 Configure an SSO Session

```bash
volclog configure sso-session \
  --name corp \
  --start-url 'https://example.volccloudidentity.com/userportal' \
  --region cn-beijing
```

Optional registration scopes:

```bash
volclog configure sso-session \
  --name corp \
  --start-url 'https://example.volccloudidentity.com/userportal' \
  --region cn-beijing \
  --registration-scopes cloudidentity:account:access,offline_access
```

When scopes are not supplied explicitly, a new Session uses the default scopes. When updating an existing Session, omitting this parameter keeps the previous value.

### 6.4 Bind a profile and first login

`configure sso` creates or updates a profile and binds it to an SSO Session. It switches the auth mode to `sso`, patches only explicitly supplied TLS region/endpoint values, and preserves timeout and dormant identity fields. The binding also clears the profile's Console Login binding and resets old STS-expiration metadata.

Select the account and role interactively:

```bash
volclog configure sso \
  --profile sso-dev \
  --sso-session corp \
  --region cn-beijing \
  --endpoint https://tls-cn-beijing.volces.com
```

When the account and role are already known:

```bash
volclog configure sso \
  --profile sso-dev \
  --sso-session corp \
  --account-id '<account-id>' \
  --role-name '<role-name>' \
  --region cn-beijing \
  --endpoint https://tls-cn-beijing.volces.com
```

A terminal without a graphical interface can disable automatic browser opening:

```bash
volclog configure sso \
  --profile sso-dev \
  --sso-session corp \
  --region cn-beijing \
  --endpoint https://tls-cn-beijing.volces.com \
  --no-browser
```

The command prints an authorization URL and a device code prompt. Complete the authorization in a browser that can access the page.

In non-interactive mode, a single SSO account or role is selected automatically. If multiple candidates require an unspecified account or role, the command fails immediately; supply the selectors explicitly. The transactional token is rolled back and configuration changes are not committed on failure, although a registration cache may already have been written.

`configure sso` does not switch the current profile automatically. Switch explicitly after completion:

```bash
volclog configure use sso-dev
```

Do not omit the TLS region or endpoint when initializing a new profile. For an incomplete legacy profile, add both without changing the SSO binding:

```bash
volclog configure set --profile sso-dev \
  --region cn-beijing \
  --endpoint https://tls-cn-beijing.volces.com
```

### 6.5 Use and verify

After the initial `configure sso`, the local state may contain only the OAuth token and no role STS credential yet. In this expected initial state, the offline `doctor` reports credentials not ready (`present=false`) and exits 2. This does not mean the browser login failed; it only means the on-demand role STS exchange has not happened yet.

Run the online check or a real business request to perform the on-demand STS exchange:

```bash
volclog --profile sso-dev doctor --online
```

After a successful online exchange, the STS credential is cached and a subsequent offline `doctor` can report it as present. You can also run a read-only business command directly:

```bash
volclog --profile sso-dev tool exec project.describe-projects
```

The first real business request obtains the STS temporary credentials for the target account and role on demand.

### 6.6 Automatic refresh and re-login

Both the SSO OAuth Token and STS credentials use a 60-second safety refresh window. Their hard expiry values come from the service responses (the OAuth token expiry and the STS `Expiration`); both refresh at hard expiry minus 60 seconds. These lifetimes are set by the SSO service and are not user-configurable CLI parameters:

- When the cache is still valid, it is reused directly;
- Near expiry, business commands silently refresh the OAuth Token using the refresh token;
- When STS is missing or near expiry, a valid OAuth Token is used to exchange for new role credentials;
- Ordinary business commands never start device authorization or open a browser.

Explicit re-login is only needed when silent refresh cannot continue:

```bash
volclog sso login --profile sso-dev
```

You can also re-login directly by Session:

```bash
volclog sso login --sso-session corp
```

Without a graphical interface:

```bash
volclog sso login --profile sso-dev --no-browser
```

`--profile` and `--sso-session` are mutually exclusive selectors.

### 6.7 Log out

SSO logout is session-scoped. `volclog sso logout --profile NAME` uses the named profile only to resolve its SSO Session; it then has the same Session-level cleanup scope as selecting `--sso-session` directly. It deletes the Session's OAuth token, all unique STS caches associated with that Session, and clears the STS-expiration state on every profile still bound to the Session. If multiple profiles share an SSO Session, logging out one of them clears the shared Session state for all of them.

Log out by profile (resolves and clears its Session):

```bash
volclog sso logout --profile sso-dev
```

Log out by Session:

```bash
volclog sso logout --sso-session corp
```

Logging out does not delete the SSO Session configuration, profiles, account ID, role name, or TLS runtime configuration. It also does not remove any dormant static `AccessKeyID`, `SecretAccessKey`, `SecurityToken`, or `CredRef` fields that may remain from a previous static configuration. The same dormant-field retention and cleanup guidance described in [Section 5.8](#58-log-out) applies here.

## 7. RAM Role ARN

### 7.1 When to use

- You already have a source RAM identity and need to assume another role;
- Access TLS resources in a target account;
- Want to avoid distributing the target role's long-term AK/SK to users;
- A local tool or automation task can safely provide the source credentials.

### 7.2 Prerequisites

- The source identity has `sts:AssumeRole` permission;
- The target role's trust policy allows this source identity to assume it;
- The user knows the target account ID and role name exactly;
- The target role has the required TLS permissions;
- The TLS region and endpoint have been determined.

### 7.3 Use inline source AK/SK

```bash
volclog configure set \
  --profile ram-tls-readonly \
  --mode ramrolearn \
  --account-id '<target-account-id>' \
  --role-name '<target-role-name>' \
  --ak '<source-access-key-id>' \
  --sk '<source-secret-access-key>' \
  --region cn-beijing \
  --endpoint https://tls-cn-beijing.volces.com
```

If the source identity is itself a temporary identity, also supply the source Session Token:

```bash
volclog configure set \
  --profile ram-tls-readonly \
  --mode ramrolearn \
  --account-id '<target-account-id>' \
  --role-name '<target-role-name>' \
  --ak '<source-access-key-id>' \
  --sk '<source-secret-access-key>' \
  --token '<source-session-token>' \
  --region cn-beijing \
  --endpoint https://tls-cn-beijing.volces.com
```

### 7.4 Use a credential reference

```bash
volclog configure set \
  --profile ram-tls-readonly \
  --mode ramrolearn \
  --account-id '<target-account-id>' \
  --role-name '<target-role-name>' \
  --cred-ref source-account \
  --region cn-beijing \
  --endpoint https://tls-cn-beijing.volces.com
```

### 7.5 Verify, refresh, and clean up

```bash
volclog --profile ram-tls-readonly doctor
volclog --profile ram-tls-readonly doctor --online
```

Each process calls AssumeRole the first time it needs to sign, requesting a validity of 3600 seconds. The hard `ExpiresAt` is the earlier of the server-returned `ExpiredTime` and the first request start plus one hour. The obtained temporary credentials are cached only within the current process and refreshed no later than 60 seconds before that hard expiry. These lifetimes are not user-configurable CLI parameters.

After the command ends, the in-process temporary credentials disappear with the process. Delete the configuration:

```bash
volclog configure delete ram-tls-readonly
```

When AssumeRole fails, the CLI does not fall back to other static identities in the environment or profile to continue sending TLS requests.

## 8. OIDC

### 8.1 When to use

- VKE Pods using a projected ServiceAccount Token;
- CI platforms that provide an OIDC Token file;
- Workloads that assume a RAM role through OIDC federated identity;
- Do not want to distribute long-term AK/SK to the workload.

### 8.2 Prerequisites

- The OIDC identity provider has been established in the account;
- The target role's trust policy allows the corresponding OIDC identity;
- The token's issuer, audience, subject, and other claims satisfy the trust conditions;
- The workload can read the token file;
- The user knows the target role TRN exactly;
- The TLS region and endpoint have been determined.

### 8.3 Configure

```bash
volclog configure set \
  --profile oidc-tls \
  --mode oidc \
  --role-trn 'trn:iam::<account-id>:role/<role-name>' \
  --oidc-token-file /var/run/secrets/oidc/token \
  --region cn-beijing \
  --endpoint https://tls-cn-beijing.volces.com
```

OIDC mode does not require AK/SK to be configured.

### 8.4 Token file requirements

`volclog` re-parses and reads the token file every time it needs to refresh STS credentials, so it supports rotation where the platform swaps the target file through a symbolic link.

The token file that is finally opened must:

- Be a regular file;
- Be readable by the current process;
- Have non-empty content;
- Contain no NUL bytes;
- Be no larger than 64 KiB.

Never write the token content into command-line arguments, logs, or diagnostic output.

### 8.5 Verify, refresh, and clean up

Offline check of the token file path and accessibility:

```bash
volclog --profile oidc-tls doctor
```

Verify that OIDC exchanges for temporary credentials and accesses TLS:

```bash
volclog --profile oidc-tls doctor --online
```

When OIDC exchanges for credentials, it requests a validity of 3660 seconds; the actual hard expiration is determined by the `Expiration` returned by the server. Temporary credentials are cached only within the current process and refreshed no later than 60 seconds before the hard expiration.

When refresh fails, the token file is unreadable, or the trust relationship does not match, the TLS request fails closed and does not try other AK/SK.

Delete the configuration:

```bash
volclog configure delete oidc-tls
```

## 9. ECS Role

### 9.1 When to use

- `volclog` runs directly on an ECS instance;
- The instance already has an instance role with TLS permissions attached;
- Do not want to store long-term AK/SK on the instance;
- The runtime environment allows access to the instance metadata service.

### 9.2 Prerequisites

- The ECS instance already has the target instance role attached;
- The user knows the role name exactly;
- The role has the target TLS resource permissions;
- The instance can reach the fixed metadata address `100.96.0.96`;
- The TLS region and endpoint have been determined.

Do not use ECS Role as a substitute for other authentication methods on an ordinary development machine or in a container without an attached role.

### 9.3 Configure

```bash
volclog configure set \
  --profile ecs-tls \
  --mode ecsrole \
  --role-name '<ecs-role-name>' \
  --region cn-beijing \
  --endpoint https://tls-cn-beijing.volces.com
```

ECS Role does not require AK/SK to be configured.

### 9.4 Verify, refresh, and clean up

Live verification must run inside the target ECS instance:

```bash
volclog --profile ecs-tls doctor
volclog --profile ecs-tls doctor --online
```

When obtaining credentials:

- Access the fixed instance metadata address;
- Obtain a new IMDSv2 Token before every credential refresh;
- The IMDSv2 Token request TTL is 21600 seconds;
- The hard expiration of the role's temporary credentials is taken from `ExpiredTime`;
- Refresh no later than 5 minutes before `ExpiredTime`;
- Temporary credentials are cached only within the current process.

If the runtime environment explicitly forbids access to instance metadata, you can set:

```bash
export VOLCENGINE_ECS_METADATA_DISABLED=true
```

After this is set, ECS Role fails closed before any network access.

Delete the configuration:

```bash
volclog configure delete ecs-tls
```

## 10. Cache, refresh, and expiry behavior

| Method | Temporary state location | Hard expiry source | Refresh boundary | Cross-process reuse |
| --- | --- | --- | --- | --- |
| Static AK/SK | Profile, secrets file, or environment variables | N/A | Not refreshed automatically | Encrypted when saved by `configure set` |
| Manual STS | Profile, secrets file, or environment variables | N/A | Not refreshed automatically | Encrypted when saved by `configure set` |
| Console Login | `login/cache/` | Cached `IssuedAt` + `ExpiresIn` | 60 seconds before hard expiry | Yes |
| SSO | `sso/cache/` | Service response (OAuth `ExpiresAt` and STS `Expiration`) | Both OAuth and STS are 60 seconds before hard expiry | Yes |
| RAM Role ARN | Current process memory | Earlier of server `ExpiredTime` and request start + 1 hour | 60 seconds before hard expiry | No |
| OIDC | Current process memory | Server `Expiration` (3660 seconds requested) | 60 seconds before hard expiry | No |
| ECS Role | Current process memory | Server `ExpiredTime` | 5 minutes before `ExpiredTime` | No |

Hard expiry values for Console Login, SSO, RAM Role ARN, OIDC, and ECS Role are determined by the issuing service or the server response; they are not exposed as user-configurable CLI TTL parameters.

### 10.1 State root and cache directories

Default state directory:

```text
~/.volclog/
├── config.json
├── login/
│   └── cache/
└── sso/
    └── cache/
```

`volclog` manages this state independently. Do not manually copy or reuse authentication caches from other tools or state directories; cache file naming and lifecycle are internal to `volclog`.

The default state root is `~/.volclog` for `volclog` and `~/.volclog-human` for `volclog-human`. If `VOLCLOG_CONFIG` is set, the state root is the directory containing that configuration file.

You can override the cache directories separately:

```bash
export VOLCLOG_LOGIN_CACHE_DIRECTORY=/secure/path/login-cache
export VOLCLOG_SSO_CACHE_DIRECTORY=/secure/path/sso-cache
```

On Unix, the state root and cache directories are created with `0700` permissions, and cache and configuration files are written with `0600` permissions. Saved AK/SK and manual STS are encrypted on write. See [Configuration](3-Configuration.md#35-encrypt-saved-credentials-and-migrate-an-existing-configuration) for the key location and how to encrypt an existing plaintext config. Keep credential files and key material out of version control.

### 10.2 Fail closed

SSO, Console Login, RAM Role ARN, OIDC, and ECS Role all follow fail-closed behavior:

- When the selected provider cannot obtain valid credentials, no TLS request is sent;
- It does not automatically switch to environment AK/SK;
- It does not use static fields retained in the profile but not selected by the current mode;
- When refresh fails after the expiry boundary is reached, it does not continue returning stale credentials.

This prevents quietly using another identity to access TLS when there is a configuration error.

### 10.3 `disable-ssl`

RAM Role ARN and OIDC support `--disable-ssl=true`, but this option makes STS authentication requests use HTTP. To use it, append `--disable-ssl=true` to the corresponding complete `configure set` command.

It does not change the protocol of the TLS business endpoint itself. When enabled, authentication material may be transmitted over a plaintext network; unless you are in an explicitly controlled trusted network, do not use it.

The default is HTTPS.

## 11. Troubleshooting

### 11.1 `profile not found`

Check the profile name and current selection:

```bash
volclog configure list
volclog configure show --profile NAME
volclog configure use NAME
```

### 11.2 Missing region or endpoint

Every profile should store an explicit TLS region and endpoint. Workload modes should write them during `configure set`; if a legacy dynamic-login profile is missing either field, persist both so later commands do not depend on temporary environment variables:

```bash
volclog configure set --profile NAME \
  --region cn-beijing \
  --endpoint https://tls-cn-beijing.volces.com
```

### 11.3 `ReauthRequired`

For protected Console Login cache failures, offline `doctor` reports `credentials.cache_state` and `credentials.cache_action`. For `legacy_plaintext`, sign in with the existing profile to upgrade the session. For `key_missing` or `cache_invalid`, log out of the affected profile, then sign in again. For `key_locked` or `key_unavailable`, follow the hint to unlock the Keychain, authorize the current executable, or check the Linux key file permissions.

Console Login:

```bash
volclog login \
  --profile NAME \
  --region cn-beijing \
  --endpoint https://tls-cn-beijing.volces.com
```

SSO:

```bash
volclog configure set --profile NAME \
  --region cn-beijing \
  --endpoint https://tls-cn-beijing.volces.com
volclog sso login --profile NAME
```

Workload modes cannot be recovered through interactive login. Fix the source credentials, role trust, OIDC Token, or ECS metadata access instead.

### 11.4 `401 Unauthorized`

Check first:

- Whether the static AK/SK is correct;
- Whether the manual STS triple comes from the same issuance;
- Whether the temporary credentials have expired;
- Whether the region matches the signature and the target service;
- Whether the profile actually being used is the correct one.

### 11.5 `403 Forbidden`

The authentication identity may be valid but lacks permission for the target TLS resource. Check:

- RAM user or role policies;
- AssumeRole trust policies;
- OIDC trust conditions;
- ECS instance role policies;
- The account and role selected through SSO;
- The authorization scope of the target Project, Topic, or other resource.

Do not mask permission configuration problems by retrying repeatedly.

### 11.6 RAM Role AssumeRole failure

Check the two layers of permissions separately:

1. Whether the source identity is allowed to call `sts:AssumeRole`;
2. Whether the target role trusts this source identity.

Then confirm that `account-id` and `role-name` are exactly correct, and run:

```bash
volclog --profile NAME doctor --online
```

### 11.7 OIDC Token file unavailable

Run the offline check:

```bash
volclog --profile NAME doctor
```

Confirm:

- The path points to a regular file that can be resolved;
- The current process has read permission;
- The file is non-empty and no larger than 64 KiB;
- After the platform rotates the token, the symbolic link target is still valid;
- The token claims satisfy the role trust conditions.

### 11.8 ECS metadata access failure

Confirm:

- The command is indeed running inside the target ECS instance;
- The instance already has the role configured attached;
- `VOLCENGINE_ECS_METADATA_DISABLED` is not set to `true`;
- Network policy allows access to `100.96.0.96`;
- The role name matches the role attached to the instance.

### 11.9 Offline doctor succeeds, but online doctor fails

Offline success only means the local configuration looks usable. Continue checking the online result for:

- Endpoint URL parsing;
- DNS, TCP, and TLS connectivity;
- Proxy environment;
- Credential acquisition or refresh;
- The status code and Request ID returned by the TLS service;
- Whether the current identity has `DescribeProjects` permission.

Keep the Request ID for later troubleshooting, but do not record any plaintext credentials at the same time.

## 12. Recommended acceptance flow

Each time you add or switch an authentication method, accept it in this order:

```bash
# 1. Confirm the current configuration and target profile
volclog configure show --profile NAME

# 2. Run only the local configuration check
volclog --profile NAME doctor

# 3. Verify real TLS read-only access
volclog --profile NAME doctor --online

# 4. Then run the target business command
volclog --profile NAME tool exec project.describe-projects
```

Acceptance criteria:

- The expected profile and expected auth mode are being used;
- Region and endpoint are correct;
- Valid signing credentials can be obtained;
- `doctor --online` succeeds;
- The identity has only the minimum TLS permissions required by the scenario;
- No plaintext credentials appear in logs or command output;
- After login expiry, it can be refreshed or recovered according to the corresponding method;
- When a provider fails, it does not switch to another identity.

---

[← Previous: Getting Started](1-Getting-Started.md) | [中文](2-Authentication_zh.md) | [Next: Configuration →](3-Configuration.md)

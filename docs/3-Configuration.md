# 3. Configuration

[← Previous: Authentication](2-Authentication.md) | [中文](3-Configuration_zh.md) | [Next: Usage →](4-Usage.md)

This guide covers how `volclog` resolves configuration: where files live, how profiles are selected, how `configure set` updates fields, how runtime values take precedence, and how the per-directory project config works. For provider-specific login, TTL, refresh, and logout behavior, see [Authentication](2-Authentication.md).

## 1. Configuration model and file locations

`volclog` keeps two kinds of local state: a single shared config file that holds profiles and shared credentials, and an optional per-directory project config that holds non-secret runtime defaults.

| File | Default location | Purpose | Permissions on creation |
| --- | --- | --- | --- |
| Config file | `$HOME/.volclog/config.json` for `volclog`, `$HOME/.volclog-human/config.json` for `volclog-human` | Profiles, shared credentials, SSO sessions, `current_profile` | dir `0700`, file `0600` |
| Project config | `.volclog/cli.config.json` (current working directory) | Non-secret runtime defaults for the current directory | dir `0700`, file `0600` |

The CLI requests `0700` directories and `0600` files when it creates new paths. Existing directories and files may retain their current permissions, because `MkdirAll`, `WriteFile`, and append-open do not repair an existing overly permissive mode. Inspect and tighten existing paths when needed.

The config file path can be overridden with the `VOLCLOG_CONFIG` environment variable:

```bash
VOLCLOG_CONFIG=/path/to/config.json volclog configure list
```

To keep using a configuration created by `volclog-human` 1.2.2 after upgrading, set `VOLCLOG_CONFIG` to the original file when running the human edition.

```bash
VOLCLOG_CONFIG="$HOME/.volclog/config.json" volclog-human configure list
```

Use the same path for later commands. Console Login and SSO find their default caches alongside that configuration. For separate state, configure the human edition using its own default directory.

The project config is loaded from the current working directory only. The CLI does **not** traverse parent directories looking for `.volclog/cli.config.json`; if the file is absent in the working directory, no project config is applied.

The project config must never contain credentials. If any of `access_key_id`, `secret_access_key`, `security_token`, `ak`, `sk`, or `token` appear as top-level keys, loading fails with `project config must not contain credentials`.

## 2. Profile selection and management

A profile stores one identity together with its TLS runtime configuration. Business commands select a profile in this order:

1. The explicitly supplied `--profile NAME` or `context.profile`;
2. The `current_profile` in the configuration file;
3. The profile named `default`.

### 2.1 List, show, use, and delete

```bash
volclog configure list
volclog configure list --prefix prod
volclog configure show --profile default
volclog configure use prod
volclog configure delete --profile scratch
volclog configure delete --prefix temp- --yes
```

`configure list` and `configure show` never print secrets. The access key ID is masked (for example `AKT****XYZ`); the secret access key is omitted entirely. `configure show NAME`, `configure show --profile NAME`, and `volclog --profile NAME configure show` select the named profile. Conflicting selectors or extra arguments produce an error. With no selector, the command falls back to `current_profile`, then `default`.

`configure use NAME` sets `current_profile` to `NAME`. `configure delete` removes a single profile by name, or every profile whose name starts with `--prefix` (prefix deletion requires `--yes`). After deletion, `current_profile` is adjusted if it pointed at a removed profile.

The `configure profile` subcommand group is a set of aliases:

| Alias | Equivalent |
| --- | --- |
| `configure profile add NAME [flags...]` | `configure set --profile NAME [flags...]` |
| `configure profile use NAME` | `configure use NAME` |
| `configure profile show [NAME]` | `configure show [NAME]` |
| `configure profile list [args...]` | `configure list [args...]` |
| `configure profile delete [NAME]` | `configure delete [NAME]` |

### 2.2 Verify explicitly

During verification, prefer passing `--profile` explicitly on each command rather than switching `current_profile`, so a mistaken `configure use` cannot silently change the identity of subsequent commands:

```bash
volclog --profile default doctor
volclog --profile default tool exec project.describe-projects
```

## 3. Profile fields and mode-update semantics

A profile can carry auth-mode fields (AK/SK, SSO session binding, OIDC token file, and so on) together with common runtime fields: `region`, `endpoint`, and `timeout_seconds`.

The `disable-ssl` field is not a general runtime toggle. It applies only to RAM Role ARN and OIDC STS credential-exchange requests: when `true`, those authentication materials are sent over plaintext HTTP to the fixed STS host. It does not change the TLS business endpoint scheme. Other modes (static AK/SK, SSO, Console Login, ECS Role) do not use it for their credential exchange. Avoid it on untrusted networks; see [Authentication](2-Authentication.md) for details.

### 3.1 Omitting `--mode`

For an existing profile, when the command contains only `--profile` plus one or more of `--region`, `--endpoint`, and `--timeout-seconds`, `configure set` patches only those runtime fields. It does not change the auth mode, identity fields, login binding, or credential TTL:

```bash
volclog configure set --profile NAME \
  --region cn-beijing \
  --endpoint https://tls-cn-beijing.volces.com
```

Other invocations without `--mode` take the legacy static path. That path sets the profile mode to `ak`, overwrites the standard static fields, and requires `--ak --sk` (or `--cred-ref`), `--region`, and `--endpoint`.

Because omitted flags are treated as empty, re-running `configure set` without `--token` clears any previously stored `security_token`. This path exists to preserve the original static AK/SK behavior exactly.

### 3.2 Supplying `--mode` (explicit patch path)

When `--mode` is supplied, `configure set` loads the existing profile and **patches only the flags explicitly provided**. Fields you do not mention are left untouched. Validation covers the selected mode's identity requirements; TLS region and endpoint may be supplied later through the runtime-only patch or per-command overrides. Section 5 describes target precedence for each mode.

`--mode sso` and `--mode console-login` are not accepted by `configure set`; those modes use the dedicated `login` and `configure sso` flows described in [Authentication](2-Authentication.md).

### 3.3 Dynamic providers and dormant fields

For Console Login and SSO, the dedicated flows patch the login bindings while any dormant static fields can remain in the profile. Fail-closed dynamic providers (SSO, Console Login, RAM Role ARN, OIDC, ECS Role) never use dormant static fields: when the profile mode is a provider mode, environment AK/SK are ignored and the provider is constructed from its own bindings. If the provider cannot retrieve credentials, the request fails closed rather than falling back to static AK/SK.

### 3.4 Cleanup and storage guidance

There is no field-level scrub command. To remove dormant static fields from a profile, delete and recreate the profile, or manage the config file with an approved secure configuration tool. Before deleting a shared credential reference (see section 4), confirm no other profile references it.

### 3.5 Encrypt saved credentials and migrate an existing configuration

`configure set` encrypts saved AK/SK and Session Tokens, including RAM Role ARN source credentials and keys saved with `--cred-ref`. Profile names, references, regions, and endpoints are readable in the config file. The CLI decrypts credentials when signing a request or checking credentials online. Environment variables, command-line credentials used for a single request, and `--secrets-file` are process inputs. Their contents stay outside the CLI's credential storage.

On macOS, the login Keychain holds the configuration's key in `volclog.static-credentials`. If macOS denies access after replacing an executable, update that item's access list with the current binary. Follow the [Keychain Access steps](2-Authentication.md#authorize-the-macos-executables-in-keychain-access).

Run `volclog --profile NAME doctor --online` or its human edition equivalent to verify that the current executable can use the saved credentials for a read-only TLS request. Offline `doctor` checks the presence of the configured fields.

On Linux, `volclog` uses a random key in `<resolved config path>.keys/master.key` with file mode `0600` inside a `0700` directory. Treat backups containing both the Linux key and config as credentials. On Windows, it uses DPAPI scoped to the current Windows user.

Existing plaintext profiles still work. Upgrade every CLI that shares the file before you run:

```bash
volclog configure migrate-credentials
```

Run the command with the same `VOLCLOG_CONFIG` if you use a custom file. It encrypts inline credentials and shared entries in a single update, preserving profile names, the default profile, and credential references. You can rerun it safely. Older CLI versions cannot use migrated credentials. On a different machine or after losing access to the encryption key, reconfigure with credentials from the original issuer. Migration only updates the selected config file, so any earlier backups may still contain plaintext.

## 4. Shared credential references

A profile can reference a shared credential by name with `--cred-ref`. The credential is stored once under `creds` in the config file and reused by every profile that references it. `region` and `endpoint` remain profile-specific and are not inherited from the credential.

There is no independent credential create command. To create or update a shared credential, use `--cred-ref` together with complete `--ak` and `--sk` on a profile:

```bash
volclog configure set --profile app \
  --cred-ref shared-creds \
  --ak '<access-key-id>' \
  --sk '<secret-access-key>' \
  --region cn-beijing \
  --endpoint https://tls-cn-beijing.volces.com
```

A second profile can then reuse the same credential by referencing only `--cred-ref`, supplying its own `region` and `endpoint`:

```bash
volclog configure set --profile app-backup \
  --cred-ref shared-creds \
  --region cn-shanghai \
  --endpoint https://tls-cn-shanghai.volces.com
```

When `--cred-ref` is used together with `--ak --sk`, the supplied AK/SK are written into the named credential entry (creating or updating it), and the profile stores only the reference.

To delete a shared credential:

```bash
volclog configure cred delete shared-creds
```

`configure cred delete` first checks whether any profile references the credential. If profiles still reference it, the command aborts with `credential in use by profiles: <names>` and the credential is not removed. Reassign or delete those profiles first, then delete the credential.

## 5. Runtime precedence

Runtime values depend on whether a profile is explicitly selected and whether it uses static AK/SK or a dynamic provider. Global `--region` and `--endpoint`, and `context.region` and `context.endpoint` for `tool`/`workflow`, are one-command runtime overrides and are never persisted. For either field, a non-empty global flag and context value must match or validation fails. Endpoint is never derived from region.

### 5.1 Static mode

With a non-empty explicit profile selector, the profile must exist. Its inline or referenced AK/SK and its token are used; environment credentials cannot replace or fill them. Missing AK/SK fails before a request. Region/endpoint precedence is: runtime override > profile > project default. Timeout precedence is: profile > project default > `60` seconds.

Without an explicit profile, a complete environment AK/SK pair (`VOLCENGINE_ACCESS_KEY_ID` and `VOLCENGINE_ACCESS_KEY_SECRET`) selects an environment-only identity. Region/endpoint precedence is: runtime override > environment > project default; timeout is project default > `60` seconds. If the environment pair is incomplete, the selected profile is used, with region/endpoint precedence runtime override > profile > project default and timeout profile > project default > `60` seconds. In this legacy path, the static client can fill missing AK/SK and token from the environment when a key is missing. Environment region/endpoint alone do not override the profile. Missing required region or endpoint fails resolution.

The timeout precedence above is for each HTTP request. An optional `--timeout 30s` or `context.execution.timeout` sets a separate whole-invocation budget; it has no overall default, starts when the command begins, and is not reset between pages or batches. Use a positive Go duration. Equal global and context durations may be repeated; different values conflict.

### 5.2 Dynamic provider mode

For dynamic provider modes (SSO, Console Login, RAM Role ARN, OIDC, ECS Role), identity comes from the provider; environment AK/SK and token do not replace it. With an explicit profile, region/endpoint precedence is runtime override > profile > project default, ignoring environment targets. Without an explicit profile, it is runtime override > environment region/endpoint > profile > project default.

In `mode=ve`, the VE SDK selects the credential profile. TLS region and endpoint use runtime overrides first, followed by the TLS profile and project defaults. [Reuse VE credentials](2-Authentication.md#23-reuse-ve-credentials)

Per-request HTTP timeout precedence is: profile > project default > `60` seconds. The optional whole-invocation `--timeout` / `context.execution.timeout` budget is independent of that HTTP timeout.

### 5.3 Runtime selector conflicts

An explicit selector is optional. With none, profile selection falls back to `current_profile` then `default`, subject to static environment resolution above.

The conflict rules are:

- Any profile selector (global `--profile` or `context.profile`) combined with any secrets-file selector (global `--secrets-file` or `context.secrets_file`) conflicts.
- Global `--secrets-file` combined with `context.secrets_file` conflicts.
- Global `--profile` combined with `context.profile` conflicts only when the profile names differ. Repeating the same profile name in both places is accepted but redundant; avoid it for clarity.

A conflict fails with `conflicting runtime selectors` (or `conflicting profile selectors` when two different profile names are supplied).

`--secrets-file` is rejected for `login`, `logout`, `sso`, and `configure sso`, which manage their own dynamic identity.

### 5.4 Secrets file parsing and scope

`--secrets-file` reads a dotenv-style file and applies only supported `VOLCENGINE_*` assignments to the process environment:

- `VOLCENGINE_ACCESS_KEY_ID`
- `VOLCENGINE_ACCESS_KEY_SECRET`
- `VOLCENGINE_TOKEN`
- `VOLCENGINE_REGION`
- `VOLCENGINE_ENDPOINT`

Other keys are ignored. Lines starting with `#` are comments, and the `export ` prefix is accepted. The file must contain at least one supported assignment, otherwise loading fails.

Secrets file values are process-scoped. A secrets file can be prepared with restricted permissions and passed to a single command. The example below works when `$HOME/.volclog` does not exist: `umask 077` causes any newly created regular file to be `0600`, the directory is explicitly set to `0700`, and the explicit `chmod 600` ensures that rerunning the example also repairs an existing overly permissive file:

```bash
secrets_dir="$HOME/.volclog"
(
  umask 077
  mkdir -p "$secrets_dir"
  chmod 700 "$secrets_dir"
  cat > "$secrets_dir/secrets.env" <<'EOF'
VOLCENGINE_ACCESS_KEY_ID='<access-key-id>'
VOLCENGINE_ACCESS_KEY_SECRET='<secret-access-key>'
VOLCENGINE_REGION=cn-beijing
VOLCENGINE_ENDPOINT=https://tls-cn-beijing.volces.com
EOF
  chmod 600 "$secrets_dir/secrets.env"
)
volclog --secrets-file "$secrets_dir/secrets.env" doctor --online
```

The same values can also be supplied inline for a single process without a file:

```bash
VOLCENGINE_ACCESS_KEY_ID='<access-key-id>' \
VOLCENGINE_ACCESS_KEY_SECRET='<secret-access-key>' \
VOLCENGINE_REGION=cn-beijing \
VOLCENGINE_ENDPOINT=https://tls-cn-beijing.volces.com \
volclog tool exec project.describe-projects
```

## 6. Project configuration

The project config (`.volclog/cli.config.json` in the current working directory) provides non-secret runtime defaults. The project config applies only in the current working directory.

The `--output`, `--output-mode`, and `--trace-redact` global flags override their corresponding project defaults when explicitly passed. Runtime region and endpoint overrides also take precedence over their project defaults.

The fields currently consumed by the runtime are:

| Field | Applied as | Notes |
| --- | --- | --- |
| `output` | Default for `--output` | Used when `--output` is not passed |
| `output_mode` | Default for `--output-mode` | Used when `--output-mode` is not passed |
| `trace_redact` | Default for `--trace-redact` | Used when `--trace-redact` is not passed |
| `region` | Fallback default for region | Used when no applicable runtime override, environment value, or profile value supplies region |
| `endpoint` | Fallback default for endpoint | Used when no applicable runtime override, environment value, or profile value supplies endpoint |
| `timeout_seconds` | Fallback default for timeout | Used when the profile has no timeout |

`region` and `endpoint` may be present in the project config file and are consumed as fallback defaults, but `configure project set` does not expose flags to set them. `output_dir` and `hints_file` are accepted by `configure project set` and stored in the file, but the current runtime does not apply them. They can be set and inspected, but they have no effect on command execution today.

```bash
volclog configure project set --output json --output-mode stdout --trace-redact on
volclog configure project show
```

`configure project set` accepts `--output`, `--output-mode`, `--output-dir`, `--timeout-seconds`, `--trace-redact`, and `--hints-file`. It does not accept `--region` or `--endpoint`; those are profile fields managed with `configure set`.

## 7. Output and trace defaults

Output and trace are controlled by global flags. Detailed execution semantics belong in [Usage](4-Usage.md); this section lists the selectors and their defaults.

| Flag | Values | Default |
| --- | --- | --- |
| `--output` | `json`, `jsonl` (default `volclog`); `table` (`volclog-human` only) | `json` |
| `--output-mode` | `stdout`, `file` | `stdout` |
| `--output-dir` | directory path | none |
| `--output-file` | file path | none |
| `--jmes-filter` | JMESPath expression | none |
| `--trace-dir` | directory path | none (tracing off) |
| `--trace-redact` | `on` and enabled aliases | `on` |
| `--non-interactive` | boolean flag | Automatically enabled without a TTY |
| `--allow-write` | boolean flag | Disabled |
| `--timeout` | Positive Go duration, e.g. `30s` | No overall deadline |

On the default `volclog` agent path, `--output table` is rejected; use `--output json` or `--output jsonl`. The `table` format is supported only by `volclog-human` and only for specific shortcut surfaces: `project`/`topic`/`metric-topic` list and get, `index get`, and `log search`. Not every human shortcut supports table.

`--trace-redact` accepts `on`, `true`, `1`, `yes`, `enabled`, `strict`, and `default`; all enable redaction. `off`, `false`, `0`, `no`, `disabled`, and unknown values fail validation. `context.trace=false` or `context.trace.enabled=false` disables tracing even when a global `--trace-dir` is set.

Current trace writing keeps structured header and query fields to keys and bodies to hashes. The transport `error_message` field remains a separate sensitive exception: it stores the transport error string directly, which can include a URL and query values.

These global flags can be placed before the command group or, for `raw`, `tool`, `workflow`, `project`, `topic`, `metric-topic`, `index`, `log`, `host-group`, and `collector`, after the group as trailing globals. `--profile` and `--secrets-file` are leading-only and cannot be used as trailing globals.

`login`, `logout`, `sso`, and `configure sso` always emit their exact JSON result shape to stdout. `--output jsonl|table` may parse but does not change the frozen JSON shape (JSON is forced). The following are rejected before any auth side effect runs: non-`stdout` `--output-mode`, `--output-file`, `--jmes-filter`, `--trace-dir`, and `--secrets-file`. `--output-dir` alone and a valid `--trace-redact` without `--trace-dir` do not divert the frozen result and are not rejected.

Without a TTY, or with `--non-interactive`, Console Login uses device-code authorization without opening a browser. If replacing a session needs confirmation, it returns `interaction_required`; use another `--profile` or an interactive terminal. There is no `--force` override. SSO automatically selects a single account or role, but fails immediately when several candidates require a selection and none was supplied. On that failure, the transactional token is rolled back and configuration changes are not committed; a registration cache may already have been written.

## 8. Safe inspection, cleanup, and examples

### 8.1 Inspect without leaking secrets

`configure list`, `configure show`, and `doctor` never print secrets. Use them to verify configuration and credentials:

```bash
volclog configure list
volclog configure show --profile default
volclog --profile default doctor
volclog --profile default doctor --online
```

### 8.2 Cleanup boundaries

To remove a profile or a shared credential, use the dedicated delete commands. There is no broad, destructive cleanup command. Deleting a profile removes only that profile; shared credentials referenced by other profiles are untouched. Deleting a shared credential is blocked while any profile references it.

For dormant field cleanup, the boundary is the same as in [Authentication](2-Authentication.md): delete and recreate the profile, or manage the config file with an approved secure configuration tool. Do not hand-edit the config file while the CLI is running.

---

[← Previous: Authentication](2-Authentication.md) | [中文](3-Configuration_zh.md) | [Next: Usage →](4-Usage.md)

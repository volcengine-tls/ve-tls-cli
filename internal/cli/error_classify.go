package cli

import (
	"encoding/json"
	"errors"
	"os"
	"strings"

	"github.com/volcengine-tls/ve-tls-cli/internal/auth"
	"github.com/volcengine-tls/ve-tls-cli/internal/auth/console"
	"github.com/volcengine-tls/ve-tls-cli/internal/config"
	"github.com/volcengine-tls/ve-tls-cli/internal/securestore"
)

func classifyError(err error, requestID string, statusCode int, group string) (errPayload, int) {
	msg := strings.TrimSpace(err.Error())
	if payload, code, ok := classifyTypedOperationError(err, requestID, statusCode, group); ok {
		return payload, code
	}
	var skillExists *skillAlreadyExistsError
	if errors.As(err, &skillExists) {
		return errPayload{
			RequestID:  requestID,
			StatusCode: statusCode,
			Kind:       "conflict",
			Hint:       "run 'volclog skill status --dir <skills-dir>' to inspect installed skills, or 'volclog skill update --dir <skills-dir>' to update them",
		}, 2
	}
	var skillDirSymlink *skillDirSymlinkError
	if errors.As(err, &skillDirSymlink) {
		return errPayload{
			RequestID:  requestID,
			StatusCode: statusCode,
			Kind:       "filesystem",
			Hint:       "verify the symlink target and pass the real directory with --dir",
		}, 2
	}
	var contextValidation *toolContextValidationError
	if errors.As(err, &contextValidation) {
		return errPayload{
			ErrorCode:  "InvalidContext",
			RequestID:  requestID,
			StatusCode: statusCode,
			Kind:       "validation",
			Hint:       "check --context fields and runtime selector conflicts",
		}, 1
	}
	var unsupported *unsupportedFeatureError
	if errors.As(err, &unsupported) {
		return errPayload{
			RequestID:  requestID,
			StatusCode: statusCode,
			Kind:       "unsupported_feature",
			Hint:       strings.TrimSpace(unsupported.hint),
		}, 1
	}
	var removed *removedCommandError
	if errors.As(err, &removed) {
		hint := strings.TrimSpace(removed.Hint)
		if hint == "" {
			hint = "use 'volclog tool list' or 'volclog raw --method <METHOD> --path <PATH>'"
		}
		return errPayload{
			RequestID:  requestID,
			StatusCode: statusCode,
			Kind:       "usage",
			Hint:       hint,
		}, 1
	}
	if he, ok := isHTTPError(err); ok {
		kind, hint := classifyOperationHTTPError(he, frozenAuthClassification(err, group))
		return errPayload{
			RequestID:  he.requestID,
			StatusCode: he.statusCode,
			Kind:       kind,
			Hint:       hint,
		}, 2
	}
	if ue, ok := asUsageError(err); ok {
		return errPayload{Kind: "usage"}, ue.ExitCode
	}
	var loginFlowErr *safeCLIError
	if errors.As(err, &loginFlowErr) && loginFlowErr.loginFlow != "" {
		diagnostic := loginFlowErr.loginDiagnostic
		hint := "check browser callback access, or retry explicitly with 'volclog login --device-code' when loopback is unavailable"
		if loginFlowErr.loginFlow == "device-code" {
			hint = "complete device authorization, or rerun 'volclog login --device-code --no-browser' and follow the printed URL and user code"
		}
		switch diagnostic.Stage {
		case console.LoginStageSetup:
			hint = "check the local configuration and the Console sign-in endpoint in 'volclog login --help'"
		case console.LoginStageDeviceCode:
			hint = "check outbound HTTPS access to the Console sign-in endpoint and verify --login-endpoint before starting a fresh login"
		case console.LoginStageWaitForUser:
			hint = "start a fresh login in a terminal that can stay open and choose a --timeout that allows the user to authorize on the official page"
		case console.LoginStageTokenPoll:
			hint = "check HTTPS connectivity and the authorization status on the official page. Start a fresh login if the device code expired"
		case console.LoginStageTokenExchange:
			hint = "check HTTPS access to the Console sign-in endpoint and start a fresh login to obtain a new authorization code"
		case console.LoginStageTokenResponse:
			hint = "check the Console sign-in endpoint and contact support if the token response remains invalid"
		case console.LoginStageConfirmation:
			hint = "use an interactive terminal to confirm session replacement or select another --profile"
		case console.LoginStageCache:
			hint = "check the local login cache directory and write permissions"
		case console.LoginStageConfigUpdate:
			hint = "check the configuration file and its write permissions, then inspect the profile with 'volclog configure show --profile NAME'"
		}
		if diagnostic.StatusCode == 429 {
			hint = "the Console sign-in service rate limited the request. Wait before retrying and reduce concurrent login and refresh requests from the same egress IP"
		} else if diagnostic.StatusCode == 403 {
			hint = "the Console sign-in service rejected the request. " + hint + ". Include requestId when contacting support"
		}
		return errPayload{
			RequestID:  diagnostic.RequestID,
			StatusCode: diagnostic.StatusCode,
			Kind:       "auth",
			Hint:       hint,
		}, 2
	}
	// Stable outer transaction/partial-failure sentinels take priority over any
	// inner business cause. These sentinels may wrap an *auth.Error (e.g. a
	// ProtocolError from a failed revoke or config update) as their cause; if the
	// generic dynamicAuthError/auth.Error classification ran first, the
	// dedicated partial_failure/rollback kind and hint would be lost. Stable
	// outer state must win.
	if errors.Is(err, ErrSSOLogoutPartialFailure) {
		return errPayload{
			RequestID:  requestID,
			StatusCode: statusCode,
			Kind:       "partial_failure",
			Hint:       "sso local token/sts cache cleared but remote revoke or config update failed; rerun 'volclog sso logout' to retry, or inspect config with 'volclog configure show --profile <name>'",
		}, 2
	}
	if errors.Is(err, ErrSSORollbackFailure) {
		return errPayload{
			RequestID:  requestID,
			StatusCode: statusCode,
			Kind:       "auth",
			Hint:       "sso login failed and token cache rollback failed; rerun 'volclog sso login --profile <name>' to re-establish a consistent login state",
		}, 2
	}
	if errors.Is(err, ErrLogoutPartialFailure) {
		return errPayload{
			RequestID:  requestID,
			StatusCode: statusCode,
			Kind:       "partial_failure",
			Hint:       "console login cache deleted but profile binding could not be cleared; rerun logout to retry, or inspect config with 'volclog configure show --profile <name>'",
		}, 2
	}
	// Dynamic auth errors expose the profile mode through a narrow interface so
	// classification does not depend on the runtime package's concrete type.
	var dae interface{ AuthMode() string }
	if errors.As(err, &dae) {
		return errPayload{
			RequestID:  requestID,
			StatusCode: statusCode,
			Kind:       "auth",
			Hint:       dynamicReauthHint(dae.AuthMode()),
		}, 2
	}
	// Plain auth.Error (not wrapped with a mode) is still classified as
	// kind=auth so callers can detect authentication failures uniformly, but
	// without a mode-specific re-login hint.
	var authErr *auth.Error
	if errors.As(err, &authErr) {
		return errPayload{
			RequestID:  requestID,
			StatusCode: statusCode,
			Kind:       "auth",
		}, 2
	}
	var credentialHint string
	switch {
	case errors.Is(err, securestore.ErrKeyLocked):
		credentialHint = "unlock the login Keychain and authorize this executable for the volclog.static-credentials item in Keychain Access"
	case errors.Is(err, securestore.ErrKeyMissing), errors.Is(err, securestore.ErrKeyUnavailable), errors.Is(err, securestore.ErrCiphertextInvalid):
		credentialHint = "check access to the local credential encryption key or reconfigure with credentials from the original issuer"
	}
	if credentialHint != "" {
		return errPayload{
			RequestID:  requestID,
			StatusCode: statusCode,
			Kind:       "auth",
			Hint:       credentialHint,
		}, 2
	}
	if strings.HasPrefix(msg, "missing --") ||
		strings.HasPrefix(msg, "missing tool identity:") ||
		strings.HasPrefix(msg, "missing workflow identity:") ||
		strings.HasPrefix(msg, "invalid tool identity:") ||
		strings.HasPrefix(msg, "invalid workflow identity:") ||
		strings.HasPrefix(msg, "unknown tool subcommand:") ||
		strings.HasPrefix(msg, "unknown workflow subcommand:") ||
		strings.HasPrefix(msg, "unknown flag:") ||
		strings.HasPrefix(msg, "invalid --format:") ||
		strings.HasPrefix(msg, "invalid --view:") ||
		strings.HasPrefix(msg, "unknown api group:") ||
		strings.Contains(msg, "must use file://") ||
		strings.Contains(msg, "inline JSON object") ||
		strings.Contains(msg, "json must be object") ||
		strings.HasPrefix(msg, "action not found:") ||
		strings.HasPrefix(msg, "group not found:") ||
		strings.HasPrefix(msg, "unknown tool:") ||
		strings.HasPrefix(msg, "unknown workflow:") ||
		strings.HasPrefix(msg, "unexpected extra argument:") ||
		strings.HasPrefix(msg, "unexpected extra arguments for tool describe") ||
		strings.HasPrefix(msg, "--dry-run currently supports ") ||
		strings.HasPrefix(msg, "unsupported output-mode:") ||
		strings.HasPrefix(msg, "missing value for ") ||
		strings.HasPrefix(msg, "unexpected argument:") ||
		strings.HasPrefix(msg, "--output-mode ") ||
		strings.HasPrefix(msg, "--output-file is not supported for login/logout") ||
		strings.HasPrefix(msg, "--jmes-filter is not supported for login/logout") ||
		strings.HasPrefix(msg, "--trace-dir is not supported for login/logout") ||
		(strings.Contains(msg, "unknown ") && strings.Contains(msg, " command:")) {
		hint := surfaceDiscoveryHint(group)
		if strings.HasPrefix(msg, "missing --") || strings.HasPrefix(msg, "unknown flag:") {
			hint = surfaceContractHint(group)
			if flag := strings.TrimSpace(strings.TrimPrefix(msg, "unknown flag:")); isGlobalFlagName(flag) {
				hint = globalFlagPositionHint(flag, group)
			}
		} else if strings.HasPrefix(msg, "invalid --format:") || strings.HasPrefix(msg, "invalid --view:") || strings.HasPrefix(msg, "unexpected extra argument:") || strings.HasPrefix(msg, "unexpected extra arguments for tool describe") {
			hint = "run --help to inspect accepted flags and argument shape"
		} else if strings.HasPrefix(msg, "--dry-run currently supports ") {
			hint = "invalid --dry-run scope"
		} else if strings.Contains(msg, "must use file://") || strings.Contains(msg, "inline JSON object") || strings.Contains(msg, "json must be object") {
			hint = "use file://ctx.json, -, or inline JSON object with 'volclog tool exec <group.action>'; tool exec also accepts flat JSON when fields map cleanly to query/path/header/body"
		}
		if scoped := scopedHelpHint(err); scoped != "" {
			unknownFlag := strings.HasPrefix(msg, "unknown flag:")
			flag := strings.TrimSpace(strings.TrimPrefix(msg, "unknown flag:"))
			if strings.HasPrefix(msg, "missing --") ||
				strings.HasPrefix(msg, "missing value for ") ||
				strings.HasPrefix(msg, "unexpected argument:") ||
				(unknownFlag && !isGlobalFlagName(flag)) {
				hint = scoped
			}
		}
		return errPayload{
			RequestID:  requestID,
			StatusCode: statusCode,
			Kind:       "usage",
			Hint:       hint,
		}, 1
	}
	scopedValidation := scopedHelpHint(err) != "" && isScopedCommandValidation(msg)
	if strings.HasPrefix(msg, "missing required field:") ||
		strings.HasPrefix(msg, "missing required fields:") ||
		strings.HasPrefix(msg, "workflow input missing required fields:") ||
		strings.HasPrefix(msg, "flat input contains unknown fields:") ||
		strings.HasPrefix(msg, "tool exec input contains reserved context/runtime fields:") ||
		strings.Contains(msg, "must be json object") ||
		strings.Contains(msg, "jsonl line must be object") ||
		strings.Contains(msg, "json-array input must be json array") ||
		strings.Contains(msg, "unsupported log contents type") ||
		strings.HasPrefix(msg, "json: cannot unmarshal ") ||
		strings.HasPrefix(msg, "result too large for stdout;") ||
		strings.HasPrefix(msg, "--secrets-file is not supported for ") ||
		scopedValidation {
		hint := validationHint(group, msg)
		if strings.HasPrefix(msg, "tool exec input contains reserved context/runtime fields:") {
			hint = "move runtime selector, trace, execution, and contract fields into --context / context.* instead of --input"
		} else if strings.HasPrefix(msg, "result too large for stdout;") {
			hint = "rerun with --output-dir <writable-dir> to allow file_auto, or reduce stdout with --jmes-filter / execution.projection"
		}
		if scoped := scopedHelpHint(err); scoped != "" {
			hint = scoped
		}
		return errPayload{
			RequestID:  requestID,
			StatusCode: statusCode,
			Kind:       "validation",
			Hint:       hint,
		}, 1
	}
	if strings.HasPrefix(msg, "execution.page.all is not supported for tool:") ||
		strings.Contains(msg, "declares page.all support but runtime pagination metadata is unavailable") {
		return errPayload{
			RequestID:  requestID,
			StatusCode: statusCode,
			Kind:       "unsupported_feature",
			Hint:       "remove execution.page.all/--page-all, or switch to an action/workflow whose contract reports execution.supports_all=true",
		}, 1
	}
	if strings.Contains(msg, "cannot be combined with file delivery") ||
		strings.HasPrefix(msg, "--output-file is not supported for ") ||
		strings.HasPrefix(msg, "conflicting profile selectors:") ||
		strings.HasPrefix(msg, "conflicting runtime selectors:") ||
		strings.Contains(msg, "requires --output-mode file") ||
		strings.Contains(msg, "cannot be used with PageNumber") ||
		strings.Contains(msg, "cannot be used with Cursor") ||
		strings.Contains(msg, "--all cannot be used with --page-number") ||
		strings.Contains(msg, "--all cannot be used with --cursor") ||
		strings.Contains(msg, "--all cannot be combined with --profile") ||
		strings.Contains(msg, "--profile and --sso-session cannot be combined") {
		hint := "remove one of the conflicting output flags and retry"
		if strings.Contains(msg, "PageNumber") || strings.Contains(msg, "Cursor") || strings.Contains(msg, "--page-number") || strings.Contains(msg, "--cursor") {
			hint = "remove PageNumber/Cursor when execution.page.all or --page-all is enabled"
		} else if strings.HasPrefix(msg, "conflicting profile selectors:") || strings.HasPrefix(msg, "conflicting runtime selectors:") {
			hint = "use exactly one runtime selector: --profile, --secrets-file, context.profile, or context.secrets_file"
		} else if strings.Contains(msg, "--profile and --sso-session cannot be combined") {
			hint = "use exactly one selector: --profile or --sso-session"
		}
		return errPayload{
			RequestID:  requestID,
			StatusCode: statusCode,
			Kind:       "incompatible_flags",
			Hint:       hint,
		}, 1
	}
	var secretsErr *secretsFileError
	if errors.As(err, &secretsErr) {
		return errPayload{
			RequestID:  requestID,
			StatusCode: statusCode,
			Kind:       "config",
			Hint:       "check --secrets-file path/content and ensure it sets supported VOLCENGINE_* variables",
		}, 1
	}
	var pathErr *os.PathError
	if msg == "missing writable output_dir" || errors.As(err, &pathErr) {
		return errPayload{
			RequestID:  requestID,
			StatusCode: statusCode,
			Kind:       "filesystem",
			Hint:       "provide a writable --output-dir or check the local file path and permissions",
		}, 2
	}
	if strings.HasPrefix(msg, "unexpected list response") ||
		strings.HasPrefix(msg, "unexpected list field:") ||
		strings.HasPrefix(msg, "cannot infer list field for --all") ||
		strings.HasPrefix(msg, "path still contains unresolved params") {
		return errPayload{
			RequestID:  requestID,
			StatusCode: statusCode,
			Kind:       "decode",
			Hint:       "inspect response shape or rerun with --dry-run / --trace-dir to confirm the request/response contract",
		}, 3
	}
	if msg == "working directory not found" {
		return errPayload{
			RequestID:  requestID,
			StatusCode: statusCode,
			Kind:       "filesystem",
			Hint:       "check the current working directory and local filesystem permissions",
		}, 2
	}
	if strings.HasPrefix(msg, "invalid execution.projection:") {
		return errPayload{
			RequestID:  requestID,
			StatusCode: statusCode,
			Kind:       "decode",
			Hint:       "check context.execution.projection",
		}, 3
	}
	if strings.HasPrefix(msg, "filter ") || msg == "empty filter" || strings.HasPrefix(msg, "invalid --jmes-filter") || strings.HasPrefix(msg, "invalid jmes-filter expression:") {
		return errPayload{
			RequestID:  requestID,
			StatusCode: statusCode,
			Kind:       "decode",
			Hint:       "check --jmes-filter",
		}, 3
	}
	if strings.HasPrefix(msg, "profile not found:") || strings.HasPrefix(msg, "missing region") || strings.HasPrefix(msg, "missing endpoint") || strings.HasPrefix(msg, "missing access key") {
		return errPayload{
			RequestID:  requestID,
			StatusCode: statusCode,
			Kind:       "config",
			Hint:       "check env or profile config",
		}, 2
	}
	return errPayload{
		RequestID:  requestID,
		StatusCode: statusCode,
		Kind:       "unknown",
		Hint:       "inspect error.message and rerun with --dry-run or --trace-dir when you need more detail",
	}, 2
}

func surfaceDiscoveryHint(group string) string {
	switch strings.TrimSpace(group) {
	case "workflow":
		return "start with 'volclog workflow list' or inspect 'volclog workflow describe <group.command>'"
	case "tool":
		return "start with 'volclog tool list' or inspect 'volclog tool describe <group.action>'"
	default:
		return "start with 'volclog tool list' or 'volclog workflow list', then inspect the matching describe contract"
	}
}

func surfaceContractHint(group string) string {
	switch strings.TrimSpace(group) {
	case "workflow":
		return "inspect constraints with 'volclog workflow describe <group.command>' or run --help"
	case "tool":
		return "inspect constraints with 'volclog tool describe <group.action>' or run --help"
	default:
		return "inspect constraints with 'volclog tool describe <group.action>' or 'volclog workflow describe <group.command>', or run --help"
	}
}

// dynamicReauthHint returns a mode-specific diagnostic hint for the given
// dynamic auth mode. SSO/Console errors direct the user to the exact re-login
// command. Workload modes (ramrolearn/oidc/ecsrole) describe what to inspect
// locally; they never suggest volclog login/sso login and never contain role,
// TRN, token path, or credential material.
func dynamicReauthHint(mode string) string {
	switch strings.TrimSpace(mode) {
	case config.AuthModeSSO:
		return "volclog sso login --profile <name>"
	case config.AuthModeConsoleLogin:
		return "volclog login --profile <name>"
	case config.AuthModeRamRoleARN:
		return "check source credential (inline or cred_ref), account-id, role-name, trust policy, and AssumeRole permission"
	case config.AuthModeOIDC:
		return "check token file, audience/issuer, role-trn, and trust policy"
	case config.AuthModeECSRole:
		return "check attached instance role, IMDSv2 reachable and enabled"
	case config.AuthModeVE:
		return "check the selected profile and credentials in ve"
	}
	return "volclog login --profile <name>"
}

func validationHint(group string, msg string) string {
	group = strings.TrimSpace(group)
	switch {
	case strings.HasPrefix(msg, "workflow input missing required fields:"):
		return "inspect the contract with 'volclog workflow describe <group.command>' and align the JSON input/context fields"
	case strings.HasPrefix(msg, "missing required field:"),
		strings.HasPrefix(msg, "missing required fields:"),
		strings.HasPrefix(msg, "flat input contains unknown fields:"):
		return "inspect the contract with 'volclog tool describe <group.action>' and align the JSON input/context fields"
	case group == "workflow":
		return "inspect the contract with 'volclog workflow describe <group.command>' and align the JSON input/context fields"
	case group == "tool":
		return "inspect the contract with 'volclog tool describe <group.action>' and align the JSON input/context fields"
	default:
		return "inspect the contract with 'volclog tool describe <group.action>' or 'volclog workflow describe <group.command>' and align the JSON input/context fields"
	}
}

func isScopedCommandValidation(msg string) bool {
	return strings.HasPrefix(msg, "invalid --") ||
		strings.HasPrefix(msg, "unknown registration scope:") ||
		strings.HasPrefix(msg, "start URL ")
}

func httpErrorCode(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	var v struct {
		ErrorCode string `json:"ErrorCode"`
		Code      string `json:"errorCode"`
	}
	if err := json.Unmarshal(body, &v); err != nil {
		return ""
	}
	if strings.TrimSpace(v.ErrorCode) != "" {
		return strings.TrimSpace(v.ErrorCode)
	}
	return strings.TrimSpace(v.Code)
}

func globalFlagPositionHint(flag string, group string) string {
	flag = strings.TrimSpace(flag)
	group = strings.TrimSpace(group)
	usage := flag
	for _, spec := range cliGlobalFlagSpecs() {
		if strings.TrimSpace(spec.Name) == flag {
			usage = strings.TrimSpace(spec.Usage)
			break
		}
	}
	if flag == "--output-file" {
		usage = "--output-file <path>"
	}
	example := "volclog " + usage
	if group != "" {
		example += " " + group + " ..."
		return "flag " + flag + " is global and position-sensitive; move it before '" + group + "', e.g. '" + example + "'"
	}
	return "flag " + flag + " is global and position-sensitive; move it before the group, e.g. '" + example + " <group> ...'"
}

func isGlobalFlagName(flag string) bool {
	flag = strings.TrimSpace(flag)
	if flag == "" {
		return false
	}
	if flag == "--output-file" {
		return true
	}
	for _, name := range cliGlobalFlags() {
		if flag == name {
			return true
		}
	}
	return false
}

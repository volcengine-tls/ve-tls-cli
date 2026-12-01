package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/volcengine-tls/ve-tls-cli/internal/config"
)

func runCredentialCommand(t *testing.T, args ...string) []byte {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := Run(args, &stdout, &stderr); code != 0 {
		t.Fatalf("command exited %d: %s%s", code, stdout.String(), stderr.String())
	}
	return stdout.Bytes()
}

func TestConfigureUsesEditionConfigPath(t *testing.T) {
	t.Setenv("VOLCLOG_CONFIG", "")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	directory := ".volclog"
	if currentEdition() == cliEditionVolclogHuman {
		directory = ".volclog-human"
	}
	want := filepath.Join(home, directory, "config.json")
	if got, err := config.DefaultConfigPath(); err != nil || got != want {
		t.Fatalf("default config path = %q, %v; want %q", got, err, want)
	}

	override := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("VOLCLOG_CONFIG", override)
	if got, err := config.DefaultConfigPath(); err != nil || got != override {
		t.Fatalf("explicit config path = %q, %v; want %q", got, err, override)
	}
}

func TestConfigureProtectsNewCredentials(t *testing.T) {
	clearAuthTestEnv(t)
	server, requests := newCapturingServer(t)
	path := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("VOLCLOG_CONFIG", path)
	const ak = "test-protected-access-key"
	const sk = "test-protected-secret-key"
	const token = "test-protected-session-token"

	runCredentialCommand(t, "configure", "set", "--profile", "tls", "--ak", ak, "--sk", sk,
		"--token", token, "--region", "cn-beijing", "--endpoint", server.URL)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{ak, sk, token} {
		if bytes.Contains(data, []byte(secret)) {
			t.Fatal("configured credential was stored in plaintext")
		}
	}
	runCredentialCommand(t, "--profile", "tls", "raw", "--method", "GET", "--path", "/DescribeProjects")
	select {
	case request := <-requests:
		if !strings.Contains(request.authorization, "Credential="+ak+"/") ||
			request.securityToken != token {
			t.Fatal("request did not use the stored STS credentials")
		}
	default:
		t.Fatal("expected signed TLS request")
	}

	t.Run("symlink config path uses the same key", func(t *testing.T) {
		alias := filepath.Join(filepath.Dir(path), "config-link.json")
		if err := os.Symlink(path, alias); err != nil {
			t.Skipf("cannot create the configuration symlink: %v", err)
		}
		t.Setenv("VOLCLOG_CONFIG", alias)
		runCredentialCommand(t, "--profile", "tls", "doctor", "--online")
		select {
		case request := <-requests:
			if !strings.Contains(request.authorization, "Credential="+ak+"/") || request.securityToken != token {
				t.Fatal("online doctor did not use the stored STS credentials")
			}
		default:
			t.Fatal("expected a signed online doctor request")
		}
	})
}

// A shared credential must keep working when only one half is rotated.
func TestConfigureMigratesLegacyCredentials(t *testing.T) {
	clearAuthTestEnv(t)
	path := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("VOLCLOG_CONFIG", path)
	cfg := config.DefaultConfig()
	const inlineAK = "legacy-inline-access"
	const sharedAK = "legacy-shared-access"
	const sharedSK = "legacy-shared-secret"
	const token = "legacy-session-token"
	const dormantSK = "legacy-dormant-secret"
	const rotatedSK = "rotated-shared-secret"
	cfg.PutCred("shared", config.Credential{AccessKeyID: sharedAK, SecretAccessKey: sharedSK})
	cfg.PutProfile("tls", config.Profile{
		AccessKeyID: inlineAK, SecurityToken: token, CredRef: "shared",
		Mode: config.AuthModeAK, Region: "cn-beijing", Endpoint: "https://example.test",
	})
	cfg.PutProfile("ve", config.Profile{Mode: config.AuthModeVE, SecretAccessKey: dormantSK})
	cfg.CurrentProfile = "tls"
	if err := config.Save(cfg, path); err != nil {
		t.Fatal(err)
	}

	inspect := func(wantAK, wantSK string) {
		t.Helper()
		loaded, _, err := config.Load()
		if err != nil {
			t.Fatal(err)
		}
		profile, _ := loaded.GetProfile("tls")
		if profile.CredRef != "shared" || loaded.CurrentProfile != "tls" {
			t.Fatal("migration changed the profile binding")
		}
		opened, err := loaded.OpenProfileCredentials(path, "tls", profile)
		if err != nil {
			t.Fatal(err)
		}
		if opened.AccessKeyID != wantAK || opened.SecretAccessKey != wantSK || opened.SecurityToken != token {
			t.Fatal("profile did not resolve its expected credentials")
		}
	}
	inspect(inlineAK, sharedSK)
	readDisk := func() []byte {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	var result map[string]int
	if err := json.Unmarshal(runCredentialCommand(t, "configure", "migrate-credentials"), &result); err != nil {
		t.Fatal(err)
	}
	if result["migrated_profiles"] != 2 || result["migrated_shared_credentials"] != 1 {
		t.Fatalf("unexpected migration counts: %v", result)
	}
	sealed := readDisk()
	for _, secret := range []string{inlineAK, sharedAK, sharedSK, token, dormantSK} {
		if bytes.Contains(sealed, []byte(secret)) {
			t.Fatal("migration left plaintext credentials")
		}
	}
	inspect(inlineAK, sharedSK)
	runCredentialCommand(t, "configure", "migrate-credentials")
	if !bytes.Equal(sealed, readDisk()) {
		t.Fatal("repeating migration changed already encrypted credentials")
	}
	runCredentialCommand(t, "configure", "set", "--profile", "tls", "--mode", "ak", "--sk", rotatedSK)
	inspect(sharedAK, rotatedSK)
	if bytes.Contains(readDisk(), []byte(rotatedSK)) {
		t.Fatal("rotation stored a plaintext shared key")
	}
}

func TestConfigureCredentialMigrationFailurePreservesConfig(t *testing.T) {
	clearAuthTestEnv(t)
	path := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("VOLCLOG_CONFIG", path)
	cfg := config.DefaultConfig()
	cfg.PutProfile("tls", config.Profile{AccessKeyID: "legacy-ak", SecretAccessKey: "legacy-sk"})
	if err := config.Save(cfg, path); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), path+".keys"); err != nil {
		t.Skipf("cannot create the invalid key path fixture: %v", err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"configure", "migrate-credentials"}, &stdout, &stderr); code == 0 {
		t.Fatal("migration succeeded with an invalid key path")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(original, after) {
		t.Fatal("failed migration changed the configuration")
	}
}

func TestConfigureRejectsMovedCredentials(t *testing.T) {
	clearAuthTestEnv(t)
	server, requests := newCapturingServer(t)
	path := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("VOLCLOG_CONFIG", path)

	runCredentialCommand(t, "configure", "set", "--profile", "tls", "--ak", "test-ak", "--sk", "test-sk",
		"--region", "cn-beijing", "--endpoint", server.URL)
	if _, err := config.Update(path, func(cfg *config.Config) error {
		profile, _ := cfg.GetProfile("tls")
		cfg.PutProfile("moved", profile)
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	runCredentialCommand(t, "--profile", "moved", "doctor")
	runCredentialCommand(t, "--profile", "tls", "raw", "--method", "GET", "--path", "/DescribeProjects")
	select {
	case <-requests:
	default:
		t.Fatal("unselected credentials blocked the original profile")
	}

	t.Setenv("VOLCENGINE_ACCESS_KEY_ID", "test-env-ak")
	t.Setenv("VOLCENGINE_ACCESS_KEY_SECRET", "test-env-sk")
	var stdout, stderr bytes.Buffer
	code := Run([]string{"--profile", "moved", "raw", "--method", "GET", "--path", "/DescribeProjects"}, &stdout, &stderr)
	if code != 2 || !strings.Contains(stdout.String()+stderr.String(), "invalid encrypted credential data") {
		t.Fatalf("moved credentials must fail before signing a request, exit=%d", code)
	}
	select {
	case <-requests:
		t.Fatal("moved credentials sent a request")
	default:
	}

	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"configure", "set", "--profile", "moved", "--mode", "ak", "--sk", "new-test-sk"}, &stdout, &stderr); code == 0 {
		t.Fatal("partial rotation succeeded with an unreadable retained AK")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(original, after) {
		t.Fatal("failed rotation changed the configuration")
	}
}

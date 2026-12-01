package config

import (
	"fmt"
	"strings"

	"github.com/volcengine-tls/ve-tls-cli/internal/securestore"
)

const credentialFormatVersion = 1

const (
	accessKeyField = iota
	secretKeyField
	sessionTokenField
)

var credentialFields = [3]string{"access_key_id", "secret_access_key", "security_token"}

type encryptedCredentials struct {
	Version int    `json:"version"`
	AK      []byte `json:"access_key_id,omitempty"`
	SK      []byte `json:"secret_access_key,omitempty"`
	Token   []byte `json:"security_token,omitempty"`
}

func (e *encryptedCredentials) without(ak, sk, token bool) *encryptedCredentials {
	if e == nil || (!ak && !sk && !token) {
		return e
	}
	copy := *e
	if ak {
		copy.AK = nil
	}
	if sk {
		copy.SK = nil
	}
	if token {
		copy.Token = nil
	}
	if len(copy.AK) == 0 && len(copy.SK) == 0 && len(copy.Token) == 0 {
		return nil
	}
	return &copy
}

func (p *Profile) ReplaceEncryptedFields(ak, sk, token bool) {
	p.EncryptedCredentials = p.EncryptedCredentials.without(ak, sk, token)
}

func (c *Credential) ReplaceEncryptedKeys(ak, sk bool) {
	c.EncryptedCredentials = c.EncryptedCredentials.without(ak, sk, false)
}

func credentialProtector(path string) (securestore.Protector, error) {
	canonical, err := securestore.CanonicalFilePath(path)
	if err != nil {
		return nil, err
	}
	return securestore.New(canonical + ".keys").Protector(securestore.ProtectionOptions{
		Namespace: "credentials", KeychainService: "volclog.static-credentials",
	})
}

func credentialAAD(scope string, field int) []byte {
	return []byte("volclog-static-credentials\x00\x01" + scope + "\x00" + credentialFields[field])
}

func encryptCredentialFields(path, scope string, raw [3]string, previous *encryptedCredentials) (*encryptedCredentials, bool, error) {
	if raw == [3]string{} {
		return previous, false, nil
	}
	for field := range raw {
		raw[field] = strings.TrimSpace(raw[field])
	}
	if raw == [3]string{} {
		return previous, true, nil
	}
	encrypted := encryptedCredentials{Version: credentialFormatVersion}
	if previous != nil {
		encrypted = *previous
		if encrypted.Version != credentialFormatVersion {
			return nil, false, fmt.Errorf("unsupported encrypted credential version %d", encrypted.Version)
		}
	}
	protector, err := credentialProtector(path)
	if err != nil {
		return nil, false, err
	}
	targets := [3]*[]byte{&encrypted.AK, &encrypted.SK, &encrypted.Token}
	// A partial update must keep the retained credentials usable. Check them
	// before Seal can create a key for this configuration.
	for field, ciphertext := range targets {
		if raw[field] != "" || len(*ciphertext) == 0 {
			continue
		}
		data, err := protector.Open(credentialAAD(scope, field), *ciphertext)
		clear(data)
		if err != nil {
			return nil, false, err
		}
	}
	for field, plaintext := range raw {
		if plaintext == "" {
			continue
		}
		sealed, err := protector.Seal(credentialAAD(scope, field), []byte(plaintext))
		if err != nil {
			return nil, false, err
		}
		*targets[field] = sealed
	}
	return &encrypted, true, nil
}

func (c *Config) ProtectProfileCredentials(path, name string) (bool, error) {
	profile := c.Profiles[name]
	raw := [3]string{profile.AccessKeyID, profile.SecretAccessKey, profile.SecurityToken}
	encrypted, changed, err := encryptCredentialFields(path, "profile:"+name, raw, profile.EncryptedCredentials)
	if err != nil {
		return false, fmt.Errorf("encrypt credentials for profile %q: %w", name, err)
	}
	if changed {
		profile.AccessKeyID, profile.SecretAccessKey, profile.SecurityToken = "", "", ""
		profile.EncryptedCredentials = encrypted
		c.Profiles[name] = profile
	}
	return changed, nil
}

func (c *Config) ProtectNamedCredential(path, name string) (bool, error) {
	credential := c.Creds[name]
	raw := [3]string{credential.AccessKeyID, credential.SecretAccessKey, ""}
	encrypted, changed, err := encryptCredentialFields(path, "credential:"+name, raw, credential.EncryptedCredentials)
	if err != nil {
		return false, fmt.Errorf("encrypt shared credential %q: %w", name, err)
	}
	if changed {
		credential.AccessKeyID, credential.SecretAccessKey = "", ""
		credential.EncryptedCredentials = encrypted
		c.Creds[name] = credential
	}
	return changed, nil
}

// MigrateCredentials converts every plaintext record in one configuration update.
// Callers commit the updated configuration only after every record is encrypted.
func (c *Config) MigrateCredentials(path string) (profiles, shared int, err error) {
	for name := range c.Profiles {
		changed, protectErr := c.ProtectProfileCredentials(path, name)
		if protectErr != nil {
			return 0, 0, protectErr
		}
		if changed {
			profiles++
		}
	}
	for name := range c.Creds {
		changed, protectErr := c.ProtectNamedCredential(path, name)
		if protectErr != nil {
			return 0, 0, protectErr
		}
		if changed {
			shared++
		}
	}
	return profiles, shared, nil
}

type storedField struct {
	plaintext  string
	ciphertext []byte
	version    int
	scope      string
}

func (f storedField) present() bool {
	return f.plaintext != "" || len(f.ciphertext) != 0
}

type storedFields [3]storedField

func readStoredFields(raw [3]string, encrypted *encryptedCredentials, scope string) storedFields {
	var fields storedFields
	for field, value := range raw {
		fields[field] = storedField{plaintext: strings.TrimSpace(value), scope: scope}
	}
	if encrypted != nil {
		for field, data := range [3][]byte{encrypted.AK, encrypted.SK, encrypted.Token} {
			if len(data) != 0 {
				fields[field] = storedField{ciphertext: data, version: encrypted.Version, scope: scope}
			}
		}
	}
	return fields
}

func (p Profile) storedFields(name string) storedFields {
	return readStoredFields([3]string{p.AccessKeyID, p.SecretAccessKey, p.SecurityToken}, p.EncryptedCredentials, "profile:"+name)
}

func (c Credential) storedFields(name string) storedFields {
	return readStoredFields([3]string{c.AccessKeyID, c.SecretAccessKey, ""}, c.EncryptedCredentials, "credential:"+name)
}

func (fields storedFields) status(source string) CredentialStatus {
	status := buildCredentialStatus(fields[accessKeyField].plaintext, fields[secretKeyField].plaintext, fields[sessionTokenField].plaintext, source)
	status.AK = fields[accessKeyField].present()
	status.SK = fields[secretKeyField].present()
	status.Token = fields[sessionTokenField].present()
	status.Present = status.AK && status.SK
	if status.Token {
		status.Mode = "sts"
	}
	return status
}

func (p Profile) InlineCredentialStatus() CredentialStatus {
	return p.storedFields("").status("profile_inline")
}

func (c Credential) KeyStatus() CredentialStatus {
	return c.storedFields("").status("profile_cred_ref")
}

func resolveStoredFields(cfg Config, name string, profile Profile) (storedFields, string, bool) {
	fields := profile.storedFields(name)
	if ref := strings.TrimSpace(profile.CredRef); ref != "" {
		shared, ok := cfg.GetCred(ref)
		if !ok {
			return fields, "profile_cred_ref_missing", false
		}
		fallback := shared.storedFields(ref)
		for _, field := range []int{accessKeyField, secretKeyField} {
			if !fields[field].present() {
				fields[field] = fallback[field]
			}
		}
		if fields[accessKeyField].present() && fields[secretKeyField].present() {
			return fields, "profile_cred_ref", true
		}
		return fields, "profile_cred_ref_missing", true
	}
	if fields[accessKeyField].present() && fields[secretKeyField].present() {
		return fields, "profile_inline", true
	}
	return fields, "profile_missing", true
}

// ResolveProfileCredentialStatus inspects presence without opening stored secrets.
func ResolveProfileCredentialStatus(cfg Config, p Profile) CredentialStatus {
	fields, source, _ := resolveStoredFields(cfg, "", p)
	return fields.status(source)
}

// OpenProfileCredentials resolves the selected profile's credentials for signing.
func (c Config) OpenProfileCredentials(path, name string, p Profile) (Profile, error) {
	fields, _, referenceOK := resolveStoredFields(c, name, p)
	if !referenceOK {
		return Profile{}, fmt.Errorf("credential not found: %s", strings.TrimSpace(p.CredRef))
	}
	var protector securestore.Protector
	var values [3]string
	for field, stored := range fields {
		if len(stored.ciphertext) == 0 {
			values[field] = stored.plaintext
			continue
		}
		if stored.version != credentialFormatVersion {
			return Profile{}, fmt.Errorf("unsupported encrypted credential version %d", stored.version)
		}
		if protector == nil {
			var err error
			if path == "" {
				path, err = DefaultConfigPath()
				if err != nil {
					return Profile{}, err
				}
			}
			protector, err = credentialProtector(path)
			if err != nil {
				return Profile{}, err
			}
		}
		plaintext, err := protector.Open(credentialAAD(stored.scope, field), stored.ciphertext)
		if err != nil {
			return Profile{}, fmt.Errorf("decrypt credentials for %q: %w", name, err)
		}
		values[field] = strings.TrimSpace(string(plaintext))
		clear(plaintext)
	}
	p.AccessKeyID, p.SecretAccessKey, p.SecurityToken = values[0], values[1], values[2]
	p.EncryptedCredentials = nil
	return p, nil
}

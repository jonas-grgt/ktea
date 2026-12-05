package kadmin

import (
	"context"
	"encoding/base64"
	"github.com/jonas-grgt/ktea/config"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/IBM/sarama"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// isolateAWS points the AWS SDK at an empty, test-owned environment so tests
// never read the developer's own credentials. It returns the shared config
// file path, which tests may fill.
func isolateAWS(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	configFile := filepath.Join(dir, "config")
	t.Setenv("AWS_ACCESS_KEY_ID", "")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "")
	t.Setenv("AWS_SESSION_TOKEN", "")
	t.Setenv("AWS_PROFILE", "")
	t.Setenv("AWS_CONFIG_FILE", configFile)
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(dir, "credentials"))
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
	t.Setenv("AWS_REGION", "")
	t.Setenv("AWS_DEFAULT_REGION", "")
	// loaded configs are shared per profile, start every test without them
	resetAWSConfigs()
	t.Cleanup(resetAWSConfigs)
	return configFile
}

func resetAWSConfigs() {
	awsConfigsMu.Lock()
	defer awsConfigsMu.Unlock()
	awsConfigs = map[string]*awsProfileConfig{}
}

func decodeToken(t *testing.T, token *sarama.AccessToken) string {
	t.Helper()
	url, err := base64.RawURLEncoding.DecodeString(token.Token)
	require.NoError(t, err)
	return string(url)
}

func TestMSKIAM(t *testing.T) {
	t.Run("sarama config", func(t *testing.T) {
		cfg, err := ToSaramaCfg(&config.Cluster{
			SASLConfig: config.SASLConfig{
				AuthMethod: config.AuthMethodAWSMSKIAM,
				AWSRegion:  "eu-west-1",
			},
		})
		require.NoError(t, err)

		assert.True(t, cfg.Net.TLS.Enable, "MSK IAM requires TLS")
		assert.False(t, cfg.Net.TLS.Config.InsecureSkipVerify)
		assert.Nil(t, cfg.Net.TLS.Config.RootCAs, "system CAs are used")
		assert.True(t, cfg.Net.SASL.Enable)
		assert.Equal(t, sarama.SASLMechanism(sarama.SASLTypeOAuth), cfg.Net.SASL.Mechanism)
		// v1 makes sarama re-authenticate before the 15 minute token expires
		assert.Equal(t, sarama.SASLHandshakeV1, cfg.Net.SASL.Version)
		assert.Equal(t, cfg.Net.DialTimeout, cfg.Net.SASL.TokenProvider.(*mskIAMTokenProvider).timeout)
		assert.NoError(t, cfg.Validate())
	})

	t.Run("signs a token from the default credential chain", func(t *testing.T) {
		isolateAWS(t)
		t.Setenv("AWS_ACCESS_KEY_ID", "AKIDEXAMPLE")
		t.Setenv("AWS_SECRET_ACCESS_KEY", "secret")
		provider := &mskIAMTokenProvider{region: "eu-west-1", timeout: time.Second}

		token, err := provider.Token()

		require.NoError(t, err)
		url := decodeToken(t, token)
		assert.Contains(t, url, "kafka.eu-west-1.amazonaws.com")
		assert.Contains(t, url, "AKIDEXAMPLE")
	})

	t.Run("signs a token from a named profile", func(t *testing.T) {
		configFile := isolateAWS(t)
		require.NoError(t, os.WriteFile(configFile, []byte(
			"[profile dev]\naws_access_key_id = AKIDPROFILE\naws_secret_access_key = secret\n",
		), 0o600))
		provider := &mskIAMTokenProvider{region: "eu-west-1", profile: "dev", timeout: time.Second}

		token, err := provider.Token()

		require.NoError(t, err)
		assert.Contains(t, decodeToken(t, token), "AKIDPROFILE")
	})

	t.Run("ignores the settings of a disabled TLS block", func(t *testing.T) {
		cfg, err := ToSaramaCfg(&config.Cluster{
			TLSConfig: config.TLSConfig{
				Enable:     false,
				SkipVerify: true,
				CACertPath: "/does/not/exist.pem",
			},
			SASLConfig: config.SASLConfig{
				AuthMethod: config.AuthMethodAWSMSKIAM,
				AWSRegion:  "eu-west-1",
			},
		})

		require.NoError(t, err)
		assert.True(t, cfg.Net.TLS.Enable)
		assert.False(t, cfg.Net.TLS.Config.InsecureSkipVerify)
		assert.Nil(t, cfg.Net.TLS.Config.RootCAs)
	})

	t.Run("falls back to the region of the AWS profile", func(t *testing.T) {
		configFile := isolateAWS(t)
		require.NoError(t, os.WriteFile(configFile, []byte(
			"[profile dev]\nregion = eu-central-1\naws_access_key_id = AKIDPROFILE\naws_secret_access_key = secret\n",
		), 0o600))
		provider := &mskIAMTokenProvider{profile: "dev", timeout: time.Second}

		token, err := provider.Token()

		require.NoError(t, err)
		assert.Contains(t, decodeToken(t, token), "kafka.eu-central-1.amazonaws.com")
	})

	t.Run("reports a missing region", func(t *testing.T) {
		isolateAWS(t)
		t.Setenv("AWS_ACCESS_KEY_ID", "AKIDEXAMPLE")
		t.Setenv("AWS_SECRET_ACCESS_KEY", "secret")
		provider := &mskIAMTokenProvider{timeout: time.Second}

		err := provider.check()

		require.Error(t, err)
		assert.Contains(t, err.Error(), "no AWS region")
	})

	t.Run("shares credentials between clients of the same profile", func(t *testing.T) {
		isolateAWS(t)
		t.Setenv("AWS_ACCESS_KEY_ID", "AKIDFIRST")
		t.Setenv("AWS_SECRET_ACCESS_KEY", "secret")
		require.NoError(t, (&mskIAMTokenProvider{region: "eu-west-1", timeout: time.Second}).check())

		// a reload would pick up the new key
		t.Setenv("AWS_ACCESS_KEY_ID", "AKIDSECOND")
		token, err := (&mskIAMTokenProvider{region: "eu-west-1", timeout: time.Second}).Token()

		require.NoError(t, err)
		assert.Contains(t, decodeToken(t, token), "AKIDFIRST")
	})

	t.Run("a waiter gives up when its context expires", func(t *testing.T) {
		isolateAWS(t)
		loaded, err := loadAWSConfig(context.Background(), "slow")
		require.Error(t, err) // profile does not exist, but the entry now exists
		assert.Nil(t, loaded)
		awsConfigs["slow"].lock <- struct{}{} // simulate a load in progress
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
		defer cancel()

		_, err = loadAWSConfig(ctx, "slow")

		assert.ErrorIs(t, err, context.DeadlineExceeded)
	})

	t.Run("resolves credentials once", func(t *testing.T) {
		isolateAWS(t)
		t.Setenv("AWS_ACCESS_KEY_ID", "AKIDFIRST")
		t.Setenv("AWS_SECRET_ACCESS_KEY", "secret")
		provider := &mskIAMTokenProvider{region: "eu-west-1", timeout: time.Second}
		_, err := provider.Token()
		require.NoError(t, err)

		// a reload would pick up the new key
		t.Setenv("AWS_ACCESS_KEY_ID", "AKIDSECOND")
		token, err := provider.Token()

		require.NoError(t, err)
		assert.Contains(t, decodeToken(t, token), "AKIDFIRST")
	})

	t.Run("names region and profile when signing fails", func(t *testing.T) {
		isolateAWS(t)
		provider := &mskIAMTokenProvider{region: "eu-west-1", profile: "does-not-exist", timeout: time.Second}

		_, err := provider.Token()

		require.Error(t, err)
		assert.Contains(t, err.Error(), "AWS MSK IAM authentication failed")
		assert.Contains(t, err.Error(), `"eu-west-1"`)
		assert.Contains(t, err.Error(), "does-not-exist")
	})

	t.Run("connectivity check reports the credential error instead of a broker error", func(t *testing.T) {
		isolateAWS(t)
		cfg, err := ToSaramaCfg(&config.Cluster{
			BootstrapServers: []string{"localhost:1"},
			SASLConfig: config.SASLConfig{
				AuthMethod: config.AuthMethodAWSMSKIAM,
				AWSRegion:  "eu-west-1",
				AWSProfile: "does-not-exist",
			},
		})
		require.NoError(t, err)
		errChan := make(chan error, 1)
		connectedChan := make(chan bool, 1)

		doCheckConnectivity([]string{"localhost:1"}, cfg, errChan, connectedChan)

		select {
		case err := <-errChan:
			assert.Contains(t, err.Error(), "AWS MSK IAM authentication failed")
		default:
			t.Fatal("expected a connectivity error")
		}
	})
}

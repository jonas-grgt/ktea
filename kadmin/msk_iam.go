package kadmin

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/IBM/sarama"
	"github.com/aws/aws-msk-iam-sasl-signer-go/signer"
	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
)

// mskIAMTokenProvider signs SASL/OAUTHBEARER tokens for AWS MSK IAM authentication.
// Credentials come from the given profile, or from the default AWS credential chain when profile is empty.
// An empty region falls back to the region of the AWS config (profile or AWS_REGION).
type mskIAMTokenProvider struct {
	region  string
	profile string
	timeout time.Duration
}

func (p *mskIAMTokenProvider) Token() (*sarama.AccessToken, error) {
	ctx, cancel := context.WithTimeout(context.Background(), p.timeout)
	defer cancel()

	creds, region, err := p.resolve(ctx)
	if err != nil {
		return nil, p.wrap(err)
	}
	token, _, err := signer.GenerateAuthTokenFromCredentialsProvider(ctx, region, creds)
	if err != nil {
		return nil, p.wrap(err)
	}
	return &sarama.AccessToken{Token: token}, nil
}

// check resolves the region and retrieves the credentials without signing.
// The retrieved credentials are cached, so the handshakes that follow reuse them.
func (p *mskIAMTokenProvider) check() error {
	ctx, cancel := context.WithTimeout(context.Background(), p.timeout)
	defer cancel()

	creds, _, err := p.resolve(ctx)
	if err == nil {
		_, err = creds.Retrieve(ctx)
	}
	if err != nil {
		return p.wrap(err)
	}
	return nil
}

func (p *mskIAMTokenProvider) resolve(ctx context.Context) (aws.CredentialsProvider, string, error) {
	loaded, err := loadAWSConfig(ctx, p.profile)
	if err != nil {
		return nil, "", err
	}
	region := p.region
	if region == "" {
		region = loaded.region
	}
	if region == "" {
		return nil, "", errors.New("no AWS region: set awsRegion on the cluster, or a region in the AWS profile")
	}
	return loaded.credentials, region, nil
}

func (p *mskIAMTokenProvider) wrap(err error) error {
	profile := p.profile
	if profile == "" {
		profile = "default credential chain"
	}
	return fmt.Errorf("AWS MSK IAM authentication failed (region %q, profile %s): %w", p.region, profile, err)
}

// awsProfileConfig is the AWS config loaded for one profile. It is shared by
// every client using that profile, so assume-role, SSO and credential_process
// profiles are resolved once instead of per client or per broker connection.
// LoadDefaultConfig wraps the chain in an aws.CredentialsCache, which
// refreshes expiring credentials.
type awsProfileConfig struct {
	// lock is a one-slot channel rather than a mutex, so a caller waiting on a
	// slow load gives up when its own context expires.
	lock        chan struct{}
	credentials aws.CredentialsProvider
	region      string
}

var (
	awsConfigsMu sync.Mutex
	awsConfigs   = map[string]*awsProfileConfig{}
)

// loadAWSConfig returns the cached config of the profile, loading it on first
// use. A failed load is not cached, so a fix such as `aws sso login` is picked
// up by the next attempt.
func loadAWSConfig(ctx context.Context, profile string) (*awsProfileConfig, error) {
	awsConfigsMu.Lock()
	c, ok := awsConfigs[profile]
	if !ok {
		c = &awsProfileConfig{lock: make(chan struct{}, 1)}
		awsConfigs[profile] = c
	}
	awsConfigsMu.Unlock()

	select {
	case c.lock <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-c.lock }()

	if c.credentials != nil {
		return c, nil
	}
	var opts []func(*awsconfig.LoadOptions) error
	if profile != "" {
		opts = append(opts, awsconfig.WithSharedConfigProfile(profile))
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, err
	}
	c.credentials = cfg.Credentials
	c.region = cfg.Region
	return c, nil
}

// checkTokenProvider resolves the MSK IAM credentials before connecting.
// Sarama swallows token errors in its broker retry loop and only reports that
// it ran out of brokers, so this is what surfaces e.g. an expired SSO session
// to the user.
func checkTokenProvider(cfg *sarama.Config) error {
	if p, ok := cfg.Net.SASL.TokenProvider.(*mskIAMTokenProvider); ok && cfg.Net.SASL.Enable {
		return p.check()
	}
	return nil
}

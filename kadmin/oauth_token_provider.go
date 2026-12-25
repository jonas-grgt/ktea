package kadmin

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/IBM/sarama"
	"github.com/jonas-grgt/ktea/config"
)

// tokenExpiryMargin is how long before its expiry a cached token is renewed.
const tokenExpiryMargin = 30 * time.Second

// clientCredentialsTokenProvider fetches OAuth2 access tokens with the client
// credentials grant and caches them until shortly before they expire.
type clientCredentialsTokenProvider struct {
	cfg    config.SASLConfig
	client *http.Client

	mu      sync.Mutex
	token   string
	expires time.Time
}

func newClientCredentialsTokenProvider(cfg config.SASLConfig) *clientCredentialsTokenProvider {
	return &clientCredentialsTokenProvider{
		cfg:    cfg,
		client: &http.Client{Timeout: 5 * time.Second},
	}
}

func (p *clientCredentialsTokenProvider) Token() (*sarama.AccessToken, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.token != "" && time.Now().Before(p.expires.Add(-tokenExpiryMargin)) {
		return &sarama.AccessToken{Token: p.token}, nil
	}

	form := url.Values{"grant_type": {"client_credentials"}}
	if p.cfg.Scope != "" {
		form.Set("scope", p.cfg.Scope)
	}
	req, err := http.NewRequest(http.MethodPost, p.cfg.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("invalid OAuth token url: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(url.QueryEscape(p.cfg.ClientID), url.QueryEscape(p.cfg.ClientSecret))

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("unable to fetch OAuth token: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unable to fetch OAuth token: %s", resp.Status)
	}

	var body struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("unable to decode OAuth token response: %w", err)
	}
	if body.AccessToken == "" {
		return nil, fmt.Errorf("OAuth token response holds no access_token")
	}

	p.token = body.AccessToken
	p.expires = time.Now().Add(time.Duration(body.ExpiresIn) * time.Second)
	return &sarama.AccessToken{Token: p.token}, nil
}

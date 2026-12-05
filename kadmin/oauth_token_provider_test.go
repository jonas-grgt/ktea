package kadmin

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/jonas-grgt/ktea/config"
)

func TestClientCredentialsTokenProvider(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		id, secret, _ := r.BasicAuth()
		if id != "ktea" || secret != "s3cret" ||
			r.FormValue("grant_type") != "client_credentials" ||
			r.FormValue("scope") != "kafka" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"tok","expires_in":3600}`))
	}))
	defer srv.Close()

	cfg := config.SASLConfig{
		TokenURL:     srv.URL,
		ClientID:     "ktea",
		ClientSecret: "s3cret",
		Scope:        "kafka",
	}

	t.Run("fetches a token once and caches it", func(t *testing.T) {
		p := newClientCredentialsTokenProvider(cfg)
		for i := 0; i < 2; i++ {
			tok, err := p.Token()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tok.Token != "tok" {
				t.Errorf("expected token tok, got %q", tok.Token)
			}
		}
		if n := requests.Load(); n != 1 {
			t.Errorf("expected 1 token request, got %d", n)
		}
	})

	t.Run("rejected credentials fail", func(t *testing.T) {
		bad := cfg
		bad.ClientSecret = "wrong"
		if _, err := newClientCredentialsTokenProvider(bad).Token(); err == nil {
			t.Error("expected an error")
		}
	})
}

func TestToSaramaCfgOAuthBearer(t *testing.T) {
	cfg, err := ToSaramaCfg(&config.Cluster{
		SASLConfig: config.SASLConfig{AuthMethod: config.AuthMethodSASLOAuthBearer},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Net.SASL.Enable || cfg.Net.SASL.Mechanism != "OAUTHBEARER" || cfg.Net.SASL.TokenProvider == nil {
		t.Errorf("OAUTHBEARER not configured: %+v", cfg.Net.SASL)
	}
}

package sradmin

import (
	tea "charm.land/bubbletea/v2"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"github.com/jonas-grgt/ktea/config"
	"github.com/riferrei/srclient"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

type DefaultSrClient struct {
	subjectsMu   sync.Mutex
	subjectsByID map[int][]string
	client       *srclient.SchemaRegistryClient
	// httpClient and url are for the endpoints srclient does not support
	httpClient  *http.Client
	url         string
	subjects    []Subject
	mu          sync.RWMutex
	schemaCache map[int]Schema
	// timeoutOverride replaces requestTimeout when set, for tests.
	timeoutOverride time.Duration
}

type Client interface {
	SubjectDeleter
	SubjectLister
	SchemaCreator
	SchemaEvolver
	VersionLister
	SchemaFetcher
	GlobalCompatibilityLister
	LatestSchemaBySubjectFetcher
	SchemaDeleter
	// SubjectsOfSchema returns the subjects using the schema with the ID, queried once per session.
	SubjectsOfSchema(id int) ([]string, error)
}

type ConnCheckSucceededMsg struct{}

type ConnCheckErrMsg struct {
	Err error
}

// ConnChecker is a function that checks a Schema Registry connection and returns a tea.Msg.
type ConnChecker func(c *config.SchemaRegistryConfig) tea.Msg

type SchemaCreationStartedMsg struct {
	created chan bool
	err     chan error
}

type SchemaCreatedMsg struct{}

type SchemaCreationErrMsg struct {
	Err error
}

func (msg *SchemaCreationStartedMsg) AwaitCompletion() tea.Msg {
	select {
	case <-msg.created:
		return SchemaCreatedMsg{}
	case err := <-msg.err:
		return SchemaCreationErrMsg{err}
	}
}

func (s *DefaultSrClient) CreateSchema(details SubjectCreationDetails) tea.Msg {
	// buffered, so the goroutine ends also when nobody awaits its result
	createdChan := make(chan bool, 1)
	errChan := make(chan error, 1)

	go s.doCreateSchema(details, createdChan, errChan)

	return SchemaCreationStartedMsg{
		createdChan,
		errChan,
	}
}

func (s *DefaultSrClient) doCreateSchema(details SubjectCreationDetails, createdChan chan bool, errChan chan error) {
	defer func() {
		if r := recover(); r != nil {
			errChan <- recovered(r)
		}
	}()
	maybeIntroduceLatency()
	schemaType := srclient.Avro
	if details.Type == SchemaTypeProtobuf {
		schemaType = srclient.Protobuf
	}
	_, err := s.client.CreateSchema(details.Subject, details.Schema, schemaType)
	if err != nil {
		errChan <- classifyError(s.url, err)
		return
	}
	createdChan <- true
}

const maxConnsPerRegistry = 10

func createHttpClient(registry *config.SchemaRegistryConfig) *http.Client {
	auth := registry.Username + ":" + registry.Password
	authHeader := "Basic " + base64.StdEncoding.EncodeToString([]byte(auth))

	tlsConfig := &tls.Config{
		InsecureSkipVerify: registry.TLSConfig.SkipVerify,
	}

	if registry.TLSConfig.CACertPath != "" {
		caCert, err := os.ReadFile(registry.TLSConfig.CACertPath)
		if err != nil {
			panic(fmt.Sprintf("Unable to read CA cert file: %v", err))
		}
		caCertPool := x509.NewCertPool()
		if !caCertPool.AppendCertsFromPEM(caCert) {
			panic("Failed to parse CA certificate")
		}
		tlsConfig.RootCAs = caCertPool
	}

	if registry.TLSConfig.ClientCert != "" && registry.TLSConfig.ClientKey != "" {
		cert, err := tls.LoadX509KeyPair(registry.TLSConfig.ClientCert, registry.TLSConfig.ClientKey)
		if err != nil {
			panic(fmt.Sprintf("Unable to load client certificate: %v", err))
		}
		tlsConfig.Certificates = []tls.Certificate{cert}
	}

	transport := &http.Transport{
		Proxy:           http.ProxyFromEnvironment,
		TLSClientConfig: tlsConfig,
		// Listing subjects sends a few requests per subject in parallel. Cap the
		// connections so they queue instead of opening one each, and keep them
		// idle for reuse instead of reconnecting for every request.
		MaxConnsPerHost:     maxConnsPerRegistry,
		MaxIdleConnsPerHost: maxConnsPerRegistry,
		// The http client has no timeout: that would include the time a request waits for one
		// of the capped connections. These bound what happens once it has one.
		DialContext:           (&net.Dialer{Timeout: requestTimeout}).DialContext,
		TLSHandshakeTimeout:   requestTimeout,
		ResponseHeaderTimeout: requestTimeout,
	}

	client := &http.Client{
		Transport: roundTripperWithAuth{
			baseTransport: transport,
			authHeader:    authHeader,
		},
	}
	return client
}

type roundTripperWithAuth struct {
	baseTransport http.RoundTripper
	authHeader    string
}

// RoundTrip adds the Authorization header to every request
func (r roundTripperWithAuth) RoundTrip(req *http.Request) (*http.Response, error) {
	req.Header.Set("Authorization", r.authHeader)
	return r.baseTransport.RoundTrip(req)
}

func New(registryConfig *config.SchemaRegistryConfig) *DefaultSrClient {
	client := createHttpClient(registryConfig)
	return &DefaultSrClient{
		client:     srclient.NewSchemaRegistryClient(registryConfig.Url, srclient.WithClient(client)),
		httpClient: client,
		url:        strings.TrimSuffix(registryConfig.Url, "/"),
	}
}

// CloseIdleConnections lets http.Client.CloseIdleConnections reach the transport.
func (r roundTripperWithAuth) CloseIdleConnections() {
	if closer, ok := r.baseTransport.(interface{ CloseIdleConnections() }); ok {
		closer.CloseIdleConnections()
	}
}

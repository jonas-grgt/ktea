package kadmin

import (
	"crypto/sha256"
	"crypto/sha512"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/serdes"
	"github.com/jonas-grgt/ktea/sradmin"
	"os"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/log/v2"
	"github.com/IBM/sarama"
	"github.com/burdiyan/kafkautil"
	"github.com/xdg-go/scram"
)

var (
	SHA256 scram.HashGeneratorFcn = sha256.New
	SHA512 scram.HashGeneratorFcn = sha512.New
)

type XDGSCRAMClient struct {
	*scram.Client
	*scram.ClientConversation
	scram.HashGeneratorFcn
}

func (x *XDGSCRAMClient) Begin(userName, password, authzID string) (err error) {
	x.Client, err = x.HashGeneratorFcn.NewClient(userName, password, authzID)
	if err != nil {
		return err
	}
	x.ClientConversation = x.Client.NewConversation()
	return nil
}

type SaramaKafkaAdmin struct {
	client   sarama.Client
	admin    sarama.ClusterAdmin
	addrs    []string
	config   *sarama.Config
	producer sarama.SyncProducer
	sra      sradmin.Client
	// protoDecoders decode raw protobuf records, nil when none are configured
	protoDecoders *serdes.ProtobufDecoders
	// transformer applies the transformations saved for decoder rules, nil when none are configured
	transformer Transformer
	// lagFetches counts the lag fetches, to look up the partition leaders again now and then
	lagFetches atomic.Uint64
}

type ConnCheckStartedMsg struct {
	Cluster   *config.Cluster
	Connected chan bool
	Err       chan error
}

func (c *ConnCheckStartedMsg) AwaitCompletion() tea.Msg {
	select {
	case <-c.Connected:
		return ConnCheckSucceededMsg{Cluster: c.Cluster}
	case err := <-c.Err:
		return ConnCheckErrMsg{Cluster: c.Cluster, Err: err}
	}
}

// ConnCheckSucceededMsg reports that the connection to Cluster could be made.
// Cluster is the one that was checked, the UI may have moved on since.
type ConnCheckSucceededMsg struct {
	Cluster *config.Cluster
}

// ConnCheckErrMsg reports that the connection to Cluster failed.
type ConnCheckErrMsg struct {
	Cluster *config.Cluster
	Err     error
}

const netTimeout = 5 * time.Second

func ToSaramaCfg(cluster *config.Cluster) (*sarama.Config, error) {
	cfg := sarama.NewConfig()
	cfg.Producer.Return.Successes = true
	cfg.Producer.RequiredAcks = sarama.WaitForAll
	cfg.Producer.Partitioner = kafkautil.NewJVMCompatiblePartitioner
	cfg.Consumer.Offsets.Initial = sarama.OffsetOldest

	if cluster.TLSConfig.Enable {
		tlsConfig := &tls.Config{
			InsecureSkipVerify: cluster.TLSConfig.SkipVerify,
		}

		if cluster.TLSConfig.CACertPath != "" {
			caCert, err := os.ReadFile(cluster.TLSConfig.CACertPath)
			if err != nil {
				panic(fmt.Sprintf("Unable to read CA cert file: %v", err))
			}
			caCertPool := x509.NewCertPool()
			if !caCertPool.AppendCertsFromPEM(caCert) {
				panic("Failed to parse CA certificate")
			}
			tlsConfig.RootCAs = caCertPool
		}

		if cluster.TLSConfig.ClientCert != "" && cluster.TLSConfig.ClientKey != "" {
			cert, err := tls.LoadX509KeyPair(cluster.TLSConfig.ClientCert, cluster.TLSConfig.ClientKey)
			if err != nil {
				panic(fmt.Sprintf("Unable to load client certificate: %v", err))
			}
			tlsConfig.Certificates = []tls.Certificate{cert}
		}

		cfg.Net.TLS.Enable = true
		cfg.Net.TLS.Config = tlsConfig
	} else if cluster.SASLConfig.AuthMethod == config.AuthMethodAWSMSKIAM {
		// MSK IAM listeners only accept TLS, so IAM implies TLS verified
		// against the system CAs. The settings of a disabled TLS block are ignored.
		cfg.Net.TLS.Enable = true
		cfg.Net.TLS.Config = &tls.Config{}
	}

	switch cluster.SASLConfig.AuthMethod {
	case "", config.AuthMethodNone:
	case config.AuthMethodSASLPlaintext:
		cfg.Net.SASL.Enable = true
		cfg.Net.SASL.Mechanism = sarama.SASLTypePlaintext
		cfg.Net.SASL.User = cluster.SASLConfig.Username
		cfg.Net.SASL.Password = cluster.SASLConfig.Password
	case config.AuthMethodSASLSCRAMSHA256:
		cfg.Net.SASL.Enable = true
		cfg.Net.SASL.Mechanism = sarama.SASLTypeSCRAMSHA256
		cfg.Net.SASL.User = cluster.SASLConfig.Username
		cfg.Net.SASL.Password = cluster.SASLConfig.Password
		cfg.Net.SASL.SCRAMClientGeneratorFunc = func() sarama.SCRAMClient {
			return &XDGSCRAMClient{HashGeneratorFcn: SHA256}
		}
	case config.AuthMethodSASLSCRAMSHA512:
		cfg.Net.SASL.Enable = true
		cfg.Net.SASL.Mechanism = sarama.SASLTypeSCRAMSHA512
		cfg.Net.SASL.User = cluster.SASLConfig.Username
		cfg.Net.SASL.Password = cluster.SASLConfig.Password
		cfg.Net.SASL.SCRAMClientGeneratorFunc = func() sarama.SCRAMClient {
			return &XDGSCRAMClient{HashGeneratorFcn: SHA512}
		}
	case config.AuthMethodSASLOAuthBearer:
		cfg.Net.SASL.Enable = true
		cfg.Net.SASL.Mechanism = sarama.SASLTypeOAuth
		cfg.Net.SASL.TokenProvider = newClientCredentialsTokenProvider(cluster.SASLConfig)
	case config.AuthMethodAWSMSKIAM:
		cfg.Net.SASL.Enable = true
		cfg.Net.SASL.Mechanism = sarama.SASLTypeOAuth
		cfg.Net.SASL.TokenProvider = &mskIAMTokenProvider{
			region:  cluster.SASLConfig.AWSRegion,
			profile: cluster.SASLConfig.AWSProfile,
			// signing runs inside the SASL handshake, keep it within the network budget
			timeout: netTimeout,
		}
	default:
		return nil, fmt.Errorf("cluster %q has unknown authMethod %q", cluster.Name, cluster.SASLConfig.AuthMethod)
	}

	cfg.Net.DialTimeout = netTimeout
	cfg.Net.ReadTimeout = netTimeout
	cfg.Net.WriteTimeout = netTimeout

	return cfg, nil
}

func NewSaramaKadmin(cluster *config.Cluster) (Kadmin, error) {
	cfg, err := ToSaramaCfg(cluster)
	if err != nil {
		return nil, err
	}
	if err := checkTokenProvider(cfg); err != nil {
		return nil, err
	}
	client, err := sarama.NewClient(cluster.BootstrapServers, cfg)
	if err != nil {
		return nil, err
	}

	// share the client so the admin reuses its broker connections and metadata
	admin, err := sarama.NewClusterAdminFromClient(client)
	if err != nil {
		_ = client.Close()
		return nil, err
	}

	producer, err := sarama.NewSyncProducerFromClient(client)
	if err != nil {
		_ = client.Close()
		return nil, err
	}

	return &SaramaKafkaAdmin{
		client:   client,
		admin:    admin,
		addrs:    cluster.BootstrapServers,
		producer: producer,
		config:   cfg,
	}, nil
}

func CheckKafkaConnectivity(cluster *config.Cluster) tea.Msg {
	connectedChan := make(chan bool)
	errChan := make(chan error)

	cfg, err := ToSaramaCfg(cluster)
	if err != nil {
		go func() { errChan <- err }()
	} else {
		go doCheckConnectivity(cluster.BootstrapServers, cfg, errChan, connectedChan)
	}

	return ConnCheckStartedMsg{
		Cluster:   cluster,
		Connected: connectedChan,
		Err:       errChan,
	}
}

func doCheckConnectivity(servers []string, config *sarama.Config, errChan chan error, connectedChan chan bool) {
	MaybeIntroduceLatency()
	if err := checkTokenProvider(config); err != nil {
		errChan <- err
		return
	}
	c, err := sarama.NewClient(servers, config)
	if err != nil {
		errChan <- err
		return
	}
	defer func(c sarama.Client) {
		err := c.Close()
		if err != nil {
			log.Error("Unable to close connectivity check connection", err)
		}
	}(c)
	connectedChan <- true
}

// Close closes the producer and the client. The admin shares the client, so
// it needs no separate close.
func (ka *SaramaKafkaAdmin) Close() error {
	return errors.Join(ka.producer.Close(), ka.client.Close())
}

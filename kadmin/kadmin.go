package kadmin

import (
	"github.com/jonas-grgt/ktea/config"

	tea "charm.land/bubbletea/v2"
)

const (
	PlainText SASLProtocol = 0
)

const (
	TopicResourceType = 2
)

type Kadmin interface {
	TopicCreator
	TopicDeleter
	TopicLister
	Publisher
	RecordReader
	OffsetLister
	CGroupLister
	CGroupDeleter
	LagFetcher
	OffsetResetter
	ConfigUpdater
	TopicConfigLister
	SraSetter
	ProtoDecodersSetter
	TransformerSetter
	ClusterConfigLister
	BrokerConfigLister
	// Close releases the connections to the cluster.
	Close() error
}

type ConnectionDetails struct {
	BootstrapServers []string
	SASLConfig       *SASLConfig
	TLSConfig        *TLSConfig
}

type TLSConfig struct {
	Enable     bool
	SkipVerify bool
	CACertPath string
}

type SASLProtocol int

type SASLConfig struct {
	Username string
	Password string
	Protocol SASLProtocol
}

type GroupMember struct {
	MemberId   string
	ClientId   string
	ClientHost string
	// InstanceId is the group.instance.id of a static member, "" for others
	InstanceId string
}

type KAdminErrorMsg struct {
	Error error
}

type ConnErrMsg struct {
	Err error
}

type Instantiator func(cluster *config.Cluster) (Kadmin, error)

type ConnChecker func(cluster *config.Cluster) tea.Msg

func SaramaInstantiator() Instantiator {
	return func(cluster *config.Cluster) (Kadmin, error) {
		return NewSaramaKadmin(cluster)
	}
}

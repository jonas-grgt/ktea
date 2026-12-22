package kadmin

import (
	"github.com/jonas-grgt/ktea/async"
	"math"
	"sync"

	tea "charm.land/bubbletea/v2"
	"github.com/IBM/sarama"
)

const (
	ErrorValue int64 = math.MinInt64
)

type OffsetLister interface {
	ListOffsets(group string) tea.Msg
}

type TopicPartitionOffset struct {
	Topic         string
	Partition     int32
	Offset        int64
	HighWaterMark int64
	Lag           int64
}

type OffsetListingStartedMsg struct {
	Err     chan error
	Offsets chan []TopicPartitionOffset
	// Group receives the state of the group before the offsets are sent, nil when it is not looked up.
	Group chan GroupDescription
	// ReqID is set by the page that requested the listing, and copied into its result.
	ReqID async.ReqID
}

func (msg *OffsetListingStartedMsg) AwaitCompletion() tea.Msg {
	select {
	case offsets := <-msg.Offsets:
		listed := OffsetListedMsg{Offsets: offsets, ReqID: msg.ReqID}
		select {
		case listed.Group = <-msg.Group:
		default:
		}
		return listed
	case err := <-msg.Err:
		return OffsetListingErrorMsg{Err: err, ReqID: msg.ReqID}
	}
}

type OffsetListedMsg struct {
	Offsets []TopicPartitionOffset
	Group   GroupDescription
	ReqID   async.ReqID
}

type OffsetListingErrorMsg struct {
	Err   error
	ReqID async.ReqID
}

func (ka *SaramaKafkaAdmin) ListOffsets(group string) tea.Msg {
	// buffered, the listing must not block when its result is never awaited
	errChan := make(chan error, 1)
	offsets := make(chan []TopicPartitionOffset, 1)

	groupChan := make(chan GroupDescription, 1)

	go ka.doListOffsets(group, groupChan, offsets, errChan)

	return OffsetListingStartedMsg{
		Err:     errChan,
		Offsets: offsets,
		Group:   groupChan,
	}
}

func (ka *SaramaKafkaAdmin) doListOffsets(
	group string,
	groupChan chan GroupDescription,
	offsetsChan chan []TopicPartitionOffset,
	errChan chan error,
) {
	MaybeIntroduceLatency()
	listResult, err := ka.admin.ListConsumerGroupOffsets(group, nil)
	if err != nil {
		errChan <- err
		return
	}

	totalPartitions := 0
	for _, m := range listResult.Blocks {
		totalPartitions += len(m)
	}

	topicPartitionOffsets := make([]TopicPartitionOffset, 0, totalPartitions)

	var mu sync.Mutex
	var wg sync.WaitGroup

	for t, m := range listResult.Blocks {
		for p, block := range m {
			wg.Go(
				func() {
					hwm, err := ka.client.GetOffset(t, p, sarama.OffsetNewest)
					var lag int64
					if err != nil {
						hwm = ErrorValue
						lag = ErrorValue
					} else {
						lag = hwm - block.Offset
					}
					mu.Lock()
					topicPartitionOffsets = append(topicPartitionOffsets, TopicPartitionOffset{
						Topic:         t,
						Partition:     p,
						Offset:        block.Offset,
						HighWaterMark: hwm,
						Lag:           lag,
					})
					mu.Unlock()
				},
			)
		}
	}

	wg.Wait()

	// shown next to the offsets, a failure does not fail the listing
	groupChan <- ka.describeGroup(group)
	offsetsChan <- topicPartitionOffsets
}

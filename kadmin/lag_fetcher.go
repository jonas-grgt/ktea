package kadmin

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/IBM/sarama"
	"github.com/jonas-grgt/ktea/lagmon"
)

// LagFetcher looks up the lag of a consumer group for the lag monitors.
type LagFetcher interface {
	FetchLag(ctx context.Context, group, topic string) (lagmon.Lag, error)
}

// refreshMetadataEvery is the number of lag fetches after which the leaders of the partitions are looked up again.
const refreshMetadataEvery = 60

// lagFetchTimeout bounds a lag fetch, so a hung broker does not keep a poll busy for long.
const lagFetchTimeout = 15 * time.Second

const (
	// uncommittedOffset marks a partition without a committed offset.
	uncommittedOffset int64 = -1
	// unknownOffset marks a partition whose committed offset could not be fetched.
	unknownOffset int64 = -2
)

// partitionOffsets are offsets by topic and partition.
type partitionOffsets map[string]map[int32]int64

func (o partitionOffsets) set(topic string, partition int32, offset int64) {
	if o[topic] == nil {
		o[topic] = make(map[int32]int64)
	}
	o[topic][partition] = offset
}

// FetchLag looks up the lag of group, of only topic when it is not "".
// It costs one offset fetch of the group and one offset request per broker leading a partition of it,
// unlike ListOffsets that asks the end offset of each partition apart.
func (ka *SaramaKafkaAdmin) FetchLag(ctx context.Context, group, topic string) (lagmon.Lag, error) {
	ctx, cancel := context.WithTimeout(ctx, lagFetchTimeout)
	defer cancel()

	var partitions map[string][]int32
	if topic != "" {
		ps, err := ka.client.Partitions(topic)
		if err != nil {
			return lagmon.Lag{}, err
		}
		// asked explicitly, partitions without a committed offset are listed with -1
		partitions = map[string][]int32{topic: ps}
	}
	resp, err := ka.admin.ListConsumerGroupOffsets(group, partitions)
	if err != nil {
		return lagmon.Lag{}, err
	}
	if resp.Err != sarama.ErrNoError {
		return lagmon.Lag{}, resp.Err
	}
	committed := partitionOffsets{}
	for t, blocks := range resp.Blocks {
		for p, block := range blocks {
			offset := block.Offset
			if block.Err != sarama.ErrNoError {
				// e.g. the coordinator is loading or moving, the lag of the partition is not known
				offset = unknownOffset
			}
			committed.set(t, p, offset)
		}
	}
	if topic == "" {
		// without partitions the group's offsets only list partitions with a committed offset
		descriptions, err := ka.admin.DescribeConsumerGroups([]string{group})
		if err != nil {
			return lagmon.Lag{}, err
		}
		for _, d := range descriptions {
			if d.Err != sarama.ErrNoError {
				return lagmon.Lag{}, d.Err
			}
			addAssigned(committed, d)
		}
	}
	if err := ctx.Err(); err != nil {
		return lagmon.Lag{}, err
	}

	if ka.lagFetches.Add(1)%refreshMetadataEvery == 0 {
		ka.refreshMetadata(committed)
	}
	ends, err := ka.endOffsets(ctx, committed)
	if err != nil {
		return lagmon.Lag{}, err
	}
	return computeLag(committed, ends, topic), nil
}

// addAssigned adds the partitions assigned to the members of the group that have no committed offset yet.
// A member whose assignment cannot be decoded is skipped, its partitions are then not counted.
func addAssigned(committed partitionOffsets, group *sarama.GroupDescription) {
	for _, member := range group.Members {
		assignment, err := member.GetMemberAssignment()
		if err != nil || assignment == nil {
			continue
		}
		for t, ps := range assignment.Topics {
			for _, p := range ps {
				if _, ok := committed[t][p]; !ok {
					committed.set(t, p, uncommittedOffset)
				}
			}
		}
	}
}

// endOffsets returns the end offsets of the partitions, asking each leading broker once.
// A partition whose end offset is not found is left out, its leader is looked up again for the next fetch.
// It returns when ctx is done, the requests in progress then end by themselves at the latest after the network timeout.
func (ka *SaramaKafkaAdmin) endOffsets(ctx context.Context, partitions partitionOffsets) (partitionOffsets, error) {
	requests := map[*sarama.Broker]*sarama.OffsetRequest{}
	led := map[*sarama.Broker]partitionOffsets{}
	stale := partitionOffsets{}
	for t, ps := range partitions {
		for p, offset := range ps {
			if offset < 0 {
				// uncommitted has no lag, unknown is reported as partial
				continue
			}
			broker, err := ka.client.Leader(t, p)
			if err != nil {
				stale.set(t, p, 0)
				continue
			}
			if requests[broker] == nil {
				requests[broker] = sarama.NewOffsetRequest(ka.config.Version)
				led[broker] = partitionOffsets{}
			}
			requests[broker].AddBlock(t, p, sarama.OffsetNewest, 1)
			led[broker].set(t, p, 0)
		}
	}

	ends := partitionOffsets{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	var errs []error
	var panicked bool
	for broker, request := range requests {
		wg.Go(func() {
			// a panic here would not reach the recovery of the monitor, it fails the fetch instead
			defer func() {
				if p := recover(); p != nil {
					mu.Lock()
					defer mu.Unlock()
					errs = append(errs, fmt.Errorf("fetching the end offsets failed: %v", p))
					panicked = true
				}
			}()
			resp, err := broker.GetAvailableOffsets(request)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs = append(errs, err)
				for t, ps := range led[broker] {
					for p := range ps {
						stale.set(t, p, 0)
					}
				}
				return
			}
			for t, blocks := range resp.Blocks {
				for p, block := range blocks {
					if block.Err != sarama.ErrNoError || len(block.Offsets) != 1 {
						stale.set(t, p, 0)
						continue
					}
					ends.set(t, p, block.Offsets[0])
				}
			}
		})
	}
	waited := make(chan struct{})
	go func() {
		wg.Wait()
		close(waited)
	}()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-waited:
	}

	if len(stale) > 0 {
		ka.refreshMetadata(stale)
	}
	// without a single end offset there is no lag to show
	if len(errs) > 0 && (panicked || len(ends) == 0) {
		return nil, errors.Join(errs...)
	}
	return ends, nil
}

func (ka *SaramaKafkaAdmin) refreshMetadata(partitions partitionOffsets) {
	topics := make([]string, 0, len(partitions))
	for t := range partitions {
		topics = append(topics, t)
	}
	// a failure shows as missing end offsets on the next fetch
	_ = ka.client.RefreshMetadata(topics...)
}

// computeLag sums the lag of the partitions, of only topic when it is not "".
// The lag of a partition is its end offset minus the committed offset, never below 0.
// A partition without a committed offset is counted as uncommitted.
// One whose committed offset is unknown, or without an end offset, makes the lag partial.
func computeLag(committed, ends partitionOffsets, topic string) lagmon.Lag {
	lag := lagmon.Lag{ByTopic: map[string]int64{}}
	for t, ps := range committed {
		if topic != "" && t != topic {
			continue
		}
		lag.ByTopic[t] += 0
		for p, offset := range ps {
			if offset == unknownOffset {
				lag.Partial = true
				continue
			}
			if offset < 0 {
				lag.Uncommitted++
				continue
			}
			end, ok := ends[t][p]
			if !ok {
				lag.Partial = true
				continue
			}
			l := max(0, end-offset)
			lag.ByTopic[t] += l
			lag.Total += l
		}
	}
	return lag
}

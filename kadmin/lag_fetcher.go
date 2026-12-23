package kadmin

import (
	"context"
	"errors"
	"sync"

	"github.com/IBM/sarama"
	"github.com/jonas-grgt/ktea/lagmon"
)

// LagFetcher looks up the lag of a consumer group for the lag monitors.
type LagFetcher interface {
	FetchLag(ctx context.Context, group, topic string) (lagmon.Lag, error)
}

// refreshMetadataEvery is the number of lag fetches after which the leaders of the partitions are looked up again.
const refreshMetadataEvery = 60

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
				offset = -1
			}
			committed.set(t, p, offset)
		}
	}
	if err := ctx.Err(); err != nil {
		return lagmon.Lag{}, err
	}

	if ka.lagFetches.Add(1)%refreshMetadataEvery == 0 {
		ka.refreshMetadata(committed)
	}
	ends, err := ka.endOffsets(committed)
	if err != nil {
		return lagmon.Lag{}, err
	}
	return computeLag(committed, ends, topic), nil
}

// endOffsets returns the end offsets of the partitions, asking each leading broker once.
// A partition whose end offset is not found is left out, its leader is looked up again for the next fetch.
func (ka *SaramaKafkaAdmin) endOffsets(partitions partitionOffsets) (partitionOffsets, error) {
	requests := map[*sarama.Broker]*sarama.OffsetRequest{}
	led := map[*sarama.Broker]partitionOffsets{}
	stale := partitionOffsets{}
	for t, ps := range partitions {
		for p, offset := range ps {
			if offset < 0 {
				// uncommitted, it has no lag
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
	for broker, request := range requests {
		wg.Go(func() {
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
	wg.Wait()

	if len(stale) > 0 {
		ka.refreshMetadata(stale)
	}
	// without a single end offset there is no lag to show
	if len(errs) > 0 && len(ends) == 0 {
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
// A partition without a committed offset (-1) is counted as uncommitted, one without an end offset makes the lag partial.
func computeLag(committed, ends partitionOffsets, topic string) lagmon.Lag {
	lag := lagmon.Lag{ByTopic: map[string]int64{}}
	for t, ps := range committed {
		if topic != "" && t != topic {
			continue
		}
		lag.ByTopic[t] += 0
		for p, offset := range ps {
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

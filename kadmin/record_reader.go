package kadmin

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"errors"
	"github.com/jonas-grgt/ktea/serdes"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"charm.land/log/v2"

	tea "charm.land/bubbletea/v2"
	"github.com/IBM/sarama"
)

type FilterType string

// Matches reports whether a record satisfies every criterion set on the filter.
func (f *Filter) Matches(key, value string, headers []Header) bool {
	if f == nil {
		return true
	}
	if f.Term != "" {
		term := strings.ToLower(f.Term)
		if !strings.Contains(strings.ToLower(key), term) &&
			!strings.Contains(strings.ToLower(value), term) {
			return false
		}
	}
	return f.KeyFilter.matches(key, f.KeySearchTerm) &&
		f.ValueFilter.matches(value, f.ValueSearchTerm) &&
		f.matchesHeaders(headers)
}

// matchesHeaders reports whether the key or value of any header satisfies the header criterion.
func (f *Filter) matchesHeaders(headers []Header) bool {
	if f.HeaderSearchTerm == "" {
		return true
	}
	return slices.ContainsFunc(headers, func(h Header) bool {
		return f.HeaderFilter.matches(h.Key, f.HeaderSearchTerm) ||
			f.HeaderFilter.matches(h.Value.String(), f.HeaderSearchTerm)
	})
}

func (t FilterType) matches(value, term string) bool {
	switch t {
	case ContainsFilterType:
		return strings.Contains(value, term)
	case StartsWithFilterType:
		return strings.HasPrefix(value, term)
	case GlobFilterType:
		return globMatch([]rune(strings.ToLower(value)), []rune(strings.ToLower(term)))
	default:
		return true
	}
}

// globMatch reports whether value matches the whole pattern, where * matches any
// run of characters and ? matches a single one. Unlike path.Match, * also matches /.
func globMatch(value, pattern []rune) bool {
	v, p := 0, 0
	// position of the last * in the pattern and the value position it was tried at
	star, retry := -1, 0
	for v < len(value) {
		switch {
		case p < len(pattern) && (pattern[p] == '?' || pattern[p] == value[v]):
			v++
			p++
		case p < len(pattern) && pattern[p] == '*':
			star, retry = p, v
			p++
		case star >= 0:
			// let the last * swallow one more character
			retry++
			v, p = retry, star+1
		default:
			return false
		}
	}
	for p < len(pattern) && pattern[p] == '*' {
		p++
	}
	return p == len(pattern)
}

const (
	ContainsFilterType   FilterType = "contains"
	StartsWithFilterType FilterType = "starts with"
	// GlobFilterType matches the whole value against a pattern with * and ?, ignoring case.
	GlobFilterType FilterType = "matches"
	NoFilterType   FilterType = "none"
)

type StartPoint int64

// idleConsumptionTimeout is how long a partition may go without delivering a message
// before checking whether all available records have been consumed.
var idleConsumptionTimeout = 2 * time.Second

const (
	Beginning StartPoint = iota
	MostRecent
	Today
	Yesterday
	Last7Days
	Live
)

func (p *StartPoint) time() int64 {
	switch *p {
	case Beginning, MostRecent, Live:
		return sarama.OffsetOldest
	case Today:
		t := time.Now()
		startOfDay := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
		return startOfDay.UnixMilli()
	case Yesterday:
		t := time.Now().AddDate(0, 0, -1)
		startOfDay := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
		return startOfDay.UnixMilli()
	case Last7Days:
		t := time.Now().AddDate(0, 0, -7)
		startOfDay := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
		return startOfDay.UnixMilli()
	}

	return int64(*p)
}

type RecordReader interface {
	ReadRecords(ctx context.Context, rd ReadDetails) tea.Msg
}

type ReadingStartedMsg struct {
	ConsumerRecord chan ConsumerRecord
	EmptyTopic     chan bool
	// NoRecordsFound indicates that there are no records in any of the selected partitions
	// for the given filter criteria.
	NoRecordsFound chan bool
	Err            chan error
	CancelFunc     context.CancelFunc
	// Scanned counts the records read so far, matching or not
	Scanned *atomic.Int64
}

func (m *ReadingStartedMsg) AwaitRecord() tea.Msg {
	select {
	case record, ok := <-m.ConsumerRecord:
		if !ok {
			return ConsumptionEndedMsg{source: m.ConsumerRecord}
		}

		return ConsumerRecordReceived{
			Records:        []ConsumerRecord{record},
			consumerRecord: m.ConsumerRecord,
			emptyTopic:     m.EmptyTopic,
			noRecordsFound: m.NoRecordsFound,
			err:            m.Err,
			cancelFunc:     m.CancelFunc,
		}
	case empty := <-m.EmptyTopic:
		if empty {
			return EmptyTopicMsg{source: m.ConsumerRecord}
		}
		return nil
	case noRecords := <-m.NoRecordsFound:
		if noRecords {
			return NoRecordsFound{
				consumerRecord: m.ConsumerRecord,
				emptyTopic:     m.EmptyTopic,
				noRecordsFound: m.NoRecordsFound,
				err:            m.Err,
				cancelFunc:     m.CancelFunc,
			}
		}
		return nil
	case err := <-m.Err:
		return ReadingErrorMsg{Err: err, source: m.ConsumerRecord}
	}
}

// shutdown signals the end of the consumption by closing the record channel.
// The other channels are deliberately left open, as a closed channel is always
// ready in a select and would race with the closed record channel.
func (m *ReadingStartedMsg) shutdown() {
	m.CancelFunc()
	close(m.ConsumerRecord)
}

type ConsumerRecordReceived struct {
	Records        []ConsumerRecord
	consumerRecord chan ConsumerRecord
	emptyTopic     chan bool
	noRecordsFound chan bool
	err            chan error
	cancelFunc     context.CancelFunc
}

func (m *ConsumerRecordReceived) AwaitNextRecord() tea.Msg {
	log.Debug("awaiting next record")
	select {
	case record, ok := <-m.consumerRecord:
		if !ok {
			return ConsumptionEndedMsg{source: m.consumerRecord}
		}

		records := []ConsumerRecord{record}
		timeout := time.After(50 * time.Millisecond)
		for {
			select {
			case r, ok := <-m.consumerRecord:
				if !ok {
					// consumption ended, the next await reports it
					return ConsumerRecordReceived{
						Records:        records,
						consumerRecord: m.consumerRecord,
						emptyTopic:     m.emptyTopic,
						noRecordsFound: m.noRecordsFound,
						err:            m.err,
						cancelFunc:     m.cancelFunc,
					}
				}
				records = append(records, r)
			case <-timeout:
				return ConsumerRecordReceived{
					Records:        records,
					consumerRecord: m.consumerRecord,
					emptyTopic:     m.emptyTopic,
					noRecordsFound: m.noRecordsFound,
					err:            m.err,
					cancelFunc:     m.cancelFunc,
				}
			}
		}

	case emptyTopic := <-m.emptyTopic:
		if emptyTopic {
			return EmptyTopicMsg{source: m.consumerRecord}
		}
		return nil
	case err := <-m.err:
		return ReadingErrorMsg{Err: err, source: m.consumerRecord}
	}
}

type EmptyTopicMsg struct {
	source chan ConsumerRecord
}

// ReadingErrorMsg reports that reading records failed.
type ReadingErrorMsg struct {
	Err    error
	source chan ConsumerRecord
}

type NoRecordsFound struct {
	consumerRecord chan ConsumerRecord
	emptyTopic     chan bool
	noRecordsFound chan bool
	err            chan error
	cancelFunc     context.CancelFunc
}

type ConsumptionEndedMsg struct {
	source chan ConsumerRecord
}

// Source identifies the consumption a message belongs to. It is nil for
// messages not tied to a specific consumption.
func (m ConsumptionEndedMsg) Source() chan ConsumerRecord { return m.source }

func (m ConsumerRecordReceived) Source() chan ConsumerRecord { return m.consumerRecord }

func (m *ReadingStartedMsg) Source() chan ConsumerRecord { return m.ConsumerRecord }

func (m EmptyTopicMsg) Source() chan ConsumerRecord { return m.source }

func (m NoRecordsFound) Source() chan ConsumerRecord { return m.consumerRecord }

func (m ReadingErrorMsg) Source() chan ConsumerRecord { return m.source }

type Filter struct {
	// Term matches records whose key or value contains it, ignoring case.
	Term            string
	KeyFilter       FilterType
	KeySearchTerm   string
	ValueFilter     FilterType
	ValueSearchTerm string
	// HeaderFilter matches the key and the value of the headers, a record needs one header that satisfies it.
	HeaderFilter     FilterType
	HeaderSearchTerm string
}

type ReadDetails struct {
	TopicName       string
	PartitionToRead []int
	StartPoint      StartPoint
	Limit           int
	Filter          *Filter
}

// limit is the maximum number of records to return, DefaultLimit when no limit is set.
// Unless the limit is Unlimited, it also bounds the number of records read.
func (rd ReadDetails) limit() int64 {
	if rd.Limit == Unlimited {
		return MaxMatches
	}
	if rd.Limit <= 0 {
		return DefaultLimit
	}
	return int64(rd.Limit)
}

// DefaultLimit is the number of records read by default.
const DefaultLimit = 500

const (
	// Unlimited as limit reads forward from the start point to the end of the partitions,
	// keeping only the matching records, at most MaxMatches of them.
	Unlimited = -1
	// MaxMatches bounds the records kept in memory by an Unlimited read.
	MaxMatches = 5000
)

type HeaderValue struct {
	data []byte
}

func NewDefaultReadDetails(topic *ListedTopic) ReadDetails {
	return ReadDetails{
		TopicName:       topic.Name,
		PartitionToRead: topic.Partitions(),
		StartPoint:      MostRecent,
		Limit:           DefaultLimit,
		Filter:          &Filter{},
	}
}

func NewHeaderValue(data string) HeaderValue {
	return HeaderValue{[]byte(data)}
}

// Bytes returns the raw header value.
func (v HeaderValue) Bytes() []byte {
	return v.data
}

func (v HeaderValue) String() string {
	if utf8.Valid(v.data) {
		return string(v.data)
	}

	if len(v.data) >= 4 {
		var int32Val int32
		err := binary.Read(bytes.NewReader(v.data), binary.BigEndian, &int32Val)
		if err == nil {
			return string(int32Val)
		}
	}
	if len(v.data) >= 8 {
		var int64Val int64
		err := binary.Read(bytes.NewReader(v.data), binary.BigEndian, &int64Val)
		if err == nil {
			return strconv.FormatInt(int64Val, 10)
		}
	}

	if len(v.data) >= 4 {
		var float32Val float32
		err := binary.Read(bytes.NewReader(v.data), binary.BigEndian, &float32Val)
		if err == nil {
			return strconv.FormatFloat(float64(float32Val), 'f', -1, 32)
		}
	}
	if len(v.data) >= 8 {
		var float64Val float64
		err := binary.Read(bytes.NewReader(v.data), binary.BigEndian, &float64Val)
		if err == nil {
			return strconv.FormatFloat(float64Val, 'f', -1, 64)
		}
	}

	return string(v.data)
}

type Header struct {
	Key   string
	Value HeaderValue
}

type ConsumerRecord struct {
	Key     string
	Payload serdes.DesData
	// RawValue is the record value as consumed, used to decode the record again
	RawValue  []byte
	Err       error
	Partition int64
	Offset    int64
	Headers   []Header
	Timestamp time.Time
	// protobuf reports whether the record was handled by the protobuf decoders
	protobuf bool
}

// Size is the number of bytes of the key, value and headers as consumed, without the overhead
// of the Kafka protocol and regardless of compression.
func (r *ConsumerRecord) Size() int {
	size := len(r.Key) + len(r.RawValue)
	for _, header := range r.Headers {
		size += len(header.Key) + len(header.Value.data)
	}
	return size
}

// RedecodeProtobuf decodes the record again with the given protobuf decoders, as needed after
// their configuration changed. Records not handled by the decoders keep their payload, unless
// they were handled by them before, then they fall back to plain text.
func (record ConsumerRecord) RedecodeProtobuf(decoders *serdes.ProtobufDecoders, topic string) ConsumerRecord {
	data, handled, err := decoders.Decode(topic, serdesHeaders(record.Headers), record.RawValue)
	switch {
	case handled:
		record.Payload, record.Err, record.protobuf = data, err, true
	case record.protobuf:
		record.Payload, record.Err, record.protobuf = serdes.DesData{Value: string(record.RawValue)}, nil, false
	}
	return record
}

func serdesHeaders(headers []Header) []serdes.Header {
	result := make([]serdes.Header, 0, len(headers))
	for _, h := range headers {
		result = append(result, serdes.Header{Key: h.Key, Value: h.Value.data})
	}
	return result
}

func (record *ConsumerRecord) PayloadType() string {
	if record.Payload.MessageType == serdes.RawMessageType {
		return "Protobuf (raw)"
	}
	if record.Payload.MessageType != "" {
		return "Protobuf"
	}

	// schema is not empty, so it's Avro
	if record.Payload.Schema != "" {
		return "Avro"
	}

	// value is empty, so it's plain text'
	value := strings.TrimSpace(record.Payload.Value)
	if value == "" {
		return "Plain Text"
	}

	// value is a valid json, so it's a json'
	if json.Valid([]byte(value)) {
		return "Plain Json"
	}

	// value is a valid xml, so it's a xml'
	if isValidXML([]byte(value)) {
		return "Plain XML"
	}

	// default value is plain text
	return "Plain Text"
}

func isValidXML(data []byte) bool {
	err := xml.Unmarshal(data, new(interface{}))
	return err == nil
}

type offsets struct {
	start int64
	// offset after the last delivered record, i.e. the high water mark unless the
	// partition ends with records that are never delivered (e.g. transaction markers)
	end int64
	// probed indicates end is known to follow a delivered record
	probed bool
}

func (o *offsets) newest() int64 {
	return o.end - 1
}

func (ka *SaramaKafkaAdmin) ReadRecords(ctx context.Context, rd ReadDetails) tea.Msg {
	ctx, cancelFunc := context.WithCancel(ctx)
	startedMsg := &ReadingStartedMsg{
		ConsumerRecord: make(chan ConsumerRecord, len(rd.PartitionToRead)),
		Err:            make(chan error, 1),
		EmptyTopic:     make(chan bool, 1),
		NoRecordsFound: make(chan bool, 1),
		CancelFunc:     cancelFunc,
		Scanned:        &atomic.Int64{},
	}

	go ka.doReadRecords(ctx, rd, startedMsg, cancelFunc)
	return startedMsg
}

func (ka *SaramaKafkaAdmin) doReadRecords(
	ctx context.Context,
	rd ReadDetails,
	startedMsg *ReadingStartedMsg,
	cancelFunc context.CancelFunc,
) {
	client, err := sarama.NewConsumerFromClient(ka.client)
	if err != nil {
		startedMsg.Err <- err
		cancelFunc()
		return
	}

	var (
		msgCount atomic.Int64
		wg       sync.WaitGroup
		offsets  map[int]offsets
	)

	offsets, err = ka.fetchOffsets(rd.PartitionToRead, rd.TopicName, rd.StartPoint)
	if err != nil {
		startedMsg.Err <- err
		cancelFunc()
		return
	}

	// fetching the offsets does not stop when the read gets cancelled,
	// a cancelled read must not report its outcome
	if ctx.Err() != nil {
		cancelFunc()
		return
	}

	if noRecordsFound(offsets) {
		cancelFunc()
		startedMsg.NoRecordsFound <- true
		return
	}

	emptyTopic := true

	log.Debug("Starting to read records",
		"partition", rd.PartitionToRead,
		"offsets", offsets)

	// done once the limit is reached, so partitions without further matches stop reading too
	scanCtx, stopScan := context.WithCancel(ctx)

	// the oldest record of each partition orders the partitions when reading further
	oldest := newOldestTimes()

	// readWindow reads one window of a partition, until its end or the limit of returned records
	readWindow := func(partition int, window readingOffsets) {
		log.Debug("Reading offsets determined",
			"topic", rd.TopicName,
			"partition", partition,
			"start", window.start,
			"end", window.end,
		)

		consumer, err := client.ConsumePartition(
			rd.TopicName,
			int32(partition),
			window.start,
		)
		if err != nil {
			sendErr(ctx, startedMsg.Err, err)
			cancelFunc()
			return
		}
		// Closing waits for the in-flight fetch, which the broker holds for
		// Consumer.MaxWaitTime when there is no new data, so close in the background.
		defer func() {
			consumer.AsyncClose()
			go func() {
				for range consumer.Messages() {
				}
			}()
			go func() {
				for range consumer.Errors() {
				}
			}()
		}()

		msgChan := consumer.Messages()
		live := rd.StartPoint == Live

		// When the last delivered record could not be probed, the end offset might
		// never be delivered (e.g. transaction control markers), so when no message
		// arrives for a while, we verify if the end has been reached.
		idle := time.NewTimer(idleConsumptionTimeout)
		defer idle.Stop()
		if offsets[partition].probed {
			idle.Stop()
		}

		for {
			select {
			case err := <-consumer.Errors():
				sendErr(ctx, startedMsg.Err, err)
				stopScan()
				return
			case <-scanCtx.Done():
				return
			case <-idle.C:
				hwm := consumer.HighWaterMarkOffset()
				if !live && hwm > 0 && hwm-1 <= window.end {
					log.Debug("No more records available",
						"topic", rd.TopicName,
						"partition", partition,
						"end", window.end,
						"highWaterMark", hwm,
					)
					return
				}
				idle.Reset(idleConsumptionTimeout)
			case msg := <-msgChan:
				if !offsets[partition].probed {
					if !idle.Stop() {
						select {
						case <-idle.C:
						default:
						}
					}
					idle.Reset(idleConsumptionTimeout)
				}

				// compaction and transaction markers leave gaps, a record beyond the window
				// belongs to a window that is read on its own
				if !live && msg.Offset > window.end {
					return
				}
				reachedEnd := !live && msg.Offset >= window.end
				startedMsg.Scanned.Add(1)
				oldest.observe(partition, msg.Timestamp)

				var headers []Header
				for _, h := range msg.Headers {
					headers = append(headers, Header{
						string(h.Key),
						HeaderValue{h.Value},
					})
				}

				var (
					desData  serdes.DesData
					protobuf bool
				)
				key := string(msg.Key)
				desData, protobuf, err = ka.deserialize(msg.Topic, headers, msg.Value)

				if rd.Filter != nil && err == nil {
					if !ka.matchesRecord(rd.Filter, msg.Topic, key, desData, headers) {
						if reachedEnd {
							return
						}
						continue
					}
				}

				consumerRecord := ConsumerRecord{
					Key:       key,
					Payload:   desData,
					RawValue:  msg.Value,
					Err:       err,
					Partition: int64(msg.Partition),
					Offset:    msg.Offset,
					Headers:   headers,
					Timestamp: msg.Timestamp,
					protobuf:  protobuf,
				}

				// partitions are read concurrently, only the record reaching the limit is still sent
				if count := msgCount.Add(1); count >= rd.limit() {
					if count == rd.limit() {
						select {
						case startedMsg.ConsumerRecord <- consumerRecord:
						case <-ctx.Done():
						}
					}
					stopScan()
					return
				}

				select {
				case startedMsg.ConsumerRecord <- consumerRecord:
				case <-ctx.Done():
					return
				}

				if reachedEnd {
					return
				}
			}
		}
	}

	// windows are the offsets covered so far by each partition
	windows := make(map[int]readingOffsets)

	for _, p := range rd.PartitionToRead {
		// if there is no data in the partition, we don't need to read it unless live consumption is requested
		partition := p
		// no records since the start point, reading offset -1 would wait for new ones
		if rd.StartPoint != Live && offsets[partition].start < 0 {
			continue
		}
		if offsets[partition].end != offsets[partition].start || rd.StartPoint == Live {

			emptyTopic = false

			window := ka.determineReadingOffsets(rd, offsets[partition])
			windows[partition] = window
			wg.Go(func() { readWindow(partition, window) })
		}
	}

	if emptyTopic {
		// checked before cancelling, which cancels ctx too
		cancelled := ctx.Err() != nil
		stopScan()
		cancelFunc()
		if !cancelled {
			startedMsg.EmptyTopic <- true
		}
		return
	}

	// extendWindows reads further back (forward for Beginning) until as many records as the limit
	// have been scanned or no offsets are left. Each round divides the missing records over the
	// partitions that have more offsets, those with the youngest oldest record first. A round reads
	// no more offsets than are missing, so the limit is not exceeded.
	extendWindows := func() {
		backward := rd.StartPoint != Beginning
		for scanCtx.Err() == nil {
			deficit := rd.limit() - startedMsg.Scanned.Load()
			if deficit <= 0 {
				return
			}
			candidates := extensionCandidates(rd.PartitionToRead, windows, offsets, backward)
			if len(candidates) == 0 {
				return
			}
			candidates = rankForExtension(candidates, oldest.snapshot())
			base, remainder := deficit/int64(len(candidates)), deficit%int64(len(candidates))

			var round sync.WaitGroup
			for i, partition := range candidates {
				size := base
				if int64(i) < remainder {
					size++
				}
				ext, covered, ok := nextWindow(windows[partition], offsets[partition], backward, size)
				if !ok {
					continue
				}
				windows[partition] = covered
				round.Go(func() { readWindow(partition, ext) })
			}
			round.Wait()
		}
	}

	go func() {
		wg.Wait()
		// Live has no end and Unlimited reads everything at once
		if rd.StartPoint != Live && rd.Limit != Unlimited {
			extendWindows()
		}
		stopScan()
		time.Sleep(50 * time.Millisecond)
		startedMsg.shutdown()
	}()
}

// sendErr reports err without blocking when the error channel is full and consumption got cancelled.
func sendErr(ctx context.Context, errChan chan error, err error) {
	select {
	case errChan <- err:
	case <-ctx.Done():
	}
}

func noRecordsFound(offsets map[int]offsets) bool {
	for _, off := range offsets {
		// -1 indicates that no records exist for the requested offsets
		if off.start != -1 {
			return false
		}
	}
	return true
}

// deserialize decodes the record value, protobuf reports whether it was handled by the protobuf decoders.
func (ka *SaramaKafkaAdmin) deserialize(
	topic string,
	headers []Header,
	value []byte,
) (data serdes.DesData, protobuf bool, err error) {
	if data, handled, err := ka.protoDecoders.Decode(topic, serdesHeaders(headers), value); handled {
		return data, true, err
	}
	deserializer := serdes.NewAvroDeserializer(ka.sra)
	data, err = deserializer.DeserializeRecord(serdesHeaders(headers), value)
	if err == nil && data.SchemaID != 0 {
		data.RuleID = ka.avroDecoderID(topic, data.SchemaID)
	}
	return data, false, err
}

type readingOffsets struct {
	start int64
	end   int64
}

func (ka *SaramaKafkaAdmin) determineReadingOffsets(
	rd ReadDetails,
	offsets offsets,
) readingOffsets {

	if rd.StartPoint == Live {
		return readingOffsets{
			start: offsets.end,
			end:   -1,
		}
	}

	if rd.Limit == Unlimited {
		return readingOffsets{
			start: offsets.start,
			end:   offsets.newest(),
		}
	}

	var startOffset int64
	var endOffset int64
	// at least one record per partition, the total is capped by the limit while reading
	numberOfRecordsPerPart := max(rd.limit()/int64(len(rd.PartitionToRead)), 1)
	if rd.StartPoint == Beginning {
		startOffset, endOffset = ka.determineOffsetsFromBeginning(
			offsets,
			numberOfRecordsPerPart,
		)
	} else {
		startOffset, endOffset = ka.determineMostRecentOffsets(
			startOffset,
			offsets,
			numberOfRecordsPerPart,
			endOffset,
		)
	}
	return readingOffsets{
		start: startOffset,
		end:   endOffset,
	}
}

func (ka *SaramaKafkaAdmin) determineMostRecentOffsets(
	startOffset int64,
	offsets offsets,
	numberOfRecordsPerPart int64,
	endOffset int64,
) (int64, int64) {
	// both offsets are inclusive
	startOffset = offsets.newest() - numberOfRecordsPerPart + 1
	endOffset = offsets.newest()
	if startOffset < 0 || startOffset < offsets.start {
		startOffset = offsets.start
	}
	return startOffset, endOffset
}

func (ka *SaramaKafkaAdmin) determineOffsetsFromBeginning(
	offsets offsets,
	numberOfRecordsPerPart int64,
) (int64, int64) {
	// both offsets are inclusive
	startOffset := offsets.start
	endOffset := min(startOffset+numberOfRecordsPerPart-1, offsets.newest())
	return startOffset, endOffset
}

const (
	leaderRetries = 10
	leaderBackoff = 200 * time.Millisecond
)

// offsetAt returns the offset at timestamp. A partition has no leader for a moment after its topic is created or its leader
// moved, the client retries that only once and without waiting.
func (ka *SaramaKafkaAdmin) offsetAt(topic string, partition int32, timestamp int64) (int64, error) {
	for retry := 0; ; retry++ {
		offset, err := ka.client.GetOffset(topic, partition, timestamp)
		noLeader := errors.Is(err, sarama.ErrNotLeaderForPartition) || errors.Is(err, sarama.ErrLeaderNotAvailable)
		if !noLeader || retry == leaderRetries {
			return offset, err
		}
		time.Sleep(leaderBackoff)
	}
}

func (ka *SaramaKafkaAdmin) fetchOffsets(
	partitions []int,
	topicName string,
	startPoint StartPoint,
) (map[int]offsets, error) {
	offsetsByPartition := make(map[int]offsets)
	var wg sync.WaitGroup
	var mu sync.Mutex
	errorsChan := make(chan error, len(partitions))

	for _, p := range partitions {

		partition := p

		log.Debug("Fetching offsets", "topic", topicName, "partition", partition)

		wg.Go(func() {
			startOffset, err := ka.offsetAt(
				topicName,
				int32(partition),
				startPoint.time(),
			)
			if err != nil {
				errorsChan <- err
				return
			}
			log.Debug(
				"Fetched start offset",
				"topic", topicName,
				"partition", partition,
				"startOffset", startOffset,
			)

			endOffset, err := ka.offsetAt(
				topicName,
				int32(partition),
				sarama.OffsetNewest,
			)
			if err != nil {
				errorsChan <- err
				return
			}
			log.Debug("Fetched end offset",
				"topic", topicName,
				"partition", partition,
				"endOffset", endOffset)

			off := offsets{start: startOffset, end: endOffset}
			if startPoint != Live && startOffset >= 0 && endOffset > startOffset {
				last, err := ka.lastDataOffset(topicName, int32(partition), startOffset, endOffset)
				if err != nil {
					log.Debug("Unable to probe last delivered offset",
						"topic", topicName,
						"partition", partition,
						"err", err)
				} else {
					off.end = max(last+1, startOffset)
					off.probed = true
					log.Debug("Probed last delivered offset",
						"topic", topicName,
						"partition", partition,
						"lastDataOffset", last)
				}
			}

			mu.Lock()
			offsetsByPartition[partition] = off
			mu.Unlock()
		})
	}

	wg.Wait()

	select {
	case err := <-errorsChan:
		return nil, err
	default:
		return offsetsByPartition, nil
	}
}

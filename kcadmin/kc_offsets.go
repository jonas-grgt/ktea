package kcadmin

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// OffsetEditor reads and changes how far a connector is. Its methods wait for the answer of Connect, they are
// called from a tea.Cmd.
type OffsetEditor interface {
	// ReadOffsets returns the offsets of the connector as indented JSON, sorted by partition.
	ReadOffsets(name string) (string, error)
	// ChangeOffsets changes the offsets of the partitions in changes, a result of ParseOffsets. The connector has to be
	// stopped. It returns what Connect says about it: not every source connector can tell whether it uses them.
	ChangeOffsets(name, changes string) (string, error)
	// SetState asks Connect for a state of the connector, which it reaches afterwards.
	SetState(name string, state State) error
}

// State is a state a connector can be brought in.
type State string

const (
	Running State = "RUNNING"
	Paused  State = "PAUSED"
	Stopped State = "STOPPED"
)

type offsets struct {
	Offsets []partitionOffset `json:"offsets"`
}

// partitionOffset has the JSON as Connect sent it: numbers can be larger than fits a float64.
type partitionOffset struct {
	Partition json.RawMessage `json:"partition"`
	Offset    json.RawMessage `json:"offset"`
}

func (k *DefaultKcAdmin) ReadOffsets(name string) (string, error) {
	read, err := call[offsets](k, http.MethodGet, fmt.Sprintf("/connectors/%s/offsets", url.PathEscape(name)), "")
	if err != nil {
		return "", needsVersion(err, "3.5")
	}
	if err := normalise(read.Offsets); err != nil {
		return "", err
	}
	slices.SortFunc(read.Offsets, comparePartitions)
	return formatOffsets(read.Offsets)
}

func (k *DefaultKcAdmin) ChangeOffsets(name, changes string) (string, error) {
	result, err := call[struct {
		Message string `json:"message"`
	}](k, http.MethodPatch, fmt.Sprintf("/connectors/%s/offsets", url.PathEscape(name)), changes)
	return result.Message, needsVersion(err, "3.6")
}

func (k *DefaultKcAdmin) SetState(name string, state State) error {
	return k.setState(name, map[State]string{Running: "resume", Paused: "pause", Stopped: "stop"}[state])
}

// ParseOffsets returns the offsets typed as text, formatted like those of ReadOffsets, and only what differs from
// base with the number of partitions. A null offset resets a partition.
func ParseOffsets(base, text string) (edited, changes string, count int, err error) {
	if strings.TrimSpace(text) == "" {
		return "", "", 0, errors.New("the offsets are empty")
	}
	before, err := decodeOffsets(base)
	if err != nil {
		return "", "", 0, err
	}
	after, err := decodeOffsets(text)
	if err != nil {
		return "", "", 0, err
	}

	old := map[string]string{}
	for _, o := range before {
		old[string(o.Partition)] = string(o.Offset)
	}
	seen := map[string]bool{}
	var changed []partitionOffset
	for _, o := range after {
		partition := string(o.Partition)
		if seen[partition] {
			return "", "", 0, fmt.Errorf("partition %s is there twice", partition)
		}
		seen[partition] = true
		if offset, known := old[partition]; !known || offset != string(o.Offset) {
			changed = append(changed, o)
		}
	}
	for _, o := range before {
		if !seen[string(o.Partition)] {
			return "", "", 0, fmt.Errorf("partition %s was removed, set its offset to null to reset it", o.Partition)
		}
	}

	slices.SortFunc(after, comparePartitions)
	if edited, err = formatOffsets(after); err != nil {
		return "", "", 0, err
	}
	body, err := json.Marshal(offsets{changed})
	return edited, string(body), len(changed), err
}

func decodeOffsets(text string) ([]partitionOffset, error) {
	// validates all of the text, a decoder stops after the first value
	var any json.RawMessage
	if err := json.Unmarshal([]byte(text), &any); err != nil {
		return nil, describeJSONError(text, err)
	}
	var decoded offsets
	dec := json.NewDecoder(strings.NewReader(text))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&decoded); err != nil || decoded.Offsets == nil {
		return nil, errors.New(`expected {"offsets": [{"partition": {…}, "offset": {…}}]}`)
	}
	return decoded.Offsets, normalise(decoded.Offsets)
}

// normalise rewrites partitions and offsets in place, so that equal ones have equal text.
func normalise(list []partitionOffset) error {
	for i, o := range list {
		if len(o.Partition) == 0 || o.Partition[0] != '{' {
			return fmt.Errorf("entry %d has no partition", i+1)
		}
		if len(o.Offset) == 0 {
			return fmt.Errorf("partition %s has no offset, set it to null to reset it", o.Partition)
		}
		if o.Offset[0] != '{' && string(o.Offset) != "null" {
			return fmt.Errorf("the offset of partition %s has to be an object or null", o.Partition)
		}
		for _, raw := range []*json.RawMessage{&list[i].Partition, &list[i].Offset} {
			canonical, err := canonicalJSON(*raw)
			if err != nil {
				return err
			}
			*raw = canonical
		}
	}
	return nil
}

// canonicalJSON sorts the keys and drops whitespace, numbers keep their digits.
func canonicalJSON(raw []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSpace(b.Bytes()), nil
}

// comparePartitions sorts those of a sink by topic and number, those of a source have no known structure.
func comparePartitions(a, b partitionOffset) int {
	type sink struct {
		Topic     string `json:"kafka_topic"`
		Partition int    `json:"kafka_partition"`
	}
	var x, y sink
	if json.Unmarshal(a.Partition, &x) == nil && json.Unmarshal(b.Partition, &y) == nil {
		if c := cmp.Or(cmp.Compare(x.Topic, y.Topic), cmp.Compare(x.Partition, y.Partition)); c != 0 {
			return c
		}
	}
	return bytes.Compare(a.Partition, b.Partition)
}

func formatOffsets(list []partitionOffset) (string, error) {
	if list == nil {
		list = []partitionOffset{}
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(offsets{list}); err != nil {
		return "", err
	}
	return strings.TrimSpace(b.String()), nil
}

package kadmin

import "github.com/jonas-grgt/ktea/serdes"

// matchesRecord reports whether the record satisfies the filter, with its original value or with
// the value transformed by the transformation of the decoder that decoded it.
func (ka *SaramaKafkaAdmin) matchesRecord(f *Filter, topic, key string, data serdes.DesData, headers []Header) bool {
	if f.Matches(key, data.Value, headers) {
		return true
	}
	if ka.transformer == nil || data.RuleID == "" {
		return false
	}
	transformed, ok, err := ka.transformer.Transform(topic, data.RuleID, data.Value)
	return ok && err == nil && f.Matches(key, transformed, headers)
}

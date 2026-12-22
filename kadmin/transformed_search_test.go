package kadmin

import (
	"testing"

	"github.com/jonas-grgt/ktea/serdes"
	"github.com/jonas-grgt/ktea/transformation"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSearchMatchesOriginalAndTransformedValue(t *testing.T) {
	store := transformation.Store{Dir: t.TempDir()}
	_, err := store.Append("prd", "orders", "r1", transformation.Entry{Filter: `{status: (if .code == 3 then "failed" else "ok" end)}`})
	require.NoError(t, err)
	ka := &SaramaKafkaAdmin{transformer: transformation.NewTransformer(store, "prd")}
	data := serdes.DesData{Value: `{"code":3}`, RuleID: "r1"}
	matches := func(term string, data serdes.DesData) bool {
		return ka.matchesRecord(&Filter{Term: term}, "orders", "key", data, nil)
	}

	assert.True(t, matches("code", data), "original value")
	assert.True(t, matches("failed", data), "transformed value")
	assert.False(t, matches("absent", data))
	assert.False(t, matches("failed", serdes.DesData{Value: `{"code":3}`, RuleID: "other"}))
}

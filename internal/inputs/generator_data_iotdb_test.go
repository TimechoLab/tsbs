package inputs

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/timescale/tsbs/pkg/data/usecases/common"
	"github.com/timescale/tsbs/pkg/targets/constants"
	"github.com/timescale/tsbs/pkg/targets/iotdb"
	"github.com/timescale/tsbs/pkg/targets/iotdb/precision"
)

func TestIoTDBDataTimestampPrecision(t *testing.T) {
	for _, tc := range []struct {
		dialect string
		unit    precision.Unit
		first   string
		second  string
	}{
		{"", "", "1451606400123", "1451606400123"},
		{"", "us", "1451606400123456", "1451606400123456"},
		{"tree", "ms", "1451606400123", "1451606400123"},
		{"table", "", "1451606400123", "1451606400123"},
		{"table", "ms", "1451606400123", "1451606400123"},
		{"table", "us", "1451606400123456", "1451606400123456"},
		{"TABLE", "NS", "1451606400123456789", "1451606400123456790"},
	} {
		t.Run(tc.dialect+"-"+string(tc.unit), func(t *testing.T) {
			cfg := &common.DataGeneratorConfig{
				BaseConfig: common.BaseConfig{
					Format:             constants.FormatIoTDB,
					SqlDialect:         tc.dialect,
					TimestampPrecision: tc.unit,
					Use:                common.UseCaseCPUOnly,
					Scale:              1,
					Seed:               123,
					TimeStart:          "2016-01-01T00:00:00.123456789Z",
					TimeEnd:            "2016-01-01T00:00:00.123456791Z",
				},
				LogInterval:          time.Nanosecond,
				InterleavedNumGroups: 1,
			}
			var buf bytes.Buffer
			g := DataGenerator{Out: &buf}
			require.NoError(t, g.Generate(cfg, iotdb.NewTarget()))
			lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
			require.Len(t, lines, 3)
			require.True(t, strings.HasPrefix(lines[0], "0,cpu,host_0,tag,"))
			require.Equal(t, tc.first, strings.Split(lines[1], ",")[3])
			require.Equal(t, tc.second, strings.Split(lines[2], ",")[3])
		})
	}
}

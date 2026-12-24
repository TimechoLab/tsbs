package precision

import (
	"testing"
	"time"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/require"
)

func TestPrecisionOptions(t *testing.T) {
	fs := pflag.NewFlagSet("iotdb", pflag.ContinueOnError)
	AddFlag(fs, "")
	value, err := fs.GetString("timestamp-precision")
	require.NoError(t, err)
	require.Equal(t, "ms", value)

	for _, tc := range []struct {
		value    string
		dialect  string
		expected Unit
		tick     time.Duration
	}{
		{"", "", Milliseconds, time.Millisecond},
		{"us", "", Microseconds, time.Microsecond},
		{"ms", "tree", Milliseconds, time.Millisecond},
		{"ms", "table", Milliseconds, time.Millisecond},
		{"us", "table", Microseconds, time.Microsecond},
		{"NS", "TABLE", Nanoseconds, time.Nanosecond},
	} {
		u, err := Parse(tc.value, tc.dialect)
		require.NoError(t, err)
		require.Equal(t, tc.expected, u)
		require.Equal(t, tc.tick, u.Duration())
		require.Equal(t, int64(-1), u.Unix(time.Unix(0, -1)))
		require.Equal(t, int64(1), u.Unix(time.Unix(0, int64(tc.tick))))
	}
	for _, unit := range []string{"us", "ns"} {
		_, err := Parse(unit, "tree")
		require.ErrorContains(t, err, "--sql-dialect=table")
	}
	_, err = Parse("s", "table")
	require.ErrorContains(t, err, "timestamp-precision")
}

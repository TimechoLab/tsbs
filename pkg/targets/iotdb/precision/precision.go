// Package precision defines the timestamp units shared by the IoTDB generators and clients.
package precision

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/pflag"
)

// Unit defaults to milliseconds when no precision is specified.
type Unit string

const (
	Milliseconds Unit = "ms"
	Microseconds Unit = "us"
	Nanoseconds  Unit = "ns"
)

func AddFlag(fs *pflag.FlagSet, prefix string) {
	fs.String(prefix+"timestamp-precision", string(Milliseconds), "IoTDB table timestamp precision (ms, us or ns). Must match the server.")
}

func Parse(value, dialect string) (Unit, error) {
	if dialect == "" {
		dialect = "table"
	}
	switch unit := Unit(strings.ToLower(value)); unit {
	case "", Milliseconds:
		return Milliseconds, nil
	case Microseconds, Nanoseconds:
		if !strings.EqualFold(dialect, "table") {
			return "", fmt.Errorf("--timestamp-precision=%s requires --sql-dialect=table", unit)
		}
		return unit, nil
	default:
		return "", fmt.Errorf("invalid timestamp-precision %q: must be ms, us or ns", value)
	}
}

func (u Unit) Duration() time.Duration {
	switch u {
	case Microseconds:
		return time.Microsecond
	case Nanoseconds:
		return time.Nanosecond
	default:
		return time.Millisecond
	}
}

// Unix returns the integer timestamp sent to Tablet.SetTimestamp.
func (u Unit) Unix(t time.Time) int64 {
	switch u {
	case Microseconds:
		return t.UnixMicro()
	case Nanoseconds:
		return t.UnixNano()
	default:
		return t.UnixMilli()
	}
}

package iotdb

import (
	"fmt"
	"time"

	v2client "github.com/apache/iotdb-client-go/v2/client"
	"github.com/timescale/tsbs/pkg/targets/iotdb/precision"
)

// CheckTableTimestampPrecision verifies the server's timestamp unit before
// loading or querying. The client decodes a single tick using the precision
// negotiated when opening the session. This also works without admin privileges.
func CheckTableTimestampPrecision(session v2client.ITableSession, timeoutMs int64, expected precision.Unit) error {
	ds, err := session.ExecuteQueryStatement("SELECT CAST(1 AS TIMESTAMP)", &timeoutMs)
	if err != nil {
		return err
	}
	defer ds.Close()
	ok, err := ds.Next()
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("timestamp precision check returned no rows")
	}
	ts, err := ds.GetTimestampByIndex(1)
	if err != nil {
		return err
	}
	if unit := time.Duration(ts.UnixNano()); unit != expected.Duration() {
		return fmt.Errorf("--timestamp-precision=%s does not match the IoTDB server timestamp unit (%s)", expected, unit)
	}
	return nil
}

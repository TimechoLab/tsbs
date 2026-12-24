package main

import (
	"bufio"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/timescale/tsbs/pkg/targets"
	"github.com/timescale/tsbs/pkg/targets/iotdb"
)

func TestScanWithoutDatabase(t *testing.T) {
	const input = "0,cpu,host_0,tag,'hostname'='host_0','region'='eu-west-1'\n" +
		"1,cpu,host_0,1451606400000,1,2,3,4,5,6,7,8,9,10\n"

	for _, dialect := range []string{iotdb.SqlDialectTable, iotdb.SqlDialectTree} {
		t.Run(dialect, func(t *testing.T) {
			b := &iotdbBenchmark{sqlDialect: dialect, tagStore: newEntityTagStore()}
			require.Nil(t, b.GetDBCreator(), "a dry run must not open a database connection")
			source := &fileDataSource{
				scanner:    bufio.NewScanner(strings.NewReader(input)),
				sqlDialect: dialect,
				tagStore:   b.tagStore,
			}
			batch := b.GetBatchFactory().New()
			for item := source.NextItem(); item.Data != nil; item = source.NextItem() {
				batch.Append(item)
			}

			worker := b.GetProcessor().(targets.ProcessorCloser)
			worker.Init(0, false, false)
			metrics, rows := worker.ProcessBatch(batch, false)
			worker.Close(false)
			require.Equal(t, uint64(10), metrics)
			if dialect == iotdb.SqlDialectTable {
				require.Equal(t, uint64(1), rows)
				attrs, _, ok := b.tagStore.Get("cpu.host_0")
				require.True(t, ok)
				require.Equal(t, "eu-west-1", attrs["region"])
			} else {
				require.Equal(t, uint64(2), rows, "tree batches include the tag record")
			}
		})
	}
}

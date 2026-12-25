package iotdb

import (
	"errors"

	"github.com/blagojts/viper"
	"github.com/spf13/pflag"
	"github.com/timescale/tsbs/pkg/data/serialize"
	"github.com/timescale/tsbs/pkg/data/source"
	"github.com/timescale/tsbs/pkg/targets"
	"github.com/timescale/tsbs/pkg/targets/constants"
	"github.com/timescale/tsbs/pkg/targets/iotdb/precision"
)

func NewTarget() targets.ImplementedTarget {
	return &iotdbTarget{
		BasicPath:      "root",
		BasicPathLevel: 0,
	}
}

type iotdbTarget struct {
	BasicPath      string // e.g. "root.sg" is basic path of "root.sg.device". default : "root"
	BasicPathLevel int32  // e.g. 0 for "root", 1 for "root.device"
}

func (t *iotdbTarget) TargetSpecificFlags(flagPrefix string, flagSet *pflag.FlagSet) {
	flagSet.String(flagPrefix+"host", "localhost", "Hostname of IoTDB instance")
	flagSet.String(flagPrefix+"port", "6667", "Which port to connect to on the database host")
	flagSet.String(flagPrefix+"user", "root", "The user who connect to IoTDB")
	flagSet.String(flagPrefix+"password", "root", "The password for user connecting to IoTDB")
	flagSet.Int(flagPrefix+"timeout", 0, "Session timeout check in millisecond. Use 0 for no timeout.")
	flagSet.Int(flagPrefix+"records-max-rows", 0, "Max rows of 'InsertRecords'. Use 0 for no limit.")
	flagSet.Bool(flagPrefix+"to-csv", false, "Do not insert into database, but to some CSV files.")
	flagSet.String(flagPrefix+"csv-prefix", "./", "Prefix of filepath for CSV files. Specific a folder or a folder with filename prefix.")
	flagSet.Bool(flagPrefix+"aligned-timeseries", true, "Using aligned timeseries for all metrics if set true.")
	flagSet.Bool(flagPrefix+"store-tags", true, "Store device attributes in the table model or tags in the tree model.")
	flagSet.Int(flagPrefix+"channel-capacity", 0, "Capacity of channel")
	flagSet.Bool(flagPrefix+"flow-control", true, "Flow Control")
	flagSet.Int(flagPrefix+"tablet-size", 20, "Rows per tablet (defaults to batch-size for table and 20 for tree). Use 0 for tree records.")
	flagSet.String(flagPrefix+"sql-dialect", SqlDialectTable, "IoTDB SQL dialect: 'tree' or 'table'")
	precision.AddFlag(flagSet, flagPrefix)
}

func (t *iotdbTarget) TargetName() string {
	return constants.FormatIoTDB
}

func (t *iotdbTarget) Serializer() serialize.PointSerializer {
	return &Serializer{
		BasicPath:      t.BasicPath,
		BasicPathLevel: t.BasicPathLevel,
	}
}

func (t *iotdbTarget) Benchmark(string, *source.DataSourceConfig, *viper.Viper) (targets.Benchmark, error) {
	return nil, errors.New("use tsbs_load_iotdb to load generated IoTDB data files")
}

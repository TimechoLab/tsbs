// tsbs_load_iotdb loads an IoTDB daemon with data from stdin.
//
// The caller is responsible for assuring that the database is empty before
// tsbs load.
package main

import (
	"fmt"
	"log"
	"strings"

	"github.com/blagojts/viper"
	"github.com/spf13/pflag"
	"github.com/timescale/tsbs/internal/utils"
	"github.com/timescale/tsbs/load"
	"github.com/timescale/tsbs/pkg/targets"
	"github.com/timescale/tsbs/pkg/targets/constants"
	"github.com/timescale/tsbs/pkg/targets/initializers"
	"github.com/timescale/tsbs/pkg/targets/iotdb"
	"github.com/timescale/tsbs/pkg/targets/iotdb/precision"

	"github.com/apache/iotdb-client-go/client"
	v2client "github.com/apache/iotdb-client-go/v2/client"
)

// database option vars
var (
	clientConfig         client.Config
	v2ClientConfig       v2client.Config
	sqlDialect           string
	timestampPrecision   precision.Unit
	timeoutInMs          int    // 0 for no timeout
	recordsMaxRows       int    // max rows of records in 'InsertRecords'
	loadToSCV            bool   // if true, do NOT insert into databases, but generate csv files instead.
	csvFilepathPrefix    string // Prefix of filepath for csv files. Specific a folder or a folder with filename prefix.
	useAlignedTimeseries bool   // using aligned timeseries if set true.
	storeTags            bool
	channelCapacity      uint
	noFlowControl        bool
	hashWorkers          bool
	batchSize            uint
	tabletSize           int
	tableTabletSize      int
)

// Global vars
var (
	target targets.ImplementedTarget

	loaderConfig load.BenchmarkRunnerConfig
	loader       load.BenchmarkRunner
)

// allows for testing
var fatal = log.Fatalf

func parseFlags() {
	target = initializers.GetTarget(constants.FormatIoTDB)
	loaderConfig = load.BenchmarkRunnerConfig{}
	pflag.CommandLine.SetNormalizeFunc(func(f *pflag.FlagSet, name string) pflag.NormalizedName {
		return pflag.NormalizedName(strings.ReplaceAll(name, "_", "-"))
	})
	loaderConfig.AddToFlagSet(pflag.CommandLine)
	target.TargetSpecificFlags("", pflag.CommandLine)
	pflag.Parse()

	err := utils.SetupConfigFile()

	if err != nil {
		panic(fmt.Errorf("fatal error config file: %s", err))
	}
	if err := viper.Unmarshal(&loaderConfig); err != nil {
		panic(fmt.Errorf("unable to decode config: %s", err))
	}

	host := viper.GetString("host")
	port := viper.GetString("port")
	user := viper.GetString("user")
	password := viper.GetString("password")
	sqlDialect = strings.ToLower(viper.GetString("sql-dialect"))
	if sqlDialect == "" {
		sqlDialect = iotdb.SqlDialectTable
	}
	if sqlDialect != iotdb.SqlDialectTree && sqlDialect != iotdb.SqlDialectTable {
		panic(fmt.Errorf("invalid sql-dialect %q: must be 'tree' or 'table'", sqlDialect))
	}
	timestampPrecision, err = precision.Parse(viper.GetString("timestamp-precision"), sqlDialect)
	if err != nil {
		log.Fatal(err)
	}
	timeoutInMs = viper.GetInt("timeout")
	recordsMaxRows = viper.GetInt("records-max-rows")
	loadToSCV = viper.GetBool("to-csv")
	if sqlDialect == iotdb.SqlDialectTable && loadToSCV {
		fatal("invalid option: --to-csv is not supported with --sql-dialect=table")
	}
	csvFilepathPrefix = viper.GetString("csv-prefix")
	useAlignedTimeseries = viper.GetBool("aligned-timeseries")
	storeTags = viper.GetBool("store-tags")
	channelCapacity = viper.GetUint("channel-capacity")
	noFlowControl = !viper.GetBool("flow-control")
	hashWorkers = viper.GetBool("hash-workers")
	batchSize = viper.GetUint("batch-size")
	tabletSize = viper.GetInt("tablet-size")
	workers := viper.GetUint("workers")

	if pflag.CommandLine.Changed("tablet-size") && tabletSize > 0 {
		tableTabletSize = tabletSize
	} else if batchSize > 0 {
		tableTabletSize = int(batchSize)
	} else {
		tableTabletSize = 10000
	}

	timeoutStr := fmt.Sprintf("timeout for session opening check: %d ms", timeoutInMs)
	if timeoutInMs <= 0 {
		timeoutInMs = 0 // 0 for no timeout.
		timeoutStr = "no timeout for session opening check"
	}
	log.Printf("tsbs_load_iotdb target: %s:%s, sql-dialect: %s, timestamp-precision: %s, db: %s, %s. Loading with %d workers.\n",
		host, port, sqlDialect, timestampPrecision, loaderConfig.DBName, timeoutStr, workers)

	clientConfig = client.Config{
		Host:     host,
		Port:     port,
		UserName: user,
		Password: password,
	}
	v2ClientConfig = v2client.Config{
		Host:     host,
		Port:     port,
		UserName: user,
		Password: password,
		Database: loaderConfig.DBName,
		TimeZone: "UTC",
	}

	loaderConfig.BatchSize = batchSize
	loaderConfig.HashWorkers = hashWorkers
	loaderConfig.NoFlowControl = noFlowControl
	if channelCapacity > 0 {
		loaderConfig.ChannelCapacity = channelCapacity
	}

	loader = load.GetBenchmarkRunner(loaderConfig)
}

func main() {
	parseFlags()
	benchmark := newBenchmark(clientConfig, loaderConfig)

	loader.RunBenchmark(benchmark)
}

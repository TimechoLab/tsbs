package main

import (
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/blagojts/viper"
	"github.com/spf13/pflag"
	"github.com/timescale/tsbs/internal/utils"
	"github.com/timescale/tsbs/pkg/query"
	"github.com/timescale/tsbs/pkg/targets/iotdb"
	"github.com/timescale/tsbs/pkg/targets/iotdb/precision"

	"github.com/apache/iotdb-client-go/client"
	"github.com/apache/iotdb-client-go/common"
	v2client "github.com/apache/iotdb-client-go/v2/client"
)

// database option vars
var (
	clientConfig         client.Config
	v2ClientConfig       v2client.Config
	sqlDialect           string
	timestampPrecision   precision.Unit
	timeoutInMs          int64 // 0 for no timeout
	usingGroupByApi      bool  // if using group by api when executing query
	singleDatabase       bool  // if using single database, e.g. only one database: root.db. root.db.cpu, root.db.mem belongs to this databse
	useAlignedTimeseries bool  // using aligned timeseries if set true.
	sessionPoolSize      int
)

// Global vars:
var (
	runner           *query.BenchmarkRunner
	sessionPool      client.SessionPool
	tableSessionPool v2client.TableSessionPool
)

// Parse args:
func init() {
	var config query.BenchmarkRunnerConfig
	pflag.CommandLine.SetNormalizeFunc(func(f *pflag.FlagSet, name string) pflag.NormalizedName {
		return pflag.NormalizedName(strings.ReplaceAll(name, "_", "-"))
	})
	config.AddToFlagSet(pflag.CommandLine)

	pflag.String("host", "localhost", "Hostname of IoTDB instance")
	pflag.String("port", "6667", "Which port to connect to on the database host")
	pflag.String("user", "root", "The user who connect to IoTDB")
	pflag.String("password", "root", "The password for user connecting to IoTDB")
	pflag.Bool("use-groupby", false, "Whether to use group by api")
	pflag.Bool("single-database", false, "Whether to use single database")
	pflag.Bool("aligned-timeseries", false, "Whether to use aligned time series")
	pflag.Uint("session-pool-size", 0, "Session pool size")
	pflag.String("sql-dialect", iotdb.SqlDialectTable, "IoTDB SQL dialect: 'tree' or 'table'")
	precision.AddFlag(pflag.CommandLine, "")
	pflag.Int64("timeout", 0, "Query timeout in millisecond. Use 0 for no timeout.")

	pflag.Parse()

	err := utils.SetupConfigFile()

	if err != nil {
		panic(fmt.Errorf("fatal error config file: %s", err))
	}

	if err := viper.Unmarshal(&config); err != nil {
		panic(fmt.Errorf("unable to decode config: %s", err))
	}

	host := viper.GetString("host")
	port := viper.GetString("port")
	user := viper.GetString("user")
	password := viper.GetString("password")
	workers := viper.GetUint("workers")
	usingGroupByApi = viper.GetBool("use-groupby")
	singleDatabase = viper.GetBool("single-database")
	useAlignedTimeseries = viper.GetBool("aligned-timeseries")
	sessionPoolSize = viper.GetInt("session-pool-size")
	timeoutInMs = viper.GetInt64("timeout")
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
	runner = query.NewBenchmarkRunner(config)

	log.Printf("tsbs_run_queries_iotdb target: %s:%s, sql-dialect: %s, timestamp-precision: %s, db: %s. Running with %d workers. session-pool-size: %d\n",
		host, port, sqlDialect, timestampPrecision, runner.DatabaseName(), workers, sessionPoolSize)

	if sqlDialect == iotdb.SqlDialectTable {
		v2ClientConfig = v2client.Config{
			Host:     host,
			Port:     port,
			UserName: user,
			Password: password,
			Database: runner.DatabaseName(),
			TimeZone: "UTC",
		}
		if sessionPoolSize > 0 {
			poolConfig := &v2client.PoolConfig{
				Host:     host,
				Port:     port,
				UserName: user,
				Password: password,
				Database: runner.DatabaseName(),
				TimeZone: "UTC",
			}
			tableSessionPool = v2client.NewTableSessionPool(poolConfig, sessionPoolSize, 60000, 60000, false)
		}
	} else {
		clientConfig = client.Config{
			Host:     host,
			Port:     port,
			UserName: user,
			Password: password,
		}

		if sessionPoolSize > 0 {
			poolConfig := &client.PoolConfig{
				Host:     host,
				Port:     port,
				UserName: user,
				Password: password,
			}
			sessionPool = client.NewSessionPool(poolConfig, sessionPoolSize, 60000, 60000, false)
		}
	}
}

func main() {
	if sqlDialect == iotdb.SqlDialectTable {
		if sessionPoolSize > 0 {
			defer tableSessionPool.Close()
		}
		runner.Run(&query.IoTDBPool, tableProcessorFactory())
		return
	}
	if sessionPoolSize > 0 {
		defer sessionPool.Close()
	}
	runner.Run(&query.IoTDBPool, newProcessor)
}

type processor struct {
	session        client.Session
	printResponses bool
}

func newProcessor() query.Processor { return &processor{} }

func (p *processor) Init(workerNumber int) {
	p.printResponses = runner.DoPrintResponses()

	if sessionPoolSize <= 0 {
		p.session = client.NewSession(&clientConfig)
		if err := p.session.Open(false, int(timeoutInMs)); err != nil {
			errMsg := fmt.Sprintf("query processor init error, session is not open: %v\n", err)
			errMsg = errMsg + fmt.Sprintf("timeout setting: %d ms", timeoutInMs)
			log.Fatal(errMsg)
		}
		if workerNumber == 0 {
			_, err := p.session.ExecuteStatement("flush")
			if err != nil {
				log.Fatal(fmt.Sprintf("flush meets error: %v\n", err))
			}
		}
	} else {
		session, err := sessionPool.GetSession()
		if err != nil {
			log.Fatal(fmt.Sprintf("flush meets error: %v\n", err))
		}
		if workerNumber == 0 {
			_, err = session.ExecuteStatement("flush")
			if err != nil {
				log.Fatal(fmt.Sprintf("flush meets error: %v\n", err))
			}
		}
		sessionPool.PutBack(session)
	}
}

func (p *processor) ProcessQuery(q query.Query, _ bool) ([]*query.Stat, error) {
	iotdbQ := q.(*query.IoTDB)
	sql := string(iotdbQ.SqlQuery)
	aggregatePaths := iotdbQ.AggregatePaths
	var interval int64 = 60000
	var startTimeInMills = iotdbQ.StartTime
	var endTimeInMills = iotdbQ.EndTime
	var dataSet *client.SessionDataSet
	var legalNodes = true
	var err error

	start := time.Now()
	session := &p.session
	if sessionPoolSize > 0 {
		pooled, err := sessionPool.GetSession()
		if err != nil {
			return nil, fmt.Errorf("get IoTDB tree session: %w", err)
		}
		defer sessionPool.PutBack(pooled)
		session = &pooled
	}

	switch {
	case len(aggregatePaths) == 0:
		dataSet, err = session.ExecuteQueryStatement(sql, &timeoutInMs)
	case usingGroupByApi && len(aggregatePaths) == 1:
		path := aggregatePaths[0]
		idx := strings.LastIndexByte(path, '.')
		if idx < 1 {
			return nil, fmt.Errorf("invalid IoTDB aggregation path %q", path)
		}
		device, measurement := path[:idx], path[idx+1:]
		db := strings.SplitN(device, ".", 3)
		if len(db) < 2 {
			return nil, fmt.Errorf("invalid IoTDB device path %q", device)
		}
		database := db[0] + "." + db[1]
		dataSet, err = session.ExecuteGroupByQueryIntervalQuery(&database, device, measurement,
			common.TAggregationType_MAX_VALUE, 1,
			&startTimeInMills, &endTimeInMills, &interval, &timeoutInMs, &useAlignedTimeseries)
		if p.printResponses {
			sql = fmt.Sprintf("select max_value(%s) from %s group by ([%d,%d), 60s)",
				measurement, device, startTimeInMills, endTimeInMills)
		}
	default:
		dataSet, err = session.ExecuteAggregationQueryWithLegalNodes(aggregatePaths,
			[]common.TAggregationType{common.TAggregationType_MAX_VALUE},
			&startTimeInMills, &endTimeInMills, &interval, &timeoutInMs, &legalNodes)
		if p.printResponses {
			sql = fmt.Sprintf("max_value on %v in [%d,%d)", aggregatePaths, startTimeInMills, endTimeInMills)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("execute IoTDB tree query %s: %w", iotdbQ.HumanLabel, err)
	}
	if dataSet != nil {
		defer dataSet.Close()
		if p.printResponses {
			if err := printDataSet(sql, dataSet); err != nil {
				return nil, err
			}
		}
	}

	took := float64(time.Since(start).Nanoseconds()) / 1e6
	stat := query.GetStat()
	stat.Init(q.HumanLabelName(), took)
	return []*query.Stat{stat}, nil
}

func printDataSet(sql string, sds *client.SessionDataSet) error {
	fmt.Printf("\nResponse for query '%s':\n", sql)
	showTimestamp := !sds.IsIgnoreTimeStamp()
	if showTimestamp {
		fmt.Print("Time\t\t\t\t")
	}

	for i := 0; i < sds.GetColumnCount(); i++ {
		fmt.Printf("%s\t", sds.GetColumnName(i))
	}
	fmt.Println()

	printedColsCount := 0
	for {
		next, err := sds.Next()
		if err != nil {
			return err
		}
		if !next {
			break
		}
		if showTimestamp {
			fmt.Printf("%s\t", sds.GetText(client.TimestampColumnName))
		}
		for i := 0; i < sds.GetColumnCount(); i++ {
			columnName := sds.GetColumnName(i)
			v := sds.GetValue(columnName)
			if v == nil {
				v = "null"
			}
			fmt.Printf("%v\t\t", v)
		}
		fmt.Println()
		printedColsCount++
	}
	if printedColsCount == 0 {
		fmt.Println("Empty Set.")
	}
	return nil
}

package main

import (
	"bufio"
	"bytes"
	"math"

	"github.com/apache/iotdb-client-go/client"
	"github.com/spaolacci/murmur3"
	"github.com/timescale/tsbs/load"
	"github.com/timescale/tsbs/pkg/data"
	"github.com/timescale/tsbs/pkg/targets"
	"github.com/timescale/tsbs/pkg/targets/iotdb"
)

func newBenchmark(clientConfig client.Config, loaderConfig load.BenchmarkRunnerConfig) targets.Benchmark {
	return &iotdbBenchmark{
		clientConfig:   clientConfig,
		loaderConfig:   loaderConfig,
		recordsMaxRows: recordsMaxRows,
		tabletSize:     tabletSize,
		sqlDialect:     sqlDialect,
		tagStore:       newEntityTagStore(),
		tableState:     newSharedTableState(),
	}
}

type iotdbBenchmark struct {
	clientConfig   client.Config
	loaderConfig   load.BenchmarkRunnerConfig
	recordsMaxRows int
	tabletSize     int
	sqlDialect     string
	tagStore       *entityTagStore
	tableState     *sharedTableState
}

type iotdbIndexer struct {
	buffer        *bytes.Buffer
	maxPartitions uint
	hashEndGroups []uint32
	cache         map[string]uint
}

func (b *iotdbBenchmark) GetPointIndexer(maxPartitions uint) targets.PointIndexer {
	if maxPartitions > 1 {
		interval := uint32(math.MaxUint32 / maxPartitions)
		hashEndGroups := make([]uint32, maxPartitions)
		for i := 0; i < int(maxPartitions); i++ {
			if i == int(maxPartitions)-1 {
				hashEndGroups[i] = math.MaxUint32
			} else {
				hashEndGroups[i] = interval*uint32(i+1) - 1
			}
		}
		return &iotdbIndexer{buffer: &bytes.Buffer{}, hashEndGroups: hashEndGroups,
			maxPartitions: maxPartitions, cache: map[string]uint{}}
	}
	return &targets.ConstantIndexer{}
}

func (i *iotdbIndexer) GetIndex(item data.LoadedPoint) uint {
	p := item.Data.(*iotdbPoint)
	idx, ok := i.cache[p.deviceID]
	if ok {
		return idx
	}

	i.buffer.WriteString(p.deviceID)
	hash := murmur3.Sum32WithSeed(i.buffer.Bytes(), 0x12345678)
	i.buffer.Reset()
	for j := 0; j < int(i.maxPartitions); j++ {
		if hash <= i.hashEndGroups[j] {
			idx = uint(j)
			break
		}
	}
	i.cache[p.deviceID] = idx
	return idx
}

func (b *iotdbBenchmark) GetDataSource() targets.DataSource {
	scanner := bufio.NewScanner(load.GetBufferedReader(b.loaderConfig.FileName))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	return &fileDataSource{
		scanner:    scanner,
		sqlDialect: b.sqlDialect,
		tagStore:   b.tagStore,
	}
}

func (b *iotdbBenchmark) GetBatchFactory() targets.BatchFactory {
	return &factory{}
}

func (b *iotdbBenchmark) GetProcessor() targets.Processor {
	if b.sqlDialect == iotdb.SqlDialectTable {
		return &tableProcessor{
			dbName:     b.loaderConfig.DBName,
			tabletSize: tableTabletSize,
			loadToSCV:  loadToSCV,
			storeTags:  storeTags,
			tagStore:   b.tagStore,
			tableState: b.tableState,
		}
	}
	return &processor{
		recordsMaxRows:       b.recordsMaxRows,
		tabletSize:           b.tabletSize,
		loadToSCV:            loadToSCV,
		csvFilepathPrefix:    csvFilepathPrefix,
		useAlignedTimeseries: useAlignedTimeseries,
		storeTags:            storeTags,
	}
}

func (b *iotdbBenchmark) GetDBCreator() targets.DBCreator {
	if !b.loaderConfig.DoLoad {
		return nil
	}
	if b.sqlDialect == iotdb.SqlDialectTable {
		return &tableDBCreator{
			loadToSCV: loadToSCV,
		}
	}
	return &dbCreator{
		loadToSCV: loadToSCV,
	}
}

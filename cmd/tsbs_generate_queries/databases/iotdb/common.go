package iotdb

import (
	"fmt"
	"strings"
	"time"

	"github.com/timescale/tsbs/cmd/tsbs_generate_queries/uses/devops"
	"github.com/timescale/tsbs/cmd/tsbs_generate_queries/uses/iot"
	"github.com/timescale/tsbs/cmd/tsbs_generate_queries/utils"
	"github.com/timescale/tsbs/pkg/query"
	"github.com/timescale/tsbs/pkg/targets/iotdb/precision"
)

const iotdbTimeFmt = "2006-01-02 15:04:05"

// BaseGenerator contains settings specific for IoTDB
type BaseGenerator struct {
	BasicPath           string // e.g. "root.sg" is basic path of "root.sg.device". default : "root"
	BasicPathLevel      int32  // e.g. 0 for "root", 1 for "root.device"
	SqlDialect          string // "table" (default) or "tree"
	TimestampPrecision  precision.Unit
	SameWithTimescaleDB bool // when true, keep exact TimescaleDB result ordering in table-model SQL
}

// IsTableModel returns true when generating queries for IoTDB's relational table model.
// An empty SqlDialect defaults to "table".
func (g *BaseGenerator) IsTableModel() bool {
	return g.SqlDialect == "" || strings.EqualFold(g.SqlDialect, "table")
}

// ceilTableBound rounds t up to the next discrete tick in UTC so that >= start
// and < end both stay exact on discrete server timestamps.
func (g *BaseGenerator) ceilTableBound(t time.Time) time.Time {
	t = t.UTC()
	unit := g.TimestampPrecision.Duration()
	if remainder := time.Duration(t.Nanosecond()) % unit; remainder != 0 {
		t = t.Add(unit - remainder)
	}
	return t
}

func (g *BaseGenerator) formatTableTime(t time.Time) string {
	t = t.UTC()
	switch g.TimestampPrecision.Duration() {
	case time.Nanosecond:
		return t.Format("2006-01-02T15:04:05.000000000-07:00")
	case time.Microsecond:
		return t.Format("2006-01-02T15:04:05.000000-07:00")
	default:
		return t.Format("2006-01-02T15:04:05.000-07:00")
	}
}

// formatTableBound preserves both >= start and < end on discrete timestamps.
// If a boundary falls between two ticks, the next tick is the first one >= it.
func (g *BaseGenerator) formatTableBound(t time.Time) string {
	return g.formatTableTime(g.ceilTableBound(t))
}

// GenerateEmptyQuery returns an empty query.IoTDB.
func (g *BaseGenerator) GenerateEmptyQuery() query.Query {
	return query.NewIoTDB()
}

// fillInQuery fills the query struct with data.
func (g *BaseGenerator) fillInQuery(qi query.Query, humanLabel, humanDesc, sql string) {
	q := qi.(*query.IoTDB)
	q.HumanLabel = []byte(humanLabel)
	q.HumanDescription = []byte(humanDesc)
	q.SqlQuery = []byte(sql)
}

// fillInAggregation fills the aggregation query struct with data.
func (g *BaseGenerator) fillInAggregation(qi query.Query, humanLabel, humanDesc string,
	aggregationPaths []string, startTime, endTime int64) {
	q := qi.(*query.IoTDB)
	q.HumanLabel = []byte(humanLabel)
	q.HumanDescription = []byte(humanDesc)

	q.AggregatePaths = aggregationPaths
	q.StartTime = startTime
	q.EndTime = endTime
}

// NewDevops creates a new devops use case query generator.
func (g *BaseGenerator) NewDevops(start, end time.Time, scale int) (utils.QueryGenerator, error) {
	core, err := devops.NewCore(start, end, scale)

	if err != nil {
		return nil, err
	}

	d := &Devops{
		BaseGenerator: g,
		Core:          core,
	}

	return d, nil
}

// NewIoT creates a new iot use case query generator (supported in IoTDB table model).
func (g *BaseGenerator) NewIoT(start, end time.Time, scale int) (utils.QueryGenerator, error) {
	if !g.IsTableModel() {
		return nil, fmt.Errorf("use case 'iot' is only supported for IoTDB table model (specify --sql-dialect table)")
	}
	core, err := iot.NewCore(start, end, scale)
	if err != nil {
		return nil, err
	}
	return &IoT{
		BaseGenerator: g,
		Core:          core,
	}, nil
}

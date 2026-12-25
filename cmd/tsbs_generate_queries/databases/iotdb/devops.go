package iotdb

import (
	"fmt"
	"strings"
	"time"

	"github.com/timescale/tsbs/cmd/tsbs_generate_queries/uses/devops"
	"github.com/timescale/tsbs/pkg/query"
)

// TODO: Remove the need for this by continuing to bubble up errors
func panicIfErr(err error) {
	if err != nil {
		panic(err.Error())
	}
}

// Devops produces IoTDB-specific queries for all the devops query types.
type Devops struct {
	*BaseGenerator
	*devops.Core
}

// modifyHostnames makes sure IP address can appear in the path.
// Node names in path can NOT contain "." unless enclosing it within either single quote (') or double quote (").
// In this case, quotes are recognized as part of the node name to avoid ambiguity.
func (d *Devops) modifyHostnames(hostnames []string) []string {
	for i, hostname := range hostnames {
		if strings.Contains(hostname, ".") {
			if !(hostname[:1] == "`" && hostname[len(hostname)-1:] == "`") {
				// not modified yet
				hostnames[i] = "`" + hostnames[i] + "`"
			}
		}
	}
	return hostnames
}

// getHostFromWithHostnames creates FROM SQL statement for multiple hostnames.
// e.g.  A storage group "root.cpu" has two devices.
//
//	Two hostnames are "host1" and "host2"
//	This function returns "root.cpu.host1, root.cpu.host2" (without "FROM")
func (d *Devops) getHostFromWithHostnames(hostnames []string) string {
	hostnames = d.modifyHostnames(hostnames)
	var hostnameClauses []string
	for _, hostname := range hostnames {
		hostnameClauses = append(hostnameClauses, fmt.Sprintf("%s.cpu.%s", d.BasicPath, hostname))
	}
	return strings.Join(hostnameClauses, ", ")
}

// getHostFromString gets multiple random hostnames and creates a FROM SQL statement for these hostnames.
// e.g.  A storage group "root.cpu" has two devices, named "host1" and "host2"
//
//	Two paths for them are "root.cpu.host1" and "root.cpu.host2"
//	This function returns "root.cpu.host1, root.cpu.host2" (without "FROM")
func (d *Devops) getHostFromString(nHosts int) string {
	hostnames, err := d.GetRandomHosts(nHosts)
	panicIfErr(err)
	fromClauses := d.getHostFromWithHostnames(hostnames)
	return fromClauses
}

func (d *Devops) getIotHostList(nHosts int) []string {
	hostnames, err := d.GetRandomHosts(nHosts)
	panicIfErr(err)

	var iotHostnames []string
	for _, hostname := range hostnames {
		iotHostnames = append(iotHostnames, fmt.Sprintf("%s.cpu.%s", d.BasicPath, hostname))
	}
	return iotHostnames
}

// getSelectClausesAggMetrics gets clauses for aggregate functions.
func (d *Devops) getSelectClausesAggMetrics(agg string, metrics []string) []string {
	selectClauses := make([]string, len(metrics))
	for i, m := range metrics {
		selectClauses[i] = fmt.Sprintf("%s(%s)", agg, m)
	}

	return selectClauses
}

// getSelectClausesAggMetricsString gets a whole select clause for aggregate functions.
func (d *Devops) getSelectClausesAggMetricsString(agg string, metrics []string) string {
	selectClauses := d.getSelectClausesAggMetrics(agg, metrics)
	return strings.Join(selectClauses, ", ")
}

func (d *Devops) getAggregatePaths(metrics, fromHosts []string) []string {
	var aggregatePaths []string
	for _, host := range fromHosts {
		for _, metric := range metrics {
			aggregatePaths = append(aggregatePaths, fmt.Sprintf("%s.%s", host, metric))
		}
	}
	return aggregatePaths
}

func (d *Devops) getTableHostWhereWithHostnames(hostnames []string) string {
	hostnameClauses := make([]string, len(hostnames))
	for i, s := range hostnames {
		hostnameClauses[i] = fmt.Sprintf("'%s'", s)
	}
	return fmt.Sprintf("hostname IN (%s)", strings.Join(hostnameClauses, ","))
}

func (d *Devops) getTableHostWhereString(nHosts int) string {
	hostnames, err := d.GetRandomHosts(nHosts)
	panicIfErr(err)
	return d.getTableHostWhereWithHostnames(hostnames)
}

func (d *Devops) getTableSelectClausesAggMetrics(agg string, metrics []string) []string {
	selectClauses := make([]string, len(metrics))
	for i, m := range metrics {
		selectClauses[i] = fmt.Sprintf("%[1]s(%[2]s) AS %[1]s_%[2]s", agg, m)
	}
	return selectClauses
}

// GroupByTime selects the MAX for numMetrics metrics under 'cpu',
// per minute for nhosts hosts,
func (d *Devops) GroupByTime(qi query.Query, nHosts, numMetrics int, timeRange time.Duration) {
	interval := d.Interval.MustRandWindow(timeRange)
	metrics, err := devops.GetCPUMetricsSlice(numMetrics)
	panicIfErr(err)

	humanLabel := fmt.Sprintf("IoTDB %d cpu metric(s), random %4d hosts, random %s by 1m", numMetrics, nHosts, timeRange)
	humanDesc := fmt.Sprintf("%s: %s", humanLabel, interval.StartString())

	if d.IsTableModel() {
		selectClauses := d.getTableSelectClausesAggMetrics("max", metrics)
		sql := fmt.Sprintf(
			"SELECT DATE_BIN(1m, time) AS minute, %s FROM cpu WHERE %s AND time >= %s AND time < %s GROUP BY 1 ORDER BY minute ASC",
			strings.Join(selectClauses, ", "),
			d.getTableHostWhereString(nHosts),
			d.formatTableBound(interval.Start()),
			d.formatTableBound(interval.End()),
		)
		d.fillInQuery(qi, humanLabel, humanDesc, sql)
		return
	}

	iotHosts := d.getIotHostList(nHosts)
	aggregatePaths := d.getAggregatePaths(metrics, iotHosts)

	d.fillInAggregation(qi, humanLabel, humanDesc, aggregatePaths, interval.Start().UnixMilli(), interval.End().UnixMilli())
}

// GroupByTimeAndPrimaryTag selects the AVG of numMetrics metrics under 'cpu' per device per hour for a day
func (d *Devops) GroupByTimeAndPrimaryTag(qi query.Query, numMetrics int) {
	metrics, err := devops.GetCPUMetricsSlice(numMetrics)
	panicIfErr(err)
	interval := d.Interval.MustRandWindow(devops.DoubleGroupByDuration)

	humanLabel := devops.GetDoubleGroupByLabel("IoTDB", numMetrics)
	humanDesc := fmt.Sprintf("%s: %s", humanLabel, interval.StartString())

	if d.IsTableModel() {
		selectClauses := make([]string, numMetrics)
		for i, m := range metrics {
			selectClauses[i] = fmt.Sprintf("avg(%s) AS mean_%s", m, m)
		}
		orderBy := "ORDER BY hostname, hour"
		if d.SameWithTimescaleDB {
			orderBy = "ORDER BY hour, hostname"
		}
		sql := fmt.Sprintf(
			"SELECT DATE_BIN(1h, time) AS hour, hostname, %s FROM cpu WHERE time >= %s AND time < %s GROUP BY 1, 2 %s",
			strings.Join(selectClauses, ", "),
			d.formatTableBound(interval.Start()),
			d.formatTableBound(interval.End()),
			orderBy,
		)
		d.fillInQuery(qi, humanLabel, humanDesc, sql)
		return
	}

	selectClause := d.getSelectClausesAggMetricsString("AVG", metrics)
	sql := ""
	sql = sql + fmt.Sprintf("SELECT %s", selectClause)
	sql = sql + fmt.Sprintf(" FROM %s.cpu.*", d.BasicPath)
	sql = sql + fmt.Sprintf(" GROUP BY ([%s, %s), 1h)", interval.Start().Format(iotdbTimeFmt),
		interval.End().Format(iotdbTimeFmt))

	d.fillInQuery(qi, humanLabel, humanDesc, sql)
}

// LastPointPerHost finds the last row for every host in the dataset
func (d *Devops) LastPointPerHost(qi query.Query) {
	humanLabel := "IoTDB last row per host"
	humanDesc := humanLabel + ": cpu"

	if d.IsTableModel() {
		hostAttrs := []string{
			"region",
			"datacenter",
			"rack",
			"os",
			"arch",
			"team",
			"service",
			"service_version",
			"service_environment",
		}
		metrics := devops.GetAllCPUMetrics()
		lastClauses := make([]string, len(metrics))
		for i, m := range metrics {
			lastClauses[i] = fmt.Sprintf("last_by(%s, time) AS %s", m, m)
		}
		groupCols := "hostname, " + strings.Join(hostAttrs, ", ")
		orderBy := ""
		if d.SameWithTimescaleDB {
			orderBy = " ORDER BY hostname"
		}
		sql := fmt.Sprintf(
			"SELECT %s, last(time) AS last_time, %s FROM cpu GROUP BY %s%s",
			groupCols,
			strings.Join(lastClauses, ", "),
			groupCols,
			orderBy,
		)
		d.fillInQuery(qi, humanLabel, humanDesc, sql)
		return
	}

	sql := fmt.Sprintf("SELECT LAST * FROM %s.cpu.*", d.BasicPath)

	d.fillInQuery(qi, humanLabel, humanDesc, sql)
}

// MaxAllCPU selects the MAX of all metrics under 'cpu' per hour for nhosts hosts,
// e.g. in pseudo-SQL:
//
// SELECT MAX(metric1), ..., MAX(metricN)
// FROM cpu WHERE (hostname = '$HOSTNAME_1' OR ... OR hostname = '$HOSTNAME_N')
// AND time >= '$HOUR_START' AND time < '$HOUR_END'
// GROUP BY hour ORDER BY hour
func (d *Devops) MaxAllCPU(qi query.Query, nHosts int, duration time.Duration) {
	interval := d.Interval.MustRandWindow(duration)

	humanLabel := devops.GetMaxAllLabel("IoTDB", nHosts)
	humanDesc := fmt.Sprintf("%s: %s", humanLabel, interval.StartString())

	if d.IsTableModel() {
		selectClauses := d.getTableSelectClausesAggMetrics("max", devops.GetAllCPUMetrics())
		sql := fmt.Sprintf(
			"SELECT DATE_BIN(1h, time) AS hour, %s FROM cpu WHERE %s AND time >= %s AND time < %s GROUP BY 1 ORDER BY hour",
			strings.Join(selectClauses, ", "),
			d.getTableHostWhereString(nHosts),
			d.formatTableBound(interval.Start()),
			d.formatTableBound(interval.End()),
		)
		d.fillInQuery(qi, humanLabel, humanDesc, sql)
		return
	}

	fromHosts := d.getHostFromString(nHosts)
	selectClause := d.getSelectClausesAggMetricsString("MAX_VALUE", devops.GetAllCPUMetrics())

	sql := ""
	sql = sql + fmt.Sprintf("SELECT %s", selectClause)
	sql = sql + fmt.Sprintf(" FROM %s", fromHosts)
	sql = sql + fmt.Sprintf(" GROUP BY ([%s, %s), 1h), LEVEL=%d",
		interval.Start().Format(iotdbTimeFmt), interval.End().Format(iotdbTimeFmt), d.BasicPathLevel+1)

	d.fillInQuery(qi, humanLabel, humanDesc, sql)
}

// groupByOrderByLimitStartBound computes a minute-aligned lower bound covering the
// last 5 minute buckets strictly before endBound, plus 1 extra minute of slack so
// an empty trailing bucket (for example when query TS_END is 1s past data TS_END)
// still retains all 5 complete non-empty buckets without slicing any bucket.
func (d *Devops) groupByOrderByLimitStartBound(endBound time.Time) time.Time {
	lastBucketStart := endBound.Add(-d.TimestampPrecision.Duration()).Truncate(time.Minute)
	return lastBucketStart.Add(-5 * time.Minute)
}

// GroupByOrderByLimit benchmarks a query that has a time WHERE clause, that groups by a truncated date, orders by that date, and takes a limit:
// SELECT date_trunc('minute', time) AS t, MAX(cpu) FROM cpu
// WHERE time < '$TIME'
// GROUP BY t ORDER BY t DESC
// LIMIT $LIMIT
func (d *Devops) GroupByOrderByLimit(qi query.Query) {
	interval := d.Interval.MustRandWindow(time.Hour)

	humanLabel := "IoTDB max cpu over last 5 min-intervals (random end)"

	if d.IsTableModel() {
		endBound := d.ceilTableBound(interval.End())
		whereClause := fmt.Sprintf("time < %s", d.formatTableTime(endBound))
		if !d.SameWithTimescaleDB {
			startBound := d.groupByOrderByLimitStartBound(endBound)
			whereClause = fmt.Sprintf("time >= %s AND time < %s", d.formatTableTime(startBound), d.formatTableTime(endBound))
		}
		sql := fmt.Sprintf(
			"SELECT DATE_BIN(1m, time) AS minute, max(usage_user) AS max_usage_user FROM cpu WHERE %s GROUP BY 1 ORDER BY minute DESC LIMIT 5",
			whereClause,
		)
		humanDesc := fmt.Sprintf("%s: %s", humanLabel, interval.EndString())
		d.fillInQuery(qi, humanLabel, humanDesc, sql)
		return
	}

	selectClause := d.getSelectClausesAggMetricsString("MAX_VALUE", []string{"usage_user"})

	sql := ""
	sql = sql + fmt.Sprintf("SELECT %s", selectClause)
	sql = sql + fmt.Sprintf(" FROM %s.cpu.*", d.BasicPath)
	startTime := interval.Start()
	endTime := interval.End()
	optimizedStartTime := endTime.Add(time.Second * -300) // 5 mins ago
	if optimizedStartTime.After(startTime) {
		startTime = optimizedStartTime
	}
	sql = sql + fmt.Sprintf(" GROUP BY ([%s, %s), 1m), LEVEL = %d",
		startTime.Format(iotdbTimeFmt), endTime.Format(iotdbTimeFmt), d.BasicPathLevel+1)
	sql = sql + " ORDER BY TIME DESC LIMIT 5"

	humanDesc := fmt.Sprintf("%s: %s", humanLabel, interval.StartString())

	d.fillInQuery(qi, humanLabel, humanDesc, sql)
}

// HighCPUForHosts populates a query that gets CPU metrics when the CPU has high
// usage between a time period for a number of hosts (if 0, it will search all hosts),
// e.g. in pseudo-SQL:
//
// SELECT * FROM cpu
// WHERE usage_user > 90.0
// AND time >= '$TIME_START' AND time < '$TIME_END'
// AND (hostname = '$HOST' OR hostname = '$HOST2'...)
func (d *Devops) HighCPUForHosts(qi query.Query, nHosts int) {
	if d.IsTableModel() {
		hostWhereClause := ""
		if nHosts > 0 {
			hostWhereClause = fmt.Sprintf(" AND %s", d.getTableHostWhereString(nHosts))
		}
		interval := d.Interval.MustRandWindow(devops.HighCPUDuration)

		humanLabel, err := devops.GetHighCPULabel("IoTDB", nHosts)
		panicIfErr(err)
		humanDesc := fmt.Sprintf("%s: %s", humanLabel, interval.StartString())

		sql := fmt.Sprintf(
			"SELECT * FROM cpu WHERE usage_user > 90.0 AND time >= %s AND time < %s%s",
			d.formatTableBound(interval.Start()),
			d.formatTableBound(interval.End()),
			hostWhereClause,
		)
		d.fillInQuery(qi, humanLabel, humanDesc, sql)
		return
	}

	interval := d.Interval.MustRandWindow(devops.HighCPUDuration)

	humanLabel, err := devops.GetHighCPULabel("IoTDB", nHosts)
	panicIfErr(err)
	humanDesc := fmt.Sprintf("%s: %s", humanLabel, interval.StartString())

	var fromHosts string
	if nHosts <= 0 {
		fromHosts = fmt.Sprintf("%s.cpu.*", d.BasicPath)
	} else {
		fromHosts = d.getHostFromString(nHosts)
	}

	sql := "SELECT *"
	sql = sql + fmt.Sprintf(" FROM %s", fromHosts)
	sql = sql + fmt.Sprintf(" WHERE usage_user > 90 AND time >= %s AND time < %s ALIGN BY DEVICE",
		interval.Start().Format(iotdbTimeFmt), interval.End().Format(iotdbTimeFmt))

	d.fillInQuery(qi, humanLabel, humanDesc, sql)
}

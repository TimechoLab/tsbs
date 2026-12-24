package iotdb

import (
	"math/rand"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/timescale/tsbs/cmd/tsbs_generate_queries/uses/devops"
	"github.com/timescale/tsbs/pkg/query"
	"github.com/timescale/tsbs/pkg/targets/iotdb/precision"
)

func TestTableBoundsInUTC(t *testing.T) {
	start := time.Date(2016, 1, 1, 8, 0, 0, 0, time.FixedZone("UTC+8", 8*60*60))
	for _, tc := range []struct {
		unit              precision.Unit
		exact, next, last string
	}{
		{"", "00.000", "00.001", "01.000"},
		{"ms", "00.000", "00.001", "01.000"},
		{"us", "00.000000", "00.000001", "01.000000"},
		{"ns", "00.000000000", "00.000000001", "00.999999999"},
	} {
		t.Run(string(tc.unit), func(t *testing.T) {
			g := BaseGenerator{SqlDialect: "table", TimestampPrecision: tc.unit}
			const prefix = "2016-01-01T00:00:"
			require.Equal(t, prefix+tc.exact+"+00:00", g.formatTableBound(start))
			require.Equal(t, prefix+tc.next+"+00:00", g.formatTableBound(start.Add(time.Nanosecond)))
			require.Equal(t, prefix+tc.last+"+00:00", g.formatTableBound(start.Add(time.Second-time.Nanosecond)))
		})
	}
}

func TestTableDefaultPrecisionKeepsLastMinute(t *testing.T) {
	// This window ends 334898 ns after a sample on the minute.
	rand.Seed(27158)
	start := time.Date(2016, 1, 1, 0, 0, 0, 0, time.UTC)
	base := BaseGenerator{SqlDialect: "table"}
	g, err := base.NewDevops(start, start.Add(48*time.Hour), 40)
	require.NoError(t, err)
	q := base.GenerateEmptyQuery()
	g.(*Devops).GroupByOrderByLimit(q)
	require.Contains(t, string(q.(*query.IoTDB).SqlQuery), "time < 2016-01-02T20:54:00.001+00:00")
}

func TestTableModelGroupByTime(t *testing.T) {
	rand.Seed(123)
	start := time.Unix(0, 0).UTC()
	end := start.Add(2 * time.Hour)
	base := BaseGenerator{SqlDialect: "table", TimestampPrecision: "ns"}
	qg, err := base.NewDevops(start, end, 10)
	require.NoError(t, err)
	dp := qg.(*Devops)

	q := dp.GenerateEmptyQuery()
	dp.GroupByTime(q, 2, 2, time.Hour)
	iq := q.(*query.IoTDB)

	require.Equal(t, int64(0), iq.StartTime)
	require.Equal(t, int64(0), iq.EndTime)
	require.Empty(t, iq.AggregatePaths)
	require.Contains(t, string(iq.SqlQuery), "SELECT DATE_BIN(1m, time) AS minute, max(usage_user) AS max_usage_user, max(usage_system) AS max_usage_system FROM cpu WHERE hostname IN (")
	require.Contains(t, string(iq.SqlQuery), "time >= 1970-01-01T00:16:22.646325489+00:00 AND time < 1970-01-01T01:16:22.646325489+00:00")
	require.Contains(t, string(iq.SqlQuery), "GROUP BY 1 ORDER BY minute ASC")
}

func TestTableModelGroupByTimeAndPrimaryTag(t *testing.T) {
	start := time.Unix(0, 0).UTC()
	end := start.Add(devops.DoubleGroupByDuration).Add(time.Hour)

	const baseSQL = "SELECT DATE_BIN(1h, time) AS hour, hostname, avg(usage_user) AS mean_usage_user, avg(usage_system) AS mean_usage_system, avg(usage_idle) AS mean_usage_idle, avg(usage_nice) AS mean_usage_nice, avg(usage_iowait) AS mean_usage_iowait FROM cpu WHERE time >= 1970-01-01T00:16:22.646325489+00:00 AND time < 1970-01-01T12:16:22.646325489+00:00 GROUP BY 1, 2 "

	for _, tc := range []struct {
		name                string
		sameWithTimescaleDB bool
		expectedOrderBy     string
	}{
		{"default", false, "ORDER BY hostname, hour"},
		{"same-with-timescaledb", true, "ORDER BY hour, hostname"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rand.Seed(123)
			base := BaseGenerator{
				SqlDialect:          "table",
				TimestampPrecision:  "ns",
				SameWithTimescaleDB: tc.sameWithTimescaleDB,
			}
			qg, err := base.NewDevops(start, end, 10)
			require.NoError(t, err)
			dp := qg.(*Devops)

			q := dp.GenerateEmptyQuery()
			dp.GroupByTimeAndPrimaryTag(q, 5)
			iq := q.(*query.IoTDB)

			require.Equal(t, baseSQL+tc.expectedOrderBy, string(iq.SqlQuery))
		})
	}
}

func TestTableModelLastPointPerHost(t *testing.T) {
	const baseSQL = "SELECT hostname, region, datacenter, rack, os, arch, team, service, service_version, service_environment, last(time) AS last_time, last_by(usage_user, time) AS usage_user, last_by(usage_system, time) AS usage_system, last_by(usage_idle, time) AS usage_idle, last_by(usage_nice, time) AS usage_nice, last_by(usage_iowait, time) AS usage_iowait, last_by(usage_irq, time) AS usage_irq, last_by(usage_softirq, time) AS usage_softirq, last_by(usage_steal, time) AS usage_steal, last_by(usage_guest, time) AS usage_guest, last_by(usage_guest_nice, time) AS usage_guest_nice FROM cpu GROUP BY hostname, region, datacenter, rack, os, arch, team, service, service_version, service_environment"

	for _, tc := range []struct {
		name                string
		sameWithTimescaleDB bool
		expectedSuffix      string
	}{
		{"default", false, ""},
		{"same-with-timescaledb", true, " ORDER BY hostname"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := BaseGenerator{
				SqlDialect:          "table",
				TimestampPrecision:  "ns",
				SameWithTimescaleDB: tc.sameWithTimescaleDB,
			}
			qg, err := base.NewDevops(time.Now(), time.Now(), 10)
			require.NoError(t, err)
			dp := qg.(*Devops)

			q := dp.GenerateEmptyQuery()
			dp.LastPointPerHost(q)
			iq := q.(*query.IoTDB)

			require.Equal(t, baseSQL+tc.expectedSuffix, string(iq.SqlQuery))
		})
	}
}

func TestTableModelMaxAllCPU(t *testing.T) {
	rand.Seed(123)
	start := time.Unix(0, 0).UTC()
	end := start.Add(devops.DoubleGroupByDuration).Add(time.Hour)
	base := BaseGenerator{SqlDialect: "table", TimestampPrecision: "ns"}
	qg, err := base.NewDevops(start, end, 10)
	require.NoError(t, err)
	dp := qg.(*Devops)

	q := dp.GenerateEmptyQuery()
	dp.MaxAllCPU(q, 1, devops.MaxAllDuration)
	iq := q.(*query.IoTDB)

	require.Equal(t,
		"SELECT DATE_BIN(1h, time) AS hour, max(usage_user) AS max_usage_user, max(usage_system) AS max_usage_system, max(usage_idle) AS max_usage_idle, max(usage_nice) AS max_usage_nice, max(usage_iowait) AS max_usage_iowait, max(usage_irq) AS max_usage_irq, max(usage_softirq) AS max_usage_softirq, max(usage_steal) AS max_usage_steal, max(usage_guest) AS max_usage_guest, max(usage_guest_nice) AS max_usage_guest_nice FROM cpu WHERE hostname IN ('host_9') AND time >= 1970-01-01T02:16:22.646325489+00:00 AND time < 1970-01-01T10:16:22.646325489+00:00 GROUP BY 1 ORDER BY hour",
		string(iq.SqlQuery),
	)
}

func TestTableModelGroupByOrderByLimit(t *testing.T) {
	start := time.Unix(0, 0).UTC()
	end := start.Add(2 * time.Hour)

	for _, tc := range []struct {
		name                string
		sameWithTimescaleDB bool
		expectedWhere       string
	}{
		{
			name:                "default",
			sameWithTimescaleDB: false,
			expectedWhere:       "time >= 1970-01-01T01:11:00.000000000+00:00 AND time < 1970-01-01T01:16:22.646325489+00:00",
		},
		{
			name:                "same-with-timescaledb",
			sameWithTimescaleDB: true,
			expectedWhere:       "time < 1970-01-01T01:16:22.646325489+00:00",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rand.Seed(123)
			base := BaseGenerator{
				SqlDialect:          "table",
				TimestampPrecision:  "ns",
				SameWithTimescaleDB: tc.sameWithTimescaleDB,
			}
			qg, err := base.NewDevops(start, end, 10)
			require.NoError(t, err)
			dp := qg.(*Devops)

			q := dp.GenerateEmptyQuery()
			dp.GroupByOrderByLimit(q)
			iq := q.(*query.IoTDB)

			require.Equal(t,
				"SELECT DATE_BIN(1m, time) AS minute, max(usage_user) AS max_usage_user FROM cpu WHERE "+tc.expectedWhere+" GROUP BY 1 ORDER BY minute DESC LIMIT 5",
				string(iq.SqlQuery),
			)
		})
	}
}

func TestTableModelGroupByOrderByLimitStartBound(t *testing.T) {
	for _, tc := range []struct {
		name     string
		unit     precision.Unit
		end      time.Time
		wantFrom string
		wantTo   string
	}{
		{
			name:     "ms_sub_tick_after_minute_boundary",
			unit:     "ms",
			end:      time.Date(2016, 1, 4, 0, 0, 0, 500_000, time.UTC),
			wantFrom: "2016-01-03T23:55:00.000+00:00",
			wantTo:   "2016-01-04T00:00:00.001+00:00",
		},
		{
			name:     "ms_exact_minute_boundary",
			unit:     "ms",
			end:      time.Date(2016, 1, 2, 20, 54, 0, 0, time.UTC),
			wantFrom: "2016-01-02T20:48:00.000+00:00",
			wantTo:   "2016-01-02T20:54:00.000+00:00",
		},
		{
			name:     "us_mid_minute",
			unit:     "us",
			end:      time.Date(2016, 1, 2, 20, 54, 15, 100, time.UTC),
			wantFrom: "2016-01-02T20:49:00.000000+00:00",
			wantTo:   "2016-01-02T20:54:15.000001+00:00",
		},
		{
			name:     "ns_exact_minute_boundary",
			unit:     "ns",
			end:      time.Date(2016, 1, 2, 20, 54, 0, 0, time.UTC),
			wantFrom: "2016-01-02T20:48:00.000000000+00:00",
			wantTo:   "2016-01-02T20:54:00.000000000+00:00",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dp := &Devops{BaseGenerator: &BaseGenerator{SqlDialect: "table", TimestampPrecision: tc.unit}}
			endBound := dp.ceilTableBound(tc.end)
			startBound := dp.groupByOrderByLimitStartBound(endBound)
			require.Equal(t, tc.wantFrom, dp.formatTableTime(startBound))
			require.Equal(t, tc.wantTo, dp.formatTableTime(endBound))
		})
	}
}

func TestTableModelHighCPUForHosts(t *testing.T) {
	start := time.Unix(0, 0).UTC()
	end := start.Add(devops.HighCPUDuration).Add(time.Hour)
	base := BaseGenerator{SqlDialect: "table", TimestampPrecision: "ns"}

	t.Run("all hosts", func(t *testing.T) {
		rand.Seed(123)
		qg, err := base.NewDevops(start, end, 10)
		require.NoError(t, err)
		dp := qg.(*Devops)
		q := dp.GenerateEmptyQuery()
		dp.HighCPUForHosts(q, 0)
		iq := q.(*query.IoTDB)
		require.Equal(t,
			"SELECT * FROM cpu WHERE usage_user > 90.0 AND time >= 1970-01-01T00:16:22.646325489+00:00 AND time < 1970-01-01T12:16:22.646325489+00:00",
			string(iq.SqlQuery),
		)
	})

	t.Run("1 host", func(t *testing.T) {
		rand.Seed(123)
		qg, err := base.NewDevops(start, end, 10)
		require.NoError(t, err)
		dp := qg.(*Devops)
		q := dp.GenerateEmptyQuery()
		dp.HighCPUForHosts(q, 1)
		iq := q.(*query.IoTDB)
		require.Equal(t,
			"SELECT * FROM cpu WHERE usage_user > 90.0 AND time >= 1970-01-01T00:54:10.138978746+00:00 AND time < 1970-01-01T12:54:10.138978746+00:00 AND hostname IN ('host_5')",
			string(iq.SqlQuery),
		)
	})
}

package iotdb

import (
	"math/rand"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/timescale/tsbs/pkg/query"
	"github.com/timescale/tsbs/pkg/targets/iotdb/precision"
)

func TestNewIoTRequiresTableDialect(t *testing.T) {
	start := time.Unix(0, 0).UTC()
	end := start.Add(48 * time.Hour)

	treeGen := BaseGenerator{BasicPath: "root", BasicPathLevel: 0, SqlDialect: "tree"}
	_, err := treeGen.NewIoT(start, end, 10)
	require.Error(t, err)

	defaultGen := BaseGenerator{BasicPath: "root", BasicPathLevel: 0}
	qg, err := defaultGen.NewIoT(start, end, 10)
	require.NoError(t, err)
	require.NotNil(t, qg)

	tableGen := BaseGenerator{SqlDialect: "table"}
	qg, err = tableGen.NewIoT(start, end, 10)
	require.NoError(t, err)
	require.NotNil(t, qg)
}

func TestIoTTableQueries(t *testing.T) {
	start := time.Date(2016, 1, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2016, 1, 4, 0, 0, 0, 0, time.UTC)
	base := BaseGenerator{SqlDialect: "table", TimestampPrecision: "us"}

	newIoTGen := func(t *testing.T) *IoT {
		rand.Seed(123)
		qg, err := base.NewIoT(start, end, 10)
		require.NoError(t, err)
		return qg.(*IoT)
	}

	t.Run("LastLocByTruck", func(t *testing.T) {
		g := newIoTGen(t)
		q := g.GenerateEmptyQuery()
		g.LastLocByTruck(q, 1)
		sql := string(q.(*query.IoTDB).SqlQuery)
		require.Contains(t, sql, "SELECT name, driver, last_by(longitude, time) AS longitude, last_by(latitude, time) AS latitude FROM readings WHERE name IN ('truck_")
		require.Contains(t, sql, "GROUP BY name, driver")
	})

	t.Run("LastLocPerTruck", func(t *testing.T) {
		g := newIoTGen(t)
		q := g.GenerateEmptyQuery()
		g.LastLocPerTruck(q)
		sql := string(q.(*query.IoTDB).SqlQuery)
		require.Contains(t, sql, "FROM readings WHERE name IS NOT NULL AND fleet = '")
		require.Contains(t, sql, "GROUP BY name, driver")
	})

	t.Run("TrucksWithLowFuel", func(t *testing.T) {
		g := newIoTGen(t)
		q := g.GenerateEmptyQuery()
		g.TrucksWithLowFuel(q)
		sql := string(q.(*query.IoTDB).SqlQuery)
		require.Contains(t, sql, "last_by(fuel_state, time) AS fuel_state FROM diagnostics")
		require.Contains(t, sql, "WHERE fuel_state < 0.1")
	})

	t.Run("TrucksWithHighLoad", func(t *testing.T) {
		g := newIoTGen(t)
		q := g.GenerateEmptyQuery()
		g.TrucksWithHighLoad(q)
		sql := string(q.(*query.IoTDB).SqlQuery)
		require.Contains(t, sql, "last_by(current_load, time) AS current_load FROM diagnostics")
		require.Contains(t, sql, "current_load / CAST(load_capacity AS DOUBLE) > 0.9")
	})

	t.Run("StationaryTrucks", func(t *testing.T) {
		g := newIoTGen(t)
		q := g.GenerateEmptyQuery()
		g.StationaryTrucks(q)
		sql := string(q.(*query.IoTDB).SqlQuery)
		require.Contains(t, sql, "SELECT name, driver FROM readings WHERE time >= 2016-01-02T17:46:22.646326+00:00 AND time < 2016-01-02T17:56:22.646326+00:00")
		require.Contains(t, sql, "HAVING avg(velocity) < 1")
	})

	t.Run("TrucksWithLongDrivingSessions", func(t *testing.T) {
		g := newIoTGen(t)
		q := g.GenerateEmptyQuery()
		g.TrucksWithLongDrivingSessions(q)
		sql := string(q.(*query.IoTDB).SqlQuery)
		require.Contains(t, sql, "time >= 2016-01-02T02:16:22.646326+00:00 AND time < 2016-01-02T06:16:22.646326+00:00")
		require.Contains(t, sql, "DATE_BIN(10m, time) AS ten_minutes")
		require.Contains(t, sql, "HAVING count(ten_minutes) > 22")
	})

	t.Run("TrucksWithLongDailySessions", func(t *testing.T) {
		g := newIoTGen(t)
		q := g.GenerateEmptyQuery()
		g.TrucksWithLongDailySessions(q)
		sql := string(q.(*query.IoTDB).SqlQuery)
		require.Contains(t, sql, "time >= 2016-01-01T18:16:22.646326+00:00 AND time < 2016-01-02T18:16:22.646326+00:00")
		require.Contains(t, sql, "DATE_BIN(10m, time) AS ten_minutes")
		require.Contains(t, sql, "HAVING count(ten_minutes) > 60")
	})

	t.Run("AvgVsProjectedFuelConsumption", func(t *testing.T) {
		g := newIoTGen(t)
		q := g.GenerateEmptyQuery()
		g.AvgVsProjectedFuelConsumption(q)
		sql := string(q.(*query.IoTDB).SqlQuery)
		require.Contains(t, sql, "avg(CAST(nominal_fuel_consumption AS DOUBLE)) AS projected_fuel_consumption")
		require.Contains(t, sql, "WHERE velocity > 1 AND fleet IS NOT NULL AND nominal_fuel_consumption IS NOT NULL AND name IS NOT NULL GROUP BY fleet")
	})

	t.Run("AvgDailyDrivingDuration", func(t *testing.T) {
		g := newIoTGen(t)
		q := g.GenerateEmptyQuery()
		g.AvgDailyDrivingDuration(q)
		sql := string(q.(*query.IoTDB).SqlQuery)
		require.Contains(t, sql, "WITH ten_minute_driving_sessions AS")
		require.Contains(t, sql, "WHERE name IS NOT NULL")
		require.Contains(t, sql, "DATE_BIN(24h, ten_minutes) AS day")
		require.Contains(t, sql, "avg(hours) AS avg_daily_hours")
	})

	t.Run("AvgDailyDrivingSession", func(t *testing.T) {
		g := newIoTGen(t)
		q := g.GenerateEmptyQuery()
		g.AvgDailyDrivingSession(q)
		sql := string(q.(*query.IoTDB).SqlQuery)
		require.Contains(t, sql, "WITH driver_status AS")
		require.Contains(t, sql, "lag(driving) OVER (PARTITION BY name ORDER BY ten_minutes)")
		require.Contains(t, sql, "lead(ten_minutes) OVER (PARTITION BY name ORDER BY ten_minutes)")
		require.Contains(t, sql, "avg(CAST(stop_time AS INT64) - CAST(start_time AS INT64)) / 1000.0 AS duration")
		require.NotContains(t, sql, "ORDER BY name, 2")

		strictBase := BaseGenerator{SqlDialect: "table", TimestampPrecision: "us", SameWithTimescaleDB: true}
		strictGen, err := strictBase.NewIoT(start, end, 10)
		require.NoError(t, err)
		sq := strictGen.GenerateEmptyQuery()
		strictGen.(*IoT).AvgDailyDrivingSession(sq)
		require.Contains(t, string(sq.(*query.IoTDB).SqlQuery), "GROUP BY name, 2\nORDER BY name, 2")
	})

	t.Run("AvgLoad", func(t *testing.T) {
		g := newIoTGen(t)
		q := g.GenerateEmptyQuery()
		g.AvgLoad(q)
		sql := string(q.(*query.IoTDB).SqlQuery)
		require.Contains(t, sql, "SELECT fleet, model, load_capacity, avg(avg_load / CAST(load_capacity AS DOUBLE)) AS avg_load_percentage")
		require.Contains(t, sql, "GROUP BY fleet, model, load_capacity")
	})

	t.Run("DailyTruckActivity", func(t *testing.T) {
		g := newIoTGen(t)
		q := g.GenerateEmptyQuery()
		g.DailyTruckActivity(q)
		sql := string(q.(*query.IoTDB).SqlQuery)
		require.Contains(t, sql, "SELECT fleet, model, DATE_BIN(24h, ten_minutes) AS day, sum(ten_mins_per_day) / 144 AS daily_activity")
		require.Contains(t, sql, "SELECT DATE_BIN(10m, time) AS ten_minutes, name, fleet, model, count(*) AS ten_mins_per_day")
		require.Contains(t, sql, "GROUP BY 1, name, fleet, model")
		require.Contains(t, sql, "HAVING avg(status) < 1")
		require.Contains(t, sql, "GROUP BY 1, 2, 3")
		require.NotContains(t, sql, "DATE_BIN(24h, time)")
		require.NotContains(t, sql, "ORDER BY day")

		strictBase := BaseGenerator{SqlDialect: "table", TimestampPrecision: "us", SameWithTimescaleDB: true}
		strictGen, err := strictBase.NewIoT(start, end, 10)
		require.NoError(t, err)
		sq := strictGen.GenerateEmptyQuery()
		strictGen.(*IoT).DailyTruckActivity(sq)
		require.Contains(t, string(sq.(*query.IoTDB).SqlQuery), "GROUP BY 1, 2, 3\nORDER BY day")
	})

	t.Run("TruckBreakdownFrequency", func(t *testing.T) {
		g := newIoTGen(t)
		q := g.GenerateEmptyQuery()
		g.TruckBreakdownFrequency(q)
		sql := string(q.(*query.IoTDB).SqlQuery)
		require.Contains(t, sql, "CAST(count_if(status = 0) AS DOUBLE) / count(*) >= 0.5 AS broken_down")
		require.Contains(t, sql, "lead(broken_down) OVER (PARTITION BY name ORDER BY ten_minutes) AS next_broken_down")
		require.Contains(t, sql, "WHERE broken_down = false AND next_broken_down = true")
	})
}

func TestTableSessionDurationInMilliseconds(t *testing.T) {
	for _, tc := range []struct {
		unit       precision.Unit
		conversion string
	}{
		{"", ""},
		{"ms", ""},
		{"us", " / 1000.0"},
		{"ns", " / 1000000.0"},
	} {
		t.Run(string(tc.unit), func(t *testing.T) {
			g := &IoT{BaseGenerator: &BaseGenerator{SqlDialect: "table", TimestampPrecision: tc.unit}}
			q := g.GenerateEmptyQuery()
			g.AvgDailyDrivingSession(q)
			require.Contains(t, string(q.(*query.IoTDB).SqlQuery),
				"avg(CAST(stop_time AS INT64) - CAST(start_time AS INT64))"+tc.conversion+" AS duration")
		})
	}
}

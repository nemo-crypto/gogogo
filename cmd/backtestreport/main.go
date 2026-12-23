package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"gogogo/internal/config"
	"log"
	"strconv"
	"time"

	"gogogo/internal/backtest"
	"gogogo/internal/marketdata"
)

func main() {
	var (
		dsn      = flag.String("dsn", env("DATABASE_DSN", "data.db"), "sqlite database path")
		market   = flag.String("market", "", "optional market filter: perpetual")
		symbol   = flag.String("symbol", "", "optional symbol filter")
		interval = flag.String("interval", "1h", "optional interval filter")
		sortBy   = flag.String("sort", "excess", "sort: excess, total, drawdown, win-rate, gross-win-rate, net-expectancy, trades")
		limit    = flag.Int("limit", 20, "max rows")
	)
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	db, err := marketdata.OpenSQLite(ctx, *dsn)
	if err != nil {
		log.Fatalf("open sqlite database: %v", err)
	}
	defer db.Close()
	if err := backtest.InitSQLiteSchema(ctx, db); err != nil {
		log.Fatalf("init backtest schema: %v", err)
	}

	repo := backtest.NewSQLiteRepository(db)
	records, err := repo.ListRuns(ctx, backtest.ListRunsQuery{
		MarketType: *market,
		Symbol:     *symbol,
		Interval:   *interval,
		SortBy:     *sortBy,
		Limit:      *limit,
	})
	if err != nil {
		log.Fatalf("list runs: %v", err)
	}

	printRecords(records)
}

func printRecords(records []backtest.RunRecord) {
	const layout = "%-5v %-18v %-8v %-8v %9v %9v %9v %8v %7v %9v %9v %9v %10v %10v %9v %10v %10v\n"
	fmt.Printf(layout, "id", "strategy", "symbol", "interval", "return%", "buyhold%", "excess%", "dd%", "trades", "trades/d",
		"netWin%", "grossWin%", "netExp%", "grossExp%", "PF", "costDrag", "funding%")
	for _, record := range records {
		fmt.Printf(layout, record.ID, record.StrategyName, record.Symbol, record.Interval,
			fmt.Sprintf("%.2f", record.TotalReturnPct), fmt.Sprintf("%.2f", record.BuyHoldReturnPct),
			fmt.Sprintf("%.2f", record.ExcessReturnPct), fmt.Sprintf("%.2f", record.MaxDrawdownPct), record.TradeCount,
			metric(record.TradesPerDay, 2), metric(record.NetWinRatePct, 2), fmt.Sprintf("%.2f", record.WinRatePct),
			metric(record.NetExpectancyPct, 4), metric(record.GrossExpectancyPct, 4), metric(record.ProfitFactor, 2),
			metric(record.CostDragPct, 4), metric(record.FundingCostPct, 4))
	}
}

func metric(value sql.NullFloat64, places int) string {
	if !value.Valid {
		return "—"
	}
	return strconv.FormatFloat(value.Float64, 'f', places, 64)
}

func env(key string, fallback string) string {
	return config.Env(key, fallback)
}

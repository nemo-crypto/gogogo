package backtest

import (
	"math"
	"testing"
	"time"

	"gogogo/internal/marketdata"
)

func TestTradeBookFundingAndNetAccounting(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 7, 15, 8, 0, 0, 0, time.UTC)
	rows := []marketdata.FundingRate{
		{FundingTime: at.Add(-time.Hour), FundingRate: "0.7"},
		{FundingTime: at, FundingRate: "0.7"},
		{FundingTime: at.Add(time.Hour), FundingRate: "0.005", MarkPrice: "110"},
		{FundingTime: at.Add(2 * time.Hour), FundingRate: "-0.002", MarkPrice: "90"},
		{FundingTime: at.Add(3 * time.Hour), FundingRate: "0.7"},
	}
	for _, tc := range []struct {
		name     string
		side     float64
		duration time.Duration
		events   int
		funding  float64
	}{
		{"long/no settlement", 1, time.Minute, 0, 0},
		{"long/one settlement", 1, time.Hour, 1, .55},
		{"long/two settlements", 1, 2 * time.Hour, 2, .37},
		{"short/no settlement", -1, time.Minute, 0, 0},
		{"short/one settlement", -1, time.Hour, 1, -.55},
		{"short/two settlements", -1, 2 * time.Hour, 2, -.37},
	} {
		t.Run(tc.name, func(t *testing.T) {
			book, err := newTradeBook(.001, rows)
			if err != nil {
				t.Fatal(err)
			}
			end := at.Add(tc.duration)
			book.open(at, 100, tc.side)
			book.settle(end)
			book.settle(end)
			if book.entry.FundingSettlements != tc.events {
				t.Fatalf("settlements = %d, want %d", book.entry.FundingSettlements, tc.events)
			}
			if tc.funding > 0 && book.maxDrawdown <= .001 {
				t.Fatalf("funding debit not reflected in open-position drawdown: %v", book.maxDrawdown)
			}
			book.close(end, 100+tc.side*.10)
			trade := book.trades[0]
			wantNet := (.999*1.001*.999-1)*100 - tc.funding
			if math.Abs(trade.FundingCostPct-tc.funding) > 1e-9 || math.Abs(trade.NetReturnPct-wantNet) > 1e-9 ||
				math.Abs(book.equity-(1+wantNet/100)) > 1e-9 || math.Abs(trade.ReturnPct-.1) > 1e-9 {
				t.Fatalf("trade %+v, equity %v, want net %v", trade, book.equity, wantNet)
			}
			result := book.result("test", []marketdata.Candle{{OpenTime: at, CloseTime: end}}, []float64{100})
			if (result.NetWinRatePct == 100) != (wantNet > 0) || result.WinRatePct != 100 ||
				math.Abs(result.NetExpectancyPct-wantNet) > 1e-9 || result.CostDragPct <= 0 {
				t.Fatalf("unexpected metrics: %+v", result)
			}
		})
	}
}

func TestRunSMACrossoverBooksFundingAtClose(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 7, 15, 0, 0, 0, 0, time.UTC)
	candles := testBacktestCandlesWithRanges(start,
		[]float64{100, 100, 101, 102, 101, 100},
		[]float64{100, 100, 101, 102, 101, 100},
		[]float64{100, 100, 101, 102, 101, 100},
	)
	result, err := RunSMACrossover(candles, SMAConfig{
		FastWindow: 1, SlowWindow: 2,
		FundingRates: []marketdata.FundingRate{
			{FundingTime: candles[3].CloseTime, FundingRate: "0.9"},
			{FundingTime: candles[5].CloseTime, FundingRate: "0.01", MarkPrice: "102"},
			{FundingTime: candles[5].CloseTime.Add(time.Second), FundingRate: "0.9"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Trades) != 1 {
		t.Fatalf("trades: %+v", result.Trades)
	}
	trade := result.Trades[0]
	if !trade.EntryTime.Equal(candles[3].CloseTime) || !trade.ExitTime.Equal(candles[5].CloseTime) ||
		trade.FundingSettlements != 1 || math.Abs(trade.FundingCostPct-1) > 1e-9 {
		t.Fatalf("wrong trade settlement: %+v", trade)
	}
}

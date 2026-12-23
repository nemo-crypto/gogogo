package backtest

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"time"

	"gogogo/internal/marketdata"
)

type fundingEvent struct {
	at   time.Time
	rate float64
	mark float64
}

func fundingEvents(rows []marketdata.FundingRate) ([]fundingEvent, error) {
	events := make([]fundingEvent, 0, len(rows))
	for _, row := range rows {
		rate, err := strconv.ParseFloat(row.FundingRate, 64)
		if err != nil || math.IsNaN(rate) || math.IsInf(rate, 0) || row.FundingTime.IsZero() {
			return nil, fmt.Errorf("invalid funding event at %s: rate %q", row.FundingTime, row.FundingRate)
		}
		mark := 0.0
		if row.MarkPrice != "" && row.MarkPrice != "0" {
			mark, err = strconv.ParseFloat(row.MarkPrice, 64)
			if err != nil || mark < 0 || math.IsNaN(mark) || math.IsInf(mark, 0) {
				return nil, fmt.Errorf("invalid funding mark at %s: %q", row.FundingTime, row.MarkPrice)
			}
		}
		events = append(events, fundingEvent{at: row.FundingTime, rate: rate, mark: mark})
	}
	sort.Slice(events, func(i, j int) bool { return events[i].at.Before(events[j].at) })
	for i := 1; i < len(events); i++ {
		if events[i].at.Equal(events[i-1].at) {
			return nil, fmt.Errorf("duplicate funding event at %s", events[i].at)
		}
	}
	return events, nil
}

type tradeBook struct {
	equity, peak, maxDrawdown float64
	events                    []fundingEvent
	trades                    []Trade
	entry                     Trade
	entryEquity, side, cost   float64
	funding                   float64
	cursor                    int
}

func newTradeBook(cost float64, rows []marketdata.FundingRate) (*tradeBook, error) {
	events, err := fundingEvents(rows)
	if err != nil {
		return nil, err
	}
	return &tradeBook{equity: 1, peak: 1, cost: cost, events: events}, nil
}

func (b *tradeBook) markEquity(value float64) {
	b.equity = value
	b.peak = math.Max(b.peak, value)
	b.maxDrawdown = math.Max(b.maxDrawdown, (b.peak-value)/b.peak)
}

func (b *tradeBook) open(at time.Time, price, side float64) {
	b.entry = Trade{EntryTime: at, EntryPrice: price}
	b.entryEquity, b.side, b.funding = b.equity, side, 0
	for b.cursor < len(b.events) && !b.events[b.cursor].at.After(at) {
		b.cursor++
	}
	b.markEquity(b.entryEquity * (1 - b.cost))
}

// Funding is booked once for settlements in (entry, exit]. A missing mark uses
// entry notional as the proxy, and the CLI reports affected rows.
func (b *tradeBook) settle(until time.Time) {
	for b.cursor < len(b.events) && !b.events[b.cursor].at.After(until) {
		event := b.events[b.cursor]
		mark := event.mark
		if mark == 0 {
			mark = b.entry.EntryPrice
		}
		payment := b.side * event.rate * mark / b.entry.EntryPrice
		b.funding += payment
		b.entry.FundingSettlements++
		b.markEquity(b.equity - b.entryEquity*payment)
		b.cursor++
	}
}

func (b *tradeBook) close(at time.Time, price float64) {
	b.settle(at)
	gross := b.side * (price - b.entry.EntryPrice) / b.entry.EntryPrice
	afterCosts := (1-b.cost)*(1+gross)*(1-b.cost) - 1
	cost := gross - afterCosts
	net := afterCosts - b.funding
	b.entry.ExitTime, b.entry.ExitPrice = at, price
	b.entry.ReturnPct = gross * 100
	b.entry.NetReturnPct = net * 100
	b.entry.NetPnL = b.entryEquity * net
	b.entry.TradingCostPct = cost * 100
	b.entry.FundingCostPct = b.funding * 100
	b.trades = append(b.trades, b.entry)
	b.markEquity(b.entryEquity * (1 + net))
}

func (b *tradeBook) result(name string, candles []marketdata.Candle, prices []float64) Result {
	first, last := candles[0], candles[len(candles)-1]
	buyHold := (prices[len(prices)-1]/prices[0] - 1) * 100
	result := Result{
		StrategyName: name, Symbol: first.Symbol, Interval: first.Interval,
		Start: first.OpenTime, End: closeTime(last),
		InitialEquity: 1, FinalEquity: b.equity, TotalReturnPct: (b.equity - 1) * 100,
		BuyHoldReturnPct: buyHold, ExcessReturnPct: (b.equity-1)*100 - buyHold,
		MaxDrawdownPct: b.maxDrawdown * 100, Trades: b.trades, WinRatePct: winRate(b.trades),
	}
	var wins int
	var profits, losses float64
	withoutFees := 1.0
	for _, trade := range b.trades {
		result.GrossExpectancyPct += trade.ReturnPct
		result.NetExpectancyPct += trade.NetReturnPct
		result.FundingCostPct += trade.FundingCostPct
		withoutFees *= 1 + (trade.ReturnPct-trade.FundingCostPct)/100
		if trade.NetReturnPct > 0 {
			wins++
		}
		profits += math.Max(0, trade.NetPnL)
		losses += math.Max(0, -trade.NetPnL)
	}
	if count := float64(len(b.trades)); count > 0 {
		result.NetWinRatePct = float64(wins) / count * 100
		result.GrossExpectancyPct /= count
		result.NetExpectancyPct /= count
	}
	if losses > 0 {
		result.ProfitFactor = profits / losses
	} else if profits > 0 {
		result.ProfitFactor = math.Inf(1)
	}
	result.CostDragPct = (withoutFees - b.equity) * 100
	if window := result.End.Sub(result.Start); window > 0 {
		result.TradesPerDay = float64(len(b.trades)) * 24 / window.Hours()
	}
	return result
}

func closeTime(candle marketdata.Candle) time.Time {
	if !candle.CloseTime.IsZero() {
		return candle.CloseTime
	}
	// Raw/synthetic callers can omit CloseTime, including older fixtures.
	duration, _ := marketdata.IntervalDuration(candle.Interval)
	return candle.OpenTime.Add(duration)
}

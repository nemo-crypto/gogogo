package dashboard

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gogogo/internal/storage"

	_ "modernc.org/sqlite"
)

func TestDashboardAPI(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()

	if err := storage.InitSQLiteSchema(context.Background(), db); err != nil {
		t.Fatalf("init schema: %v", err)
	}
	seedDashboardData(t, db)

	server := NewServer(db, "")
	request := httptest.NewRequest(http.MethodGet, "/api/dashboard?exchange=onebullex&market=perpetual&symbol=BTCUSDT&interval=1h&limit=20", nil)
	response := httptest.NewRecorder()
	server.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}

	var data Data
	if err := json.NewDecoder(response.Body).Decode(&data); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got := len(data.PriceSeries); got != 2 {
		t.Fatalf("price series length = %d, want 2", got)
	}
	if data.Counts["candles"] != 2 {
		t.Fatalf("candles count = %d, want 2", data.Counts["candles"])
	}
	if len(data.Backtests) != 1 {
		t.Fatalf("backtests length = %d, want 1", len(data.Backtests))
	}
	if len(data.Positions) != 1 {
		t.Fatalf("positions length = %d, want 1", len(data.Positions))
	}
	if data.Positions[0].MarkPrice != 64000 {
		t.Fatalf("position mark price = %.2f, want latest mark 64000", data.Positions[0].MarkPrice)
	}
	if data.Positions[0].MarkPriceSource != "latest_mark_price" {
		t.Fatalf("position mark source = %q, want latest_mark_price", data.Positions[0].MarkPriceSource)
	}
}

func TestDashboardAPICachesShortLivedResponse(t *testing.T) {
	t.Setenv("DASHBOARD_CACHE_TTL", "10s")
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()

	if err := storage.InitSQLiteSchema(context.Background(), db); err != nil {
		t.Fatalf("init schema: %v", err)
	}
	seedDashboardData(t, db)

	server := NewServer(db, "")
	request := httptest.NewRequest(http.MethodGet, "/api/dashboard?exchange=onebullex&market=perpetual&symbol=BTCUSDT&interval=1h&limit=20", nil)
	first := httptest.NewRecorder()
	server.Routes().ServeHTTP(first, request)
	if first.Code != http.StatusOK {
		t.Fatalf("first status = %d, body = %s", first.Code, first.Body.String())
	}

	now := time.Date(2026, 7, 12, 3, 0, 0, 0, time.UTC)
	if _, err := db.ExecContext(context.Background(), `
INSERT INTO candles (
	exchange, market_type, symbol, interval, open_time, close_time,
	open_price, high_price, low_price, close_price, volume, quote_volume,
	trade_count, source, created_at, updated_at
) VALUES (
	'onebullex', 'perpetual', 'BTCUSDT', '1h', ?, ?, '112', '120', '111', '118', '8', '900', 8, 'test', ?, ?
);
`, now, now.Add(time.Hour), now, now); err != nil {
		t.Fatalf("insert extra candle: %v", err)
	}

	second := httptest.NewRecorder()
	server.Routes().ServeHTTP(second, request)
	if second.Code != http.StatusOK {
		t.Fatalf("second status = %d, body = %s", second.Code, second.Body.String())
	}
	var data Data
	if err := json.NewDecoder(second.Body).Decode(&data); err != nil {
		t.Fatalf("decode cached response: %v", err)
	}
	if data.Counts["candles"] != 2 {
		t.Fatalf("cached candle count = %d, want 2", data.Counts["candles"])
	}
}

func TestDashboardCacheEvictsExpiredAndOldEntries(t *testing.T) {
	t.Setenv("DASHBOARD_CACHE_TTL", "5m")
	server := NewServer(nil, "")
	expired := dashboardQuery{Symbol: "EXPIRED"}
	server.dashCache[expired] = dashboardCacheEntry{expiresAt: time.Now().Add(-time.Minute)}

	for i := 1; i <= dashboardCacheCapacity; i++ {
		server.storeDashboardCache(dashboardQuery{Limit: i}, Data{})
	}
	if _, exists := server.dashCache[expired]; exists {
		t.Fatal("expired query remained in the cache")
	}
	oldest := dashboardQuery{Limit: 1}
	server.dashCache[oldest] = dashboardCacheEntry{expiresAt: time.Now().Add(time.Minute)}

	newest := dashboardQuery{Limit: dashboardCacheCapacity + 1}
	server.storeDashboardCache(newest, Data{})
	server.storeDashboardCache(newest, Data{})
	if len(server.dashCache) != dashboardCacheCapacity {
		t.Fatalf("cache contains %d entries, want %d", len(server.dashCache), dashboardCacheCapacity)
	}
	if _, exists := server.cachedDashboard(oldest); exists {
		t.Fatal("oldest cache entry was not evicted")
	}
	if _, exists := server.cachedDashboard(newest); !exists {
		t.Fatal("new query was not cached")
	}
}

func TestDashboardPage(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()

	server := NewServer(db, "")
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()
	server.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d", response.Code)
	}
	if contentType := response.Header().Get("Content-Type"); contentType != "text/html; charset=utf-8" {
		t.Fatalf("content type = %q", contentType)
	}
}

func TestLoadMarketCoverageDoesNotBlockWithSingleSQLiteConnection(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	if err := storage.InitSQLiteSchema(context.Background(), db); err != nil {
		t.Fatalf("init schema: %v", err)
	}
	seedDashboardData(t, db)

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	records, err := NewServer(db, "").loadMarketCoverage(ctx)
	if err != nil {
		t.Fatalf("load market coverage: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("market coverage length = %d, want 1", len(records))
	}
	if records[0].LastClose != 112 {
		t.Fatalf("last close = %.2f, want 112", records[0].LastClose)
	}
}

func TestDashboardFiltersLegacyPaperPositionSnapshots(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()

	if err := storage.InitSQLiteSchema(context.Background(), db); err != nil {
		t.Fatalf("init schema: %v", err)
	}
	now := time.Date(2026, 7, 13, 0, 0, 0, 0, time.UTC)
	_, err = db.ExecContext(context.Background(), `
INSERT INTO positions (
	account_id, exchange, market_type, symbol, position_side, quantity, entry_price,
	mark_price, liquidation_price, leverage, margin_mode, unrealized_pnl, notional,
	liquidation_distance_pct, snapshot_time, created_at
) VALUES
	('paper', 'onebullex', 'perpetual', 'BTCUSDT', 'long', 0.01, 60000,
		61000, 50000, 2, 'isolated', 10, 610, 18, ?, ?);
`, now.Add(-time.Hour), now.Add(-time.Hour))
	if err != nil {
		t.Fatalf("seed positions: %v", err)
	}

	server := NewServer(db, "")
	request := httptest.NewRequest(http.MethodGet, "/api/dashboard?exchange=onebullex&market=perpetual&symbol=BTCUSDT&interval=1m", nil)
	response := httptest.NewRecorder()
	server.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	var data Data
	if err := json.NewDecoder(response.Body).Decode(&data); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(data.Positions) != 0 {
		t.Fatalf("positions length = %d, want 0; positions = %+v", len(data.Positions), data.Positions)
	}
}

func TestDashboardUsesLatestMarkForPerpetualPaperPosition(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()

	if err := storage.InitSQLiteSchema(context.Background(), db); err != nil {
		t.Fatalf("init schema: %v", err)
	}
	now := time.Date(2026, 7, 13, 0, 45, 0, 0, time.UTC)
	_, err = db.ExecContext(context.Background(), `
INSERT INTO mark_prices (
	exchange, symbol, event_time, mark_price, index_price, estimated_settle_price,
	next_funding_time, created_at
) VALUES (
	'onebullex', 'BTCUSDT', ?, '63650', '63670', '0', ?, ?
);

INSERT INTO positions (
	account_id, exchange, market_type, symbol, position_side, quantity, entry_price,
	mark_price, liquidation_price, leverage, margin_mode, unrealized_pnl, notional,
	liquidation_distance_pct, snapshot_time, created_at
) VALUES
	('paper', 'onebullex', 'perpetual', 'BTCUSDT', 'short', 0.01, 63713.8,
		63650, 0, 1, 'paper', 0.638, 636.5, 0, ?, ?);
`, now, now.Add(8*time.Hour), now, now, now)
	if err != nil {
		t.Fatalf("seed perpetual position: %v", err)
	}

	server := NewServer(db, "")
	request := httptest.NewRequest(http.MethodGet, "/api/dashboard?exchange=onebullex&market=perpetual&symbol=BTCUSDT&interval=1m", nil)
	response := httptest.NewRecorder()
	server.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	var data Data
	if err := json.NewDecoder(response.Body).Decode(&data); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(data.Positions) != 1 {
		t.Fatalf("positions length = %d, want 1; positions = %+v", len(data.Positions), data.Positions)
	}
	if data.Positions[0].MarketType != "perpetual" {
		t.Fatalf("position market type = %q, want perpetual", data.Positions[0].MarketType)
	}
	if data.Positions[0].PositionSide != "short" {
		t.Fatalf("position side = %q, want short", data.Positions[0].PositionSide)
	}
	if data.Positions[0].MarkPriceSource != "latest_mark_price" {
		t.Fatalf("mark source = %q, want latest_mark_price", data.Positions[0].MarkPriceSource)
	}
}

func TestTablePreviewAPI(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()

	if err := storage.InitSQLiteSchema(context.Background(), db); err != nil {
		t.Fatalf("init schema: %v", err)
	}
	seedDashboardData(t, db)

	server := NewServer(db, "")
	request := httptest.NewRequest(http.MethodGet, "/api/table?name=backtest_runs&limit=5", nil)
	response := httptest.NewRecorder()
	server.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	var preview TablePreview
	if err := json.NewDecoder(response.Body).Decode(&preview); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if preview.Name != "backtest_runs" {
		t.Fatalf("table name = %q", preview.Name)
	}
	if preview.TotalRows != 1 {
		t.Fatalf("total rows = %d, want 1", preview.TotalRows)
	}
	if len(preview.Rows) != 1 {
		t.Fatalf("rows length = %d, want 1", len(preview.Rows))
	}
	if preview.Rows[0]["strategy_name"] != "sma_crossover_12_48" {
		t.Fatalf("strategy name = %q", preview.Rows[0]["strategy_name"])
	}
}

func TestTablePreviewRejectsUnsupportedTable(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()

	server := NewServer(db, "")
	request := httptest.NewRequest(http.MethodGet, "/api/table?name=sqlite_master", nil)
	response := httptest.NewRecorder()
	server.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}

func TestLoadExecutionStatsUsesLatestStrategy(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	if err := storage.InitSQLiteSchema(ctx, db); err != nil {
		t.Fatalf("init schema: %v", err)
	}
	now := time.Date(2026, 7, 16, 1, 0, 0, 0, time.UTC)
	_, err = db.ExecContext(ctx, `
INSERT INTO signals (
	strategy_id, exchange, market_type, symbol, signal_time, action, confidence, created_at
) VALUES
	('old-strategy', 'onebullex', 'perpetual', 'BTCUSDT', ?, 'buy', 0.8, ?),
	('current-strategy', 'onebullex', 'perpetual', 'BTCUSDT', ?, 'buy', 0.8, ?),
	('current-strategy', 'onebullex', 'perpetual', 'BTCUSDT', ?, 'hold', 0.2, ?);

INSERT INTO paper_positions (
	account_id, strategy_id, exchange, market_type, symbol, position_side,
	quantity, entry_price, mark_price, status, opened_at, updated_at
) VALUES
	('paper', 'old-strategy', 'onebullex', 'perpetual', 'BTCUSDT', 'long', 0.01, 60000, 60100, 'closed', ?, ?),
	('paper', 'current-strategy', 'onebullex', 'perpetual', 'BTCUSDT', 'long', 0.01, 60000, 60100, 'closed', ?, ?),
	('paper', 'current-strategy', 'onebullex', 'perpetual', 'BTCUSDT', 'short', 0.01, 60200, 60100, 'open', ?, ?);

INSERT INTO orders (
	account_id, strategy_id, exchange, market_type, symbol, client_order_id,
	side, order_type, price, quantity, status, risk_decision, risk_reason, created_at, updated_at
) VALUES
	('paper', 'old-strategy', 'onebullex', 'perpetual', 'BTCUSDT', 'old-1', 'buy', 'market', 60000, 0.01, 'risk_halted', 'halt', 'old', ?, ?),
	('paper', 'current-strategy', 'onebullex', 'perpetual', 'BTCUSDT', 'cur-1', 'buy', 'market', 60000, 0.01, 'dry_run_accepted', 'allow', '', ?, ?),
	('paper', 'current-strategy', 'onebullex', 'perpetual', 'BTCUSDT', 'cur-2', 'sell', 'market', 60100, 0.01, 'filled', 'allow', '', ?, ?),
	('paper', 'current-strategy', 'onebullex', 'perpetual', 'BTCUSDT', 'cur-3', 'buy', 'market', 60200, 0.01, 'risk_halted', 'halt', 'consecutive_loss_halt', ?, ?),
	('paper', 'current-strategy', 'onebullex', 'perpetual', 'BTCUSDT', 'cur-4', 'buy', 'market', 60300, 0.01, 'risk_rejected', 'reject', 'insufficient_margin', ?, ?);
`, now.Add(-time.Hour), now.Add(-time.Hour),
		now, now,
		now.Add(time.Minute), now.Add(time.Minute),
		now, now,
		now, now,
		now, now,
		now, now,
		now, now,
		now, now,
		now, now,
		now, now)
	if err != nil {
		t.Fatalf("seed execution stats: %v", err)
	}

	stats, err := NewServer(db, "").loadExecutionStats(ctx, dashboardQuery{
		Exchange:   "onebullex",
		MarketType: "perpetual",
		Symbol:     "BTCUSDT",
	})
	if err != nil {
		t.Fatalf("load execution stats: %v", err)
	}
	if stats.PaperPositions != 2 || stats.PaperClosed != 1 || stats.PaperOpen != 1 {
		t.Fatalf("paper stats = %+v, want positions=2 closed=1 open=1", stats)
	}
	if stats.AcceptedOrders != 2 || stats.RiskHaltedOrders != 1 || stats.RiskRejectedOrders != 1 || stats.EntrySignals != 1 {
		t.Fatalf("order/signal stats = %+v, want accepted=2 halted=1 rejected=1 entry=1", stats)
	}
}

func TestParseRuntimeReadyFields(t *testing.T) {
	fields := parseRuntimeReadyFields("2026-07-16T01:00:00Z ready RUN_ID=123 ONEBULLEX_LIVE_TRADING=true SUBMIT_EXCHANGE=false SYMBOL=BTCUSDT ACCOUNT=paper-live-main LIVE_ACCOUNT=live-main")
	if fields["ACCOUNT"] != "paper-live-main" {
		t.Fatalf("ACCOUNT = %q", fields["ACCOUNT"])
	}
	if fields["ONEBULLEX_LIVE_TRADING"] != "true" || fields["SUBMIT_EXCHANGE"] != "false" {
		t.Fatalf("runtime flags = %#v", fields)
	}
}

func seedDashboardData(t *testing.T, db *sql.DB) {
	t.Helper()
	now := time.Date(2026, 7, 12, 0, 0, 0, 0, time.UTC)
	_, err := db.ExecContext(context.Background(), `
INSERT INTO candles (
	exchange, market_type, symbol, interval, open_time, close_time,
	open_price, high_price, low_price, close_price, volume, quote_volume,
	trade_count, source, created_at, updated_at
) VALUES
	('onebullex', 'perpetual', 'BTCUSDT', '1h', ?, ?, '100', '110', '95', '105', '10', '1000', 10, 'test', ?, ?),
	('onebullex', 'perpetual', 'BTCUSDT', '1h', ?, ?, '105', '115', '100', '112', '12', '1300', 12, 'test', ?, ?);

INSERT INTO backtest_runs (
	strategy_name, exchange, market_type, symbol, interval, start_time, end_time,
	fast_window, slow_window, fee_rate, initial_equity, final_equity, total_return_pct,
	buy_hold_return_pct, excess_return_pct, max_drawdown_pct, trade_count, win_rate_pct, created_at
) VALUES (
	'sma_crossover_12_48', 'onebullex', 'perpetual', 'BTCUSDT', '1h', ?, ?, 12, 48,
	0.001, 10000, 10100, 1, 0.5, 0.5, 2, 3, 66.6, ?
);

INSERT INTO positions (
	account_id, exchange, market_type, symbol, position_side, quantity, entry_price,
	mark_price, liquidation_price, leverage, margin_mode, unrealized_pnl, notional,
	liquidation_distance_pct, snapshot_time, created_at
) VALUES (
	'live-readonly', 'onebullex', 'perpetual', 'BTCUSDT', 'long', 0.01, 60000,
	61000, 50000, 2, 'isolated', 10, 610, 18, ?, ?
);

INSERT INTO mark_prices (
	exchange, symbol, event_time, mark_price, index_price, estimated_settle_price,
	next_funding_time, created_at
) VALUES (
	'onebullex', 'BTCUSDT', ?, '64000', '63990', '0', ?, ?
);
`, now, now.Add(time.Hour), now, now,
		now.Add(time.Hour), now.Add(2*time.Hour), now, now,
		now, now, now,
		now, now,
		now, now.Add(8*time.Hour), now)
	if err != nil {
		t.Fatalf("seed data: %v", err)
	}
}

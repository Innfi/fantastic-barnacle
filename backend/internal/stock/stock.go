// Package stock holds the domain vocabulary: symbols, markets, quotes and
// candles. It does no I/O and knows nothing about where the data comes from;
// see package provider for that.
package stock

import "errors"

// Errors for bad caller input. Their text is written for users: the API shows
// it to clients.
var (
	ErrInvalidSymbol   = errors.New("invalid symbol")
	ErrInvalidArgument = errors.New("invalid argument") // unknown range, bad interval, empty query
)

// Quote is a point-in-time price snapshot.
type Quote struct {
	Symbol        Symbol  `json:"symbol"`
	Name          string  `json:"name"`
	Exchange      string  `json:"exchange"`
	Currency      string  `json:"currency"` // ISO 4217: USD | KRW
	Price         float64 `json:"price"`
	PrevClose     float64 `json:"prevClose"`
	Change        float64 `json:"change"`
	ChangePercent float64 `json:"changePercent"`
	DayHigh       float64 `json:"dayHigh"`
	DayLow        float64 `json:"dayLow"`
	Volume        int64   `json:"volume"`
	MarketTime    int64   `json:"marketTime"` // unix seconds of last trade
	Source        string  `json:"source"`
	Stale         bool    `json:"stale"` // set by the cache decorator when serving an expired entry
}

// Candle is one OHLCV bar. Time is the bar's start, unix seconds.
type Candle struct {
	Time   int64   `json:"time"`
	Open   float64 `json:"open"`
	High   float64 `json:"high"`
	Low    float64 `json:"low"`
	Close  float64 `json:"close"`
	Volume int64   `json:"volume"`
	// AdjClose is Close adjusted for dividends as well as splits; 0 when the
	// source doesn't supply it. Used by internal/analysis, not sent to clients.
	AdjClose float64 `json:"-"`
}

// Series is a symbol's candle history for one range/interval.
type Series struct {
	Symbol   Symbol   `json:"symbol"`
	Currency string   `json:"currency"`
	Range    Range    `json:"range"`
	Interval Interval `json:"interval"`
	Candles  []Candle `json:"candles"` // ascending by Time
	Source   string   `json:"source"`
	Stale    bool     `json:"stale"`
}

// SearchResult is one symbol match.
type SearchResult struct {
	Symbol   Symbol `json:"symbol"`
	Name     string `json:"name"`
	Exchange string `json:"exchange"`
	Type     string `json:"type"` // EQUITY | ETF
}

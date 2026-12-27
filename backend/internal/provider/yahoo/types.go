package yahoo

// Wire types for Yahoo's JSON. Only fields we use are declared.

type chartResponse struct {
	Chart struct {
		Result []chartResult `json:"result"`
		Error  *apiError     `json:"error"`
	} `json:"chart"`
}

type apiError struct {
	Code        string `json:"code"`
	Description string `json:"description"`
}

type chartResult struct {
	Meta       chartMeta `json:"meta"`
	Timestamp  []int64   `json:"timestamp"`
	Indicators struct {
		Quote []struct {
			Open   []*float64 `json:"open"`
			High   []*float64 `json:"high"`
			Low    []*float64 `json:"low"`
			Close  []*float64 `json:"close"`
			Volume []*float64 `json:"volume"` // float: Yahoo occasionally emits 1.0e7 style values
		} `json:"quote"`
		AdjClose []struct { // daily and weekly only
			AdjClose []*float64 `json:"adjclose"`
		} `json:"adjclose"`
	} `json:"indicators"`
}

type chartMeta struct {
	Symbol                     string   `json:"symbol"`
	Currency                   string   `json:"currency"`
	ExchangeName               string   `json:"exchangeName"`
	FullExchangeName           string   `json:"fullExchangeName"`
	InstrumentType             string   `json:"instrumentType"`
	LongName                   string   `json:"longName"`
	ShortName                  string   `json:"shortName"`
	RegularMarketPrice         float64  `json:"regularMarketPrice"`
	RegularMarketTime          int64    `json:"regularMarketTime"`
	RegularMarketDayHigh       float64  `json:"regularMarketDayHigh"`
	RegularMarketDayLow        float64  `json:"regularMarketDayLow"`
	RegularMarketVolume        int64    `json:"regularMarketVolume"`
	RegularMarketChangePercent *float64 `json:"regularMarketChangePercent"`
	PreviousClose              float64  `json:"previousClose"` // only present for range=1d
}

type searchResponse struct {
	Quotes []searchQuote `json:"quotes"`
}

type searchQuote struct {
	Symbol    string `json:"symbol"`
	ShortName string `json:"shortname"`
	LongName  string `json:"longname"`
	QuoteType string `json:"quoteType"`
	Exchange  string `json:"exchange"`
	ExchDisp  string `json:"exchDisp"`
}

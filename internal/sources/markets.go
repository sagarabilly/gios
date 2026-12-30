package sources

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"gios/internal/egress"
	"gios/internal/markets"
	"gios/internal/model"
)

// ---------------------------------------------------------------- what is followed

// Exchanges sell their live share prices, and forbid passing them on. What is
// free are tokens: each stands for one real share and trades day and night on
// Kraken and elsewhere, close to the share's own price. Everything here that
// is called a share or a fund is such a token, and the interface says so. Only
// with a key of the reader's own does Finnhub tell the prices of the shares.

type instrument struct {
	id, name, what, group, iso3, unit string
	places                            int
	kraken                            string // symbol in Kraken's live stream
	gecko                             string // identifier at CoinGecko
	future                            string // Kraken's index of a commodity
	cross                             string // currency pairs at GMO Coin, one divided by the other
}

var instruments = []instrument{
	// Whole markets
	{"SPY", "S&P 500", "500 large US companies", "index", "USA", "$", 2, "SPYx/USD", "sp500-xstock", "", ""},
	{"QQQ", "Nasdaq 100", "100 large US technology companies", "index", "USA", "$", 2, "QQQx/USD", "nasdaq-xstock", "", ""},
	{"IWM", "Russell 2000", "2,000 small US companies", "index", "USA", "$", 2, "", "ishares-russell-2000-etf-ondo-tokenized-etf", "", ""},
	{"FXI", "China", "50 large Chinese companies", "index", "CHN", "$", 2, "", "ishares-china-large-cap-etf-ondo-tokenized", "", ""},
	{"EWJ", "Japan", "MSCI Japan, 180 companies", "index", "JPN", "$", 2, "", "ishares-msci-japan-etf-ondo-tokenized", "", ""},
	{"INDA", "India", "MSCI India, 160 companies", "index", "IND", "$", 2, "", "ishares-msci-india-etf-ondo-tokenized", "", ""},
	{"EWZ", "Brazil", "MSCI Brazil, 45 companies", "index", "BRA", "$", 2, "", "ishares-msci-brazil-etf-ondo-tokenized", "", ""},
	{"EWY", "South Korea", "MSCI Korea, 80 companies", "index", "KOR", "$", 2, "", "ishares-msci-south-korea-etf-ondo-tokenized", "", ""},
	{"EEM", "Emerging", "1,200 companies of 24 countries", "index", "", "$", 2, "", "ishares-msci-emerging-markets-etf-ondo-tokenized-etf", "", ""},
	{"TLT", "US long bonds", "government bonds of 20 years and more", "index", "USA", "$", 2, "", "ishares-20-year-treasury-bond-etf-ondo-tokenized-etf", "", ""},

	// Companies
	{"NVDA", "NVIDIA", "chips", "share", "USA", "$", 2, "NVDAx/USD", "nvidia-xstock", "", ""},
	{"AAPL", "Apple", "phones and computers", "share", "USA", "$", 2, "AAPLx/USD", "apple-xstock", "", ""},
	{"MSFT", "Microsoft", "software", "share", "USA", "$", 2, "", "microsoft-ondo-tokenized-stock", "", ""},
	{"GOOGL", "Alphabet", "Google", "share", "USA", "$", 2, "GOOGLx/USD", "alphabet-xstock", "", ""},
	{"AMZN", "Amazon", "shopping and computing", "share", "USA", "$", 2, "AMZNx/USD", "amazon-xstock", "", ""},
	{"META", "Meta", "Facebook, Instagram, WhatsApp", "share", "USA", "$", 2, "METAx/USD", "meta-xstock", "", ""},
	{"TSLA", "Tesla", "electric cars", "share", "USA", "$", 2, "TSLAx/USD", "tesla-xstock", "", ""},
	{"AVGO", "Broadcom", "chips", "share", "USA", "$", 2, "", "broadcom-ondo-tokenized-stock", "", ""},
	{"SPCX", "SpaceX", "rockets and Starlink", "share", "USA", "$", 2, "SPCXx/USD", "spacex-xstocks", "", ""},
	{"LLY", "Eli Lilly", "medicines", "share", "USA", "$", 2, "", "eli-lilly-ondo-tokenized-stock", "", ""},
	{"JPM", "JPMorgan", "bank", "share", "USA", "$", 2, "", "jpmorgan-chase-ondo-tokenized-stock", "", ""},
	{"V", "Visa", "payments", "share", "USA", "$", 2, "", "visa-ondo-tokenized-stock", "", ""},
	{"WMT", "Walmart", "supermarkets", "share", "USA", "$", 2, "", "walmart-ondo-tokenized-stock", "", ""},
	{"XOM", "Exxon Mobil", "oil and gas", "share", "USA", "$", 2, "", "exxon-mobil-ondo-tokenized-stocks", "", ""},
	{"CVX", "Chevron", "oil and gas", "share", "USA", "$", 2, "", "chevron-ondo-tokenized-stock", "", ""},
	{"ORCL", "Oracle", "databases", "share", "USA", "$", 2, "", "oracle-ondo-tokenized-stock", "", ""},
	{"NFLX", "Netflix", "films and series", "share", "USA", "$", 2, "", "netflix-ondo-tokenized-stock", "", ""},
	{"AMD", "AMD", "chips", "share", "USA", "$", 2, "AMDx/USD", "amd-xstock", "", ""},
	{"INTC", "Intel", "chips", "share", "USA", "$", 2, "INTCx/USD", "intel-xstock", "", ""},
	{"PLTR", "Palantir", "data analysis", "share", "USA", "$", 2, "", "palantir-technologies-ondo-tokenized-stock", "", ""},
	{"KO", "Coca-Cola", "drinks", "share", "USA", "$", 2, "", "coca-cola-ondo-tokenized-stock", "", ""},
	{"MCD", "McDonald's", "restaurants", "share", "USA", "$", 2, "", "mcdonald-s-ondo-tokenized-stock", "", ""},
	{"BA", "Boeing", "aircraft", "share", "USA", "$", 2, "", "boeing-ondo-tokenized-stock", "", ""},
	{"CAT", "Caterpillar", "building machines", "share", "USA", "$", 2, "", "caterpillar-ondo-tokenized-stock", "", ""},
	{"DIS", "Disney", "films and theme parks", "share", "USA", "$", 2, "", "disney-ondo-tokenized-stock", "", ""},
	{"UBER", "Uber", "rides", "share", "USA", "$", 2, "", "uber-ondo-tokenized-stock", "", ""},
	{"TSM", "TSMC", "chip factories", "share", "TWN", "$", 2, "", "taiwan-semiconductor-manufacturing-ondo-tokenized-stock", "", ""},
	{"SKHY", "SK Hynix", "memory chips", "share", "KOR", "$", 2, "SKHYx/USD", "sk-hynix-xstock", "", ""},
	{"BABA", "Alibaba", "online shopping", "share", "CHN", "$", 2, "", "alibaba-ondo-tokenized-stock", "", ""},
	{"PDD", "PDD", "Temu and Pinduoduo", "share", "CHN", "$", 2, "", "pdd-holdings-ondo-tokenized", "", ""},
	{"JD", "JD.com", "online shopping", "share", "CHN", "$", 2, "", "jd-com-ondo-tokenized-stock", "", ""},
	{"BIDU", "Baidu", "web search", "share", "CHN", "$", 2, "", "baidu-ondo-tokenized-stock", "", ""},
	{"TM", "Toyota", "cars", "share", "JPN", "$", 2, "", "toyota-ondo-tokenized-stock", "", ""},
	{"PBR", "Petrobras", "oil and gas", "share", "BRA", "$", 2, "", "petrobras-ondo-tokenized-stock", "", ""},
	{"MELI", "MercadoLibre", "online shopping", "share", "ARG", "$", 2, "", "mercadolibre-ondo-tokenized-stock", "", ""},
	{"ASML", "ASML", "machines that make chips", "share", "NLD", "$", 2, "", "asml-holding-nv-ondo-tokenized-stock", "", ""},
	{"SAP", "SAP", "business software", "share", "DEU", "$", 2, "", "sap-ondo-tokenized", "", ""},
	{"NVO", "Novo Nordisk", "medicines", "share", "DNK", "$", 2, "", "novo-nordisk-ondo-tokenized-stock", "", ""},
	{"ARM", "Arm", "chip designs", "share", "GBR", "$", 2, "", "arm-holdings-plc-ondo-tokenized-stock", "", ""},
	{"SPOT", "Spotify", "music", "share", "SWE", "$", 2, "", "spotify-ondo-tokenized-stock", "", ""},
	{"SHOP", "Shopify", "shops on the web", "share", "CAN", "$", 2, "", "shopify-ondo-tokenized-stock", "", ""},

	// Raw materials
	{"GOLD", "Gold", "a troy ounce, 31.1 g", "material", "", "$", 0, "", "", "PF_XAUUSD", ""},
	{"SILVER", "Silver", "a troy ounce, 31.1 g", "material", "", "$", 2, "", "", "PF_XAGUSD", ""},
	{"WTI", "Oil, US", "a barrel of West Texas Intermediate", "material", "", "$", 2, "", "", "PF_WTIOILUSD", ""},
	{"BRENT", "Oil, North Sea", "a barrel of Brent", "material", "", "$", 2, "", "", "PF_BRENTOILUSD", ""},
	{"GAS", "Natural gas, US", "a million British thermal units", "material", "", "$", 3, "", "", "PF_NATGASUSD", ""},

	// Digital coins
	{"BTC", "Bitcoin", "the first digital coin", "coin", "", "$", 0, "BTC/USD", "bitcoin", "", ""},
	{"ETH", "Ethereum", "coin of the largest contract network", "coin", "", "$", 2, "ETH/USD", "ethereum", "", ""},
	{"SOL", "Solana", "coin of a fast contract network", "coin", "", "$", 2, "SOL/USD", "solana", "", ""},
	{"XRP", "XRP", "coin for payments between banks", "coin", "", "$", 4, "XRP/USD", "ripple", "", ""},

	// Currencies, quoted the way traders do
	{"EURUSD", "EUR/USD", "one euro in US dollars", "fx", "", "", 4, "", "", "", "EUR_USD"},
	{"USDJPY", "USD/JPY", "one US dollar in yen", "fx", "JPN", "", 2, "", "", "", "USD_JPY"},
	{"GBPUSD", "GBP/USD", "one British pound in US dollars", "fx", "GBR", "", 4, "", "", "", "GBP_USD"},
	{"AUDUSD", "AUD/USD", "one Australian dollar in US dollars", "fx", "AUS", "", 4, "", "", "", "AUD_USD"},
	{"USDCAD", "USD/CAD", "one US dollar in Canadian dollars", "fx", "CAN", "", 4, "", "", "", "USD_JPY/CAD_JPY"},
	{"USDCHF", "USD/CHF", "one US dollar in Swiss francs", "fx", "CHE", "", 4, "", "", "", "USD_JPY/CHF_JPY"},
	{"USDMXN", "USD/MXN", "one US dollar in Mexican pesos, on Bitso", "fx", "MEX", "", 3, "", "", "", ""},
	{"USDTRY", "USD/TRY", "one US dollar in Turkish lira", "fx", "TUR", "", 3, "", "", "", "USD_JPY/TRY_JPY"},
	{"USDZAR", "USD/ZAR", "one US dollar in South African rand", "fx", "ZAF", "", 3, "", "", "", "USD_JPY/ZAR_JPY"},
	{"EURJPY", "EUR/JPY", "one euro in yen", "fx", "JPN", "", 2, "", "", "", "EUR_JPY"},
	{"USDTIDR", "USDT/IDR", "one digital dollar (USDT) in rupiah, on Indodax, day and night", "fx", "IDN", "", 0, "", "", "", ""},
}

func instrumentOf(id string) *instrument {
	i := slices.IndexFunc(instruments, func(x instrument) bool { return x.id == id })
	if i < 0 {
		return nil
	}
	return &instruments[i]
}

// ---------------------------------------------------------------- the board

// Quote is the newest price of one instrument.
type Quote struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	What  string    `json:"what"`
	Group string    `json:"group"`
	ISO3  string    `json:"iso3,omitempty"`
	Unit  string    `json:"unit,omitempty"`
	DP    int       `json:"dp"`
	Price float64   `json:"p"`
	Day   *float64  `json:"d,omitempty"` // percent, over 24 hours
	Week  *float64  `json:"w,omitempty"`
	Month *float64  `json:"m,omitempty"`
	Low   float64   `json:"lo,omitempty"` // of 24 hours
	High  float64   `json:"hi,omitempty"`
	At    int64     `json:"t"`
	Live  bool      `json:"live,omitempty"` // a stream keeps it moving
	Thin  bool      `json:"thin,omitempty"` // hardly anyone is trading it now
	Shut  bool      `json:"shut,omitempty"` // its market is closed
	Src   string    `json:"src"`
	Spark []float64 `json:"s,omitempty"`    // the past week
	Away  []int64   `json:"away,omitempty"` // from when to when a token had left the price it follows
}

// Tick is a price that has just moved: identifier, price, percent over a day.
type Tick [3]any

// board holds the newest price of everything, from whichever feed has it.
type board struct {
	mu    sync.Mutex
	q     map[string]*Quote
	moved map[string]bool
	pairs map[string]float64 // GMO Coin's middle prices
	hist  map[string][]Point // and their past
	begun bool
	real  map[string]int64 // when Finnhub last confirmed the price of the share itself
}

// Point is a value at a time.
type Point struct {
	T int64
	V float64
}

func newBoard() *board {
	return &board{q: map[string]*Quote{}, moved: map[string]bool{}, pairs: map[string]float64{}, hist: map[string][]Point{}, real: map[string]int64{}}
}

// open picks up the prices of the last session, so that the first feed to
// answer does not wipe out what the others brought.
func (b *board) open(env *Env) {
	if b.begun {
		return
	}
	b.begun = true
	if env.Store == nil {
		return
	}
	old, _, _ := env.Store.GetKV("blob:quotes")
	if _, body, ok := strings.Cut(string(old), "\n"); ok {
		var l []*Quote
		_ = json.Unmarshal([]byte(body), &l)
		for _, q := range l {
			if instrumentOf(q.ID) != nil {
				q.Live = false
				b.q[q.ID] = q
			}
		}
	}
}

// set changes a quote, making it if this is its first price.
func (b *board) set(id string, change func(*Quote)) {
	in := instrumentOf(id)
	if in == nil {
		return
	}
	q := b.q[id]
	if q == nil {
		q = &Quote{ID: id}
	}
	was := q.Price
	change(q)
	if q.Price <= 0 || math.IsNaN(q.Price) || math.IsInf(q.Price, 0) {
		return
	}
	q.Name, q.What, q.Group, q.ISO3, q.Unit, q.DP = in.name, in.what, in.group, in.iso3, in.unit, in.places
	b.q[id] = q
	if round(was, in.places) != round(q.Price, in.places) {
		b.moved[id] = true
	}
}

// ticks hands over what has moved since the last call.
func (b *board) ticks() []Tick {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := []Tick{}
	for _, in := range instruments {
		if q := b.q[in.id]; q != nil && b.moved[in.id] {
			var day any
			if q.Day != nil {
				day = round(*q.Day, 2)
			}
			out = append(out, Tick{in.id, round(q.Price, in.places+1), day})
		}
	}
	clear(b.moved)
	return out
}

// result packs the whole board. The lock must be held.
func (b *board) result(env *Env, n int, note string) (*Result, error) {
	l := []*Quote{}
	for _, in := range instruments {
		if q := b.q[in.id]; q != nil {
			l = append(l, q)
		}
	}
	data, err := json.Marshal(l)
	return &Result{Count: n, Note: note, Blobs: map[string]Blob{"quotes": {Type: "application/json", Data: data, At: env.Now().Unix(), Brief: true, Turn: made.Add(1)}}}, err
}

func percent(now, then float64) *float64 {
	if then <= 0 || now <= 0 {
		return nil
	}
	p := round((now/then-1)*100, 3)
	return &p
}

// before is the value that held at a time.
func before(h []Point, t int64) float64 {
	v := 0.0
	for _, p := range h {
		if p.T > t {
			break
		}
		v = p.V
	}
	return v
}

// past fills in how a price has moved, from a run of older prices. A closed
// market is compared with its own last day, not with an empty weekend.
func (q *Quote) past(h []Point) {
	if len(h) < 2 {
		return
	}
	end := h[len(h)-1].T
	q.Day, q.Week, q.Month = percent(q.Price, before(h, end-86400)), percent(q.Price, before(h, end-7*86400)), percent(q.Price, before(h, end-30*86400))
	week := []float64{}
	for _, p := range h {
		if p.T >= end-7*86400 {
			week = append(week, p.V)
		}
	}
	q.Spark = thinned(week, 48)
}

// thinned keeps every so many values, and always the last.
func thinned(v []float64, most int) []float64 {
	step := max(1, (len(v)+most-1)/most)
	out := []float64{}
	for i := len(v) - 1; i >= 0; i -= step {
		out = append(out, digits(v[i], 6))
	}
	slices.Reverse(out)
	return out
}

// digits rounds to so many significant digits.
func digits(v float64, n int) float64 {
	if v == 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return round(v, max(0, n-1-int(math.Floor(math.Log10(math.Abs(v))))))
}

// ---------------------------------------------------------------- CoinGecko

const gecko = "https://api.coingecko.com/api/v3"

func geckoURL() string {
	ids := []string{}
	for _, in := range instruments {
		if in.gecko != "" {
			ids = append(ids, in.gecko)
		}
	}
	return gecko + "/coins/markets?vs_currency=usd&per_page=250&sparkline=true&price_change_percentage=24h%2C7d%2C30d&ids=" + url.QueryEscape(strings.Join(ids, ","))
}

// strayed finds when the price of a token had left that of its share or fund:
// it leapt by more than 5 % within an hour, and later leapt back to where it had
// been. That of a Korean fund did so in December 2026, both times at an hour when
// no exchange was open. The line has a price for each hour of the week until end.
func strayed(line []float64, end int64) []int64 {
	if len(line) < 160 { // hours without a trade are missing, so nobody knows which these are
		return nil
	}
	leap := func(k int) float64 {
		if v := line[k]/line[k-1] - 1; math.Abs(v) > 0.05 {
			return v
		}
		return 0
	}
	at := func(k int) int64 { return end - int64(len(line)-1-k)*3600 }
	for back := len(line) - 1; back > 0; back-- {
		if leap(back) == 0 {
			continue
		}
		for left := back - 1; left > 0; left-- {
			if v := leap(left); v*leap(back) < 0 && math.Abs(line[back]/line[left-1]-1) < math.Abs(v)/3 {
				return []int64{at(left - 1), at(back)}
			}
		}
	}
	return nil
}

// since passes on how much a price has changed in so many days, unless it was
// away from its share when they began.
func (q *Quote) since(days, now int64, change *float64) *float64 {
	if t := now - days*86400; len(q.Away) == 2 && t > q.Away[0]-2*3600 && t < q.Away[1]+2*3600 {
		return nil
	}
	return change
}

func (b *board) parseGecko(body []byte, env *Env) (*Result, error) {
	var rows []struct {
		ID      string
		Price   float64                   `json:"current_price"`
		High    *float64                  `json:"high_24h"`
		Low     *float64                  `json:"low_24h"`
		Updated string                    `json:"last_updated"`
		Day     *float64                  `json:"price_change_percentage_24h_in_currency"`
		Week    *float64                  `json:"price_change_percentage_7d_in_currency"`
		Month   *float64                  `json:"price_change_percentage_30d_in_currency"`
		Spark   struct{ Price []float64 } `json:"sparkline_in_7d"`
	}
	if err := readJSON(body, &rows); err != nil {
		return nil, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.open(env)
	n, now := 0, env.Now().Unix()
	for _, r := range rows {
		i := slices.IndexFunc(instruments, func(x instrument) bool { return x.gecko == r.ID })
		if i < 0 || r.Price <= 0 {
			continue
		}
		n++
		var away []int64
		if g := instruments[i].group; g == "index" || g == "share" { // a coin follows nothing
			away = strayed(r.Spark.Price, now-now%3600-3600)
		}
		b.set(instruments[i].id, func(q *Quote) {
			if away != nil {
				q.Away = away
			} else if len(q.Away) == 2 && now-q.Away[1] > 32*86400 {
				q.Away = nil
			}
			q.Week, q.Month = q.since(7, now, r.Week), q.since(30, now, r.Month)
			if len(r.Spark.Price) > 1 {
				q.Spark = thinned(r.Spark.Price, 56)
			}
			if q.Live && now-q.At < 180 || b.owned(env, q.ID, now) {
				return // the stream or the exchange knows better
			}
			q.Live = false
			q.Price, q.Day, q.At, q.Src = r.Price, q.since(1, now, r.Day), unix(r.Updated), "CoinGecko"
			q.Thin = now-q.At > 7200
			if len(q.Away) == 2 && now-q.Away[1] < 86400 {
				q.High, q.Low = 0, 0
			} else if r.High != nil && r.Low != nil {
				q.High, q.Low = *r.High, *r.Low
			}
		})
	}
	if n == 0 {
		return nil, errors.New("unexpected format: no price that GIOS follows")
	}
	return b.result(env, n, "")
}

// ---------------------------------------------------------------- Kraken, live

type krakenTicker struct {
	Symbol                    string
	Bid, Ask, Last, Low, High float64
	Change                    float64 `json:"change_pct"`
	Timestamp                 string
}

// between is the price between what buyers bid and sellers ask. When those are
// far apart nobody is trading, and only the last trade is left to go by.
func between(bid, ask, last float64) (price float64, thin bool) {
	if mid := (bid + ask) / 2; bid > 0 && ask > bid && (ask-bid)/mid < 0.005 {
		return mid, false
	}
	return last, true
}

func (b *board) krakenMessage(body []byte, env *Env) error {
	now := env.Now().Unix()
	var m struct {
		Channel string
		Success *bool
		Error   string
		Data    []krakenTicker
	}
	if json.Unmarshal(body, &m) != nil {
		return nil
	}
	if m.Success != nil && !*m.Success {
		return errors.New("Kraken refused: " + plain(m.Error, 120))
	}
	if m.Channel != "ticker" {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, r := range m.Data {
		i := slices.IndexFunc(instruments, func(x instrument) bool { return x.kraken == r.Symbol })
		if i < 0 {
			continue
		}
		price, thin := between(r.Bid, r.Ask, r.Last)
		b.set(instruments[i].id, func(q *Quote) {
			if price > 0 && !b.owned(env, q.ID, now) {
				day := r.Change
				q.Price, q.Day, q.Thin, q.Live, q.At, q.Src = price, &day, thin, true, now, "Kraken"
				q.High, q.Low = r.High, r.Low
			}
		})
	}
	return nil
}

// stream listens to Kraken's public prices and passes on what moved, at most
// once a second.
func (b *board) stream(ctx context.Context, env *Env, deliver func(*Result), status func(bool, string)) {
	symbols := []string{}
	for _, in := range instruments {
		if in.kraken != "" {
			symbols = append(symbols, in.kraken)
		}
	}
	hello, _ := json.Marshal(map[string]any{"method": "subscribe", "params": map[string]any{"channel": "ticker", "symbol": symbols, "event_trigger": "bbo", "snapshot": true}})
	b.mu.Lock()
	b.open(env)
	b.mu.Unlock()
	listen(ctx, env, "wss://ws.kraken.com/v2", hello, status, func(ctx context.Context, ws *websocket.Conn) {
		for beat := time.NewTicker(time.Second); ; {
			select {
			case <-ctx.Done():
				beat.Stop()
				return
			case <-beat.C:
				if t := b.ticks(); len(t) > 0 {
					deliver(&Result{Ticks: t, Count: len(t)})
				}
			}
		}
	}, func(body []byte) error { return b.krakenMessage(body, env) })
}

// listen keeps a socket open: it says hello, hands over every message, and
// connects again when the line drops, waiting longer each time.
func listen(ctx context.Context, env *Env, address string, hello []byte, status func(bool, string), beside func(context.Context, *websocket.Conn), take func([]byte) error) {
	listenWith(ctx, env.HTTP.HTTP, address, hello, 5*time.Second, status, beside, take)
}

func listenWith(ctx context.Context, client *http.Client, address string, hello []byte, pause time.Duration, status func(bool, string), beside func(context.Context, *websocket.Conn), take func([]byte) error) {
	wait := pause
	for ctx.Err() == nil {
		err := func() error {
			run, stop := context.WithCancel(ctx)
			defer stop()
			dial, cancel := context.WithTimeout(run, 20*time.Second)
			defer cancel()
			ws, _, err := websocket.Dial(dial, address, &websocket.DialOptions{HTTPClient: client})
			if err != nil {
				return err
			}
			defer ws.CloseNow()
			ws.SetReadLimit(4 << 20)
			if len(hello) > 0 {
				if err := ws.Write(dial, websocket.MessageText, hello); err != nil {
					return err
				}
			}
			status(true, "listening")
			wait = pause
			go func() { // finds out when the other side has gone without a word
				for {
					select {
					case <-run.Done():
						return
					case <-time.After(45 * time.Second):
					}
					ping, end := context.WithTimeout(run, 15*time.Second)
					err := ws.Ping(ping)
					end()
					if err != nil {
						ws.CloseNow()
						return
					}
				}
			}()
			slip := make(chan error, 1)
			if beside != nil {
				go func() {
					if err := model.Guard(func() error { beside(run, ws); return nil }); err != nil {
						slip <- err
						ws.CloseNow()
					}
				}()
			}
			for {
				_, body, err := ws.Read(run)
				if err == nil {
					err = model.Guard(func() error { return take(body) })
				}
				if err != nil {
					select {
					case err = <-slip: // which is why the line is closed
					default:
					}
					return err
				}
			}
		}()
		if ctx.Err() != nil {
			return
		}
		status(false, fmt.Sprintf("reconnecting: %v", err))
		select {
		case <-time.After(wait):
			wait = min(wait*2, 5*time.Minute)
		case <-ctx.Done():
		}
	}
}

// ---------------------------------------------------------------- currencies

const gmo = "https://forex-api.coin.z.com/public/v1"

// crossed works out a pair such as "USD_JPY/CAD_JPY".
func crossed(formula string, price func(pair string) float64) float64 {
	a, over, two := strings.Cut(formula, "/")
	if !two {
		return price(a)
	}
	if x := price(over); x > 0 {
		return price(a) / x
	}
	return 0
}

func (b *board) parseGMO(body []byte, env *Env) (*Result, error) {
	var d struct {
		Status   int
		Messages []struct {
			Text string `json:"message_string"`
		}
		Data []struct{ Symbol, Ask, Bid, Timestamp, Status string }
	}
	if err := readJSON(body, &d); err != nil {
		return nil, err
	}
	if d.Status != 0 || len(d.Data) == 0 {
		text := "no prices"
		if len(d.Messages) > 0 {
			text = plain(d.Messages[0].Text, 120)
		}
		return nil, errors.New("the currency market says: " + text)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.open(env)
	shut, at := true, int64(0)
	for _, r := range d.Data {
		b.pairs[r.Symbol] = (num(r.Ask) + num(r.Bid)) / 2
		at = max(at, unix(r.Timestamp))
		shut = shut && r.Status != "OPEN"
	}
	n := 0
	for _, in := range instruments {
		if in.cross == "" {
			continue
		}
		price := crossed(in.cross, func(p string) float64 { return b.pairs[p] })
		b.set(in.id, func(q *Quote) {
			q.Price, q.At, q.Shut, q.Src = price, at, shut, "GMO Coin"
			q.past(b.crossHistory(in.cross))
		})
		n++
	}
	note := ""
	if shut {
		note = "The currency market is closed at the weekend; these are its last prices."
	}
	return b.result(env, n, note)
}

func (b *board) crossHistory(formula string) []Point {
	a, over, two := strings.Cut(formula, "/")
	if !two {
		return b.hist[a]
	}
	out := []Point{}
	for _, p := range b.hist[a] {
		if v := before(b.hist[over], p.T); v > 0 {
			out = append(out, Point{p.T, p.V / v})
		}
	}
	return out
}

// Candles of four hours come by the year, so one request holds every chart.
func parseCandles(body []byte) ([]Point, error) {
	var d struct {
		Status int
		Data   []struct{ OpenTime, Close string }
	}
	if err := readJSON(body, &d); err != nil {
		return nil, err
	}
	out := []Point{}
	for _, c := range d.Data {
		if t, err := strconv.ParseInt(c.OpenTime, 10, 64); err == nil && num(c.Close) > 0 {
			out = append(out, Point{t / 1000, num(c.Close)})
		}
	}
	return out, nil
}

func gmoPairs() []string {
	out := []string{}
	for _, in := range instruments {
		for p := range strings.SplitSeq(in.cross, "/") {
			if p != "" && !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	return out
}

func (b *board) fetchCandles(ctx context.Context, env *Env) (*Result, error) {
	now := env.Now().UTC()
	years := []int{now.Year()}
	if now.YearDay() < 40 {
		years = []int{now.Year() - 1, now.Year()}
	}
	got := map[string][]Point{}
	for _, pair := range gmoPairs() {
		for _, y := range years {
			r, err := env.HTTP.Get(ctx, egress.Req{URL: fmt.Sprintf("%s/klines?symbol=%s&priceType=BID&interval=4hour&date=%d", gmo, pair, y), Fresh: true})
			if err != nil {
				if y == years[len(years)-1] && len(years) == 2 {
					continue // on New Year's Day the new year has no candles yet
				}
				return nil, err
			}
			h, err := parseCandles(r.Body)
			if err != nil {
				return nil, err
			}
			got[pair] = append(got[pair], h...)
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.open(env)
	n := 0
	for pair, h := range got {
		b.hist[pair] = h
		n += len(h)
	}
	for _, in := range instruments {
		if q := b.q[in.id]; in.cross != "" && q != nil {
			q.past(b.crossHistory(in.cross))
		}
	}
	return b.result(env, n, "")
}

// Two currencies of the monitored countries trade day and night: the rupiah
// against a digital dollar, which stands close to the real one, and the peso.

func parseIndodax(body []byte) (price float64, at int64, err error) {
	var d struct {
		Ticker struct {
			Buy, Sell, Last string
			Time            int64 `json:"server_time"`
		}
	}
	if err := readJSON(body, &d); err != nil {
		return 0, 0, err
	}
	price, _ = between(num(d.Ticker.Buy), num(d.Ticker.Sell), num(d.Ticker.Last))
	if !(price > 1000) {
		return 0, 0, errors.New("unexpected format: no rupiah price")
	}
	return price, d.Ticker.Time, nil
}

func parseIndodaxHistory(body []byte) ([]Point, error) {
	var rows []struct {
		Time  int64
		Close float64
	}
	if err := readJSON(body, &rows); err != nil {
		return nil, err
	}
	out := []Point{}
	for _, r := range rows {
		if r.Close > 0 {
			out = append(out, Point{r.Time, r.Close})
		}
	}
	return out, nil
}

func parseBitso(body []byte) (price float64, at int64, err error) {
	var d struct {
		Payload struct {
			Bid, Ask, Last string
			Created        string `json:"created_at"`
		}
	}
	if err := readJSON(body, &d); err != nil {
		return 0, 0, err
	}
	p := d.Payload
	price, _ = between(num(p.Bid), num(p.Ask), num(p.Last))
	if !(price > 0) {
		return 0, 0, errors.New("unexpected format: no price")
	}
	return price, unix(p.Created), nil
}

func parseBitsoHistory(body []byte) ([]Point, error) {
	var d struct {
		Payload []struct {
			Time int64  `json:"bucket_start_time"`
			Last string `json:"last_rate"`
		}
	}
	if err := readJSON(body, &d); err != nil {
		return nil, err
	}
	out := []Point{}
	for _, r := range d.Payload {
		if v := num(r.Last); v > 0 {
			out = append(out, Point{r.Time / 1000, v})
		}
	}
	return out, nil
}

func bitsoHistory(from, to, every int64) string {
	return fmt.Sprintf("https://api.bitso.com/v3/ohlc?book=usd_mxn&time_bucket=%d&start=%d000&end=%d000", every, from, to)
}

// recent returns the remembered past of a price, asked for again when it has
// grown old.
func (b *board) recent(ctx context.Context, env *Env, key, address string, parse func([]byte) ([]Point, error)) []Point {
	b.mu.Lock()
	h := b.hist[key]
	b.mu.Unlock()
	if len(h) > 0 && env.Now().Unix()-h[len(h)-1].T < 5*3600 {
		return h
	}
	if r, err := env.HTTP.Get(ctx, egress.Req{URL: address, Fresh: true}); err == nil {
		if x, err := parse(r.Body); err == nil && len(x) > 0 {
			h = x
			b.mu.Lock()
			b.hist[key] = h
			b.mu.Unlock()
		}
	}
	return h
}

func (b *board) fetchRupiah(ctx context.Context, env *Env) (*Result, error) {
	r, err := env.HTTP.Get(ctx, egress.Req{URL: "https://indodax.com/api/ticker/usdtidr", Fresh: true})
	if err != nil {
		return nil, err
	}
	price, at, err := parseIndodax(r.Body)
	if err != nil {
		return nil, err
	}
	now := env.Now().Unix()
	h := b.recent(ctx, env, "IDR", fmt.Sprintf("https://indodax.com/tradingview/history_v2?from=%d&symbol=USDTIDR&tf=240&to=%d", now-31*86400, now), parseIndodaxHistory)
	b.mu.Lock()
	defer b.mu.Unlock()
	b.open(env)
	b.set("USDTIDR", func(q *Quote) {
		q.Price, q.At, q.Src = price, cmp.Or(at, now), "Indodax"
		q.past(h)
	})
	return b.result(env, 1, "")
}

func (b *board) fetchPeso(ctx context.Context, env *Env) (*Result, error) {
	r, err := env.HTTP.Get(ctx, egress.Req{URL: "https://api.bitso.com/v3/ticker/?book=usd_mxn", Fresh: true})
	if err != nil {
		return nil, err
	}
	price, at, err := parseBitso(r.Body)
	if err != nil {
		return nil, err
	}
	now := env.Now().Unix()
	h := b.recent(ctx, env, "MXN", bitsoHistory(now-31*86400, now, 14400), parseBitsoHistory)
	b.mu.Lock()
	defer b.mu.Unlock()
	b.open(env)
	b.set("USDMXN", func(q *Quote) {
		q.Price, q.At, q.Src = price, cmp.Or(at, now), "Bitso"
		q.past(h)
	})
	return b.result(env, 1, "")
}

// ---------------------------------------------------------------- every currency

// Now is what one US dollar buys at this moment, by currency code.
type Now struct {
	T     int64              `json:"t"`
	Rates map[string]float64 `json:"rates"`
}

// parseRates reads CoinGecko's list, which gives every currency per bitcoin.
func parseRates(body []byte, env *Env) (*Result, error) {
	var d struct {
		Rates map[string]struct {
			Type  string
			Value float64
		}
	}
	if err := readJSON(body, &d); err != nil {
		return nil, err
	}
	dollar := d.Rates["usd"].Value
	if dollar <= 0 {
		return nil, errors.New("unexpected format: no US dollar")
	}
	out := Now{T: env.Now().Unix(), Rates: map[string]float64{}}
	for code, r := range d.Rates {
		if r.Type == "fiat" && r.Value > 0 && len(code) == 3 {
			out.Rates[strings.ToUpper(code)] = digits(r.Value/dollar, 7)
		}
	}
	res := &Result{Count: len(out.Rates)}
	done := map[string]bool{"USD": true} // several countries pay with the euro
	for _, iso := range env.Geo.Watched() {
		if c := Currency[iso]; out.Rates[c] > 0 && !done[c] {
			done[c] = true
			res.Samples = append(res.Samples, model.Sample{Series: "fx." + c, T: out.T, V: out.Rates[c]})
		}
	}
	data, err := json.Marshal(out)
	res.Blobs = map[string]Blob{"fxnow": {Type: "application/json", Data: data, At: out.T, Brief: true}}
	return res, err
}

// ---------------------------------------------------------------- raw materials

const krakenCharts = "https://futures.kraken.com/api/charts/v1/spot/"

func parseFutures(body []byte) (map[string]float64, int64, error) {
	var d struct {
		ServerTime string
		Tickers    []struct {
			Symbol string
			Index  float64 `json:"indexPrice"`
		}
	}
	if err := readJSON(body, &d); err != nil {
		return nil, 0, err
	}
	out := map[string]float64{}
	for _, t := range d.Tickers {
		if t.Index > 0 {
			out[t.Symbol] = t.Index
		}
	}
	return out, unix(d.ServerTime), nil
}

func parseFuturesHistory(body []byte) ([]Point, error) {
	var d struct {
		Candles []struct {
			Time  int64
			Close string
		}
	}
	if err := readJSON(body, &d); err != nil {
		return nil, err
	}
	out := []Point{}
	for _, c := range d.Candles {
		if v := num(c.Close); v > 0 {
			out = append(out, Point{c.Time / 1000, v})
		}
	}
	return out, nil
}

func (b *board) fetchMaterials(ctx context.Context, env *Env) (*Result, error) {
	r, err := env.HTTP.Get(ctx, egress.Req{URL: "https://futures.kraken.com/derivatives/api/v3/tickers", Fresh: true})
	if err != nil {
		return nil, err
	}
	price, at, err := parseFutures(r.Body)
	if err != nil {
		return nil, err
	}
	now := env.Now().Unix()
	past := map[string][]Point{}
	for _, in := range instruments {
		if in.future != "" {
			past[in.future] = b.recent(ctx, env, in.future, fmt.Sprintf("%s%s/4h?from=%d&to=%d", krakenCharts, in.future, now-31*86400, now), parseFuturesHistory)
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.open(env)
	n := 0
	for _, in := range instruments {
		p := price[in.future]
		if in.future == "" || p <= 0 {
			continue
		}
		n++
		b.set(in.id, func(q *Quote) {
			q.Price, q.At, q.Src = p, cmp.Or(at, now), "Kraken Futures"
			q.past(past[in.future])
		})
	}
	if n == 0 {
		return nil, errors.New("unexpected format: no raw material that GIOS follows")
	}
	return b.result(env, n, "")
}

// marketFeeds are the feeds that fill one board together.
func marketFeeds() []Source {
	b := newBoard()
	return []Source{
		{ID: "shares", Name: "Share and fund prices", Org: "CoinGecko, prices of share tokens", Class: "open", Home: "https://www.coingecko.com/", Terms: "Free for personal use; data provided by CoinGecko", Every: 5 * time.Minute, Demand: true,
			Fetch: simple(geckoURL(), b.parseGecko)},
		{ID: "ticks", Name: "Share tokens and coins, live", Org: "Kraken", Class: "open", Home: "https://www.kraken.com/", Terms: "Public market data", Demand: true, Stream: b.stream},
		{ID: "finnhub", Name: "US share prices", Org: "Finnhub", Class: "open", Home: "https://finnhub.io/", Terms: "Free for personal use with a key of your own", Every: 2 * time.Minute, Demand: true, Key: "finnhub", Fetch: b.fetchFinnhub},
		{ID: "dollar", Name: "Currency market, live", Org: "GMO Coin (Japan)", Class: "open", Home: "https://coin.z.com/jp/", Terms: "Public market data", Every: 20 * time.Second, Demand: true,
			Fetch: simple(gmo+"/ticker", b.parseGMO)},
		{ID: "candles", Name: "Currency history", Org: "GMO Coin (Japan)", Class: "open", Home: "https://coin.z.com/jp/", Terms: "Public market data", Every: 4 * time.Hour, Demand: true, Fetch: b.fetchCandles},
		{ID: "materials", Name: "Gold, silver, oil and gas", Org: "Kraken Futures", Class: "open", Home: "https://www.kraken.com/", Terms: "Public market data", Every: time.Minute, Demand: true, Fetch: b.fetchMaterials},
		{ID: "rupiah", Name: "Digital dollar in rupiah", Org: "Indodax (Indonesia)", Class: "open", Home: "https://indodax.com/", Terms: "Public market data", Every: time.Minute, Demand: true, Fetch: b.fetchRupiah},
		{ID: "peso", Name: "Mexican peso, live", Org: "Bitso (Mexico)", Class: "open", Home: "https://bitso.com/", Terms: "Public market data", Every: time.Minute, Demand: true, Fetch: b.fetchPeso},
		{ID: "currencies", Name: "Currencies of the world, live", Org: "CoinGecko", Class: "open", Home: "https://www.coingecko.com/", Terms: "Free for personal use; data provided by CoinGecko", Every: 10 * time.Minute, Demand: true,
			Fetch: simple(gecko+"/exchange_rates", parseRates)},
		{ID: "exchanges", Name: "Opening hours of 52 stock exchanges", Org: "exchange_calendars, open source", Class: "open", Home: "https://github.com/gerrymanoim/exchange_calendars", Terms: "Apache 2.0", Every: 6 * time.Hour, Own: true, Fetch: fetchExchanges},
	}
}

// fetchExchanges asks nobody: the rules are inside the program.
func fetchExchanges(_ context.Context, env *Env) (*Result, error) {
	l := markets.Clocks(env.Now(), 9)
	data, err := json.Marshal(l)
	return &Result{Count: len(l), Note: "Worked out on this computer, without a request.", Blobs: map[string]Blob{"exchanges": {Type: "application/json", Data: data, At: env.Now().Unix()}}}, err
}

// ---------------------------------------------------------------- charts on request

// Chart is the past of one price.
type Chart struct {
	ID   string       `json:"id"`
	Span string       `json:"span"`
	Src  string       `json:"src"`
	Line [][2]float64 `json:"line"`
}

var spans = map[string]int64{"day": 86400, "week": 7 * 86400, "month": 31 * 86400, "year": 366 * 86400}

// History fetches the past of an instrument from whoever quotes it.
func History(ctx context.Context, env *Env, id, span string) (*Chart, error) {
	in, long := instrumentOf(id), spans[span]
	if in == nil || long == 0 {
		return nil, errors.New("no such chart")
	}
	now := env.Now().Unix()
	out := &Chart{ID: id, Span: span}
	get := func(address string, parse func([]byte) ([]Point, error)) ([]Point, error) {
		r, err := env.HTTP.Get(ctx, egress.Req{URL: address, Fresh: true, Timeout: 20 * time.Second})
		if err != nil {
			return nil, err
		}
		return parse(r.Body)
	}
	var h []Point
	var err error
	switch {
	case in.kraken != "":
		out.Src = "Kraken"
		every := map[string]int{"day": 5, "week": 60, "month": 240, "year": 1440}[span]
		class := ""
		if in.group != "coin" {
			class = "asset_class=tokenized_asset&"
		}
		h, err = get(fmt.Sprintf("https://api.kraken.com/0/public/OHLC?%spair=%s&interval=%d&since=%d", class, url.QueryEscape(in.kraken), every, now-long), parseOHLC)
	case in.gecko != "":
		out.Src = "CoinGecko"
		h, err = get(fmt.Sprintf("%s/coins/%s/market_chart?vs_currency=usd&days=%d", gecko, in.gecko, min(365, long/86400)), parseGeckoChart)
	case in.future != "":
		out.Src = "Kraken Futures"
		every := map[string]string{"day": "5m", "week": "1h", "month": "4h", "year": "1d"}[span]
		h, err = get(fmt.Sprintf("%s%s/%s?from=%d&to=%d", krakenCharts, in.future, every, now-long, now), parseFuturesHistory)
	case id == "USDTIDR":
		out.Src = "Indodax"
		every := map[string]string{"day": "15", "week": "60", "month": "240", "year": "1D"}[span]
		h, err = get(fmt.Sprintf("https://indodax.com/tradingview/history_v2?from=%d&symbol=USDTIDR&tf=%s&to=%d", now-long, every, now), parseIndodaxHistory)
	case id == "USDMXN":
		out.Src = "Bitso"
		h, err = get(bitsoHistory(now-long, now, map[string]int64{"day": 900, "week": 3600, "month": 14400, "year": 86400}[span]), parseBitsoHistory)
	case in.cross != "":
		out.Src = "GMO Coin"
		h, err = crossChart(ctx, env, in.cross, span)
	default:
		return nil, errors.New("this price has no public history")
	}
	if err != nil {
		return nil, err
	}
	end := int64(0)
	if len(h) > 0 {
		end = h[len(h)-1].T
	}
	for _, p := range h {
		if p.T >= end-long {
			out.Line = append(out.Line, [2]float64{float64(p.T), digits(p.V, 7)})
		}
	}
	if len(out.Line) < 2 {
		return nil, errors.New("nobody has traded it in this time")
	}
	return out, nil
}

// crossChart joins candles: by the day for short charts, by the year for long.
func crossChart(ctx context.Context, env *Env, formula, span string) ([]Point, error) {
	now := env.Now().UTC()
	interval, dates := "4hour", []string{strconv.Itoa(now.Year() - 1), strconv.Itoa(now.Year())}
	switch span {
	case "year":
		interval = "1day"
	case "day", "week":
		interval, dates = map[string]string{"day": "15min", "week": "1hour"}[span], nil
		for back := map[string]int{"day": 3, "week": 9}[span]; back >= 0; back-- { // a weekend may lie between
			if d := now.AddDate(0, 0, -back); d.Weekday() != time.Sunday {
				dates = append(dates, d.Format("20060102"))
			}
		}
	}
	past := map[string][]Point{}
	for p := range strings.SplitSeq(formula, "/") {
		for _, d := range dates {
			r, err := env.HTTP.Get(ctx, egress.Req{URL: fmt.Sprintf("%s/klines?symbol=%s&priceType=BID&interval=%s&date=%s", gmo, p, interval, d), Fresh: true, Timeout: 20 * time.Second})
			if errors.Is(err, egress.ErrBudget) || egress.Unreached(err) || ctx.Err() != nil {
				return nil, err
			} else if err != nil {
				continue // a day without trade answers with an error
			}
			if h, err := parseCandles(r.Body); err == nil {
				past[p] = append(past[p], h...)
			}
		}
	}
	return (&board{hist: past}).crossHistory(formula), nil
}

func parseOHLC(body []byte) ([]Point, error) {
	var d struct {
		Error  []string
		Result map[string]json.RawMessage
	}
	if err := readJSON(body, &d); err != nil {
		return nil, err
	}
	if len(d.Error) > 0 {
		return nil, errors.New("Kraken says: " + plain(d.Error[0], 100))
	}
	out := []Point{}
	for k, raw := range d.Result {
		var rows [][]any
		if k == "last" || json.Unmarshal(raw, &rows) != nil {
			continue
		}
		for _, r := range rows {
			if len(r) < 5 {
				continue
			}
			t, _ := r[0].(float64)
			c, _ := r[4].(string)
			if v := num(c); v > 0 {
				out = append(out, Point{int64(t), v})
			}
		}
	}
	return out, nil
}

func parseGeckoChart(body []byte) ([]Point, error) {
	var d struct{ Prices [][2]float64 }
	if err := readJSON(body, &d); err != nil {
		return nil, err
	}
	out := []Point{}
	for _, p := range d.Prices {
		if p[1] > 0 {
			out = append(out, Point{int64(p[0] / 1000), p[1]})
		}
	}
	return out, nil
}

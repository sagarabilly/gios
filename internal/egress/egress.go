// Package egress is the only way GIOS reaches the internet.
//
// Every request must be HTTPS to a host on the allowlist below. Redirects are
// held to the same list, resolved addresses must be public, responses are size
// capped, and each host has a pace and a daily budget so that free services
// stay free and unabused. A host that asks for a pause gets one, also across
// restarts. Nothing about the user is ever sent.
package egress

import (
	"compress/gzip"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Agent is deliberately generic: it identifies software, not a person.
const Agent = "open-data-client/1.0"

// Rule is what one host is allowed to be used for.
type Rule struct {
	Gap   time.Duration // minimum spacing between requests
	Daily int           // cost units per UTC day; 0 means uncapped
	MaxMB int64
	Org   string
	For   string
}

// Allow is the complete list of hosts GIOS will ever contact.
var Allow = map[string]Rule{
	"earthquake.usgs.gov":              {time.Second, 0, 24, "US Geological Survey", "earthquakes"},
	"volcanoes.usgs.gov":               {time.Second, 0, 4, "US Geological Survey", "volcano alerts"},
	"www.seismicportal.eu":             {time.Second, 0, 8, "EMSC", "earthquakes"},
	"data.bmkg.go.id":                  {time.Second, 0, 2, "BMKG Indonesia", "earthquakes"},
	"www.bmkg.go.id":                   {time.Second, 0, 4, "BMKG Indonesia", "weather warnings"},
	"www.jma.go.jp":                    {time.Second, 0, 4, "Japan Meteorological Agency", "earthquakes"},
	"www.tsunami.gov":                  {time.Second, 0, 2, "NOAA tsunami warning centres", "tsunami bulletins"},
	"eonet.gsfc.nasa.gov":              {2 * time.Second, 0, 32, "NASA", "natural events"},
	"www.gdacs.org":                    {time.Second, 0, 8, "GDACS (UN / European Commission)", "disaster alerts"},
	"volcano.si.edu":                   {2 * time.Second, 0, 4, "Smithsonian Institution", "volcanic activity"},
	"www.nhc.noaa.gov":                 {time.Second, 0, 4, "NOAA National Hurricane Center", "tropical cyclones"},
	"api.weather.gov":                  {time.Second, 0, 16, "US National Weather Service", "weather warnings"},
	"severeweather.wmo.int":            {2 * time.Second, 0, 24, "World Meteorological Organization", "weather warnings"},
	"api.open-meteo.com":               {250 * time.Millisecond, 6400, 16, "Open-Meteo", "city weather"},
	"air-quality-api.open-meteo.com":   {250 * time.Millisecond, 3200, 16, "Open-Meteo / Copernicus CAMS", "city air quality"},
	"pae-paha.pacioos.hawaii.edu":      {2 * time.Second, 0, 24, "PacIOOS, University of Hawaii", "NOAA GFS model grid"},
	"services.swpc.noaa.gov":           {200 * time.Millisecond, 0, 16, "NOAA Space Weather Prediction Center", "space weather"},
	"kp.gfz.de":                        {2 * time.Second, 0, 8, "GFZ Potsdam", "geomagnetic index history"},
	"api.nasa.gov":                     {2 * time.Second, 10, 16, "NASA", "solar event analysis (DONKI)"},
	"ssd-api.jpl.nasa.gov":             {time.Second, 0, 8, "NASA Jet Propulsion Laboratory", "asteroids and fireballs"},
	"celestrak.org":                    {3 * time.Second, 60, 16, "CelesTrak", "satellite orbits"},
	"opensky-network.org":              {5 * time.Second, 400, 24, "OpenSky Network", "global air traffic"},
	"data.gdeltproject.org":            {100 * time.Millisecond, 0, 8, "The GDELT Project", "coded news events"},
	"www.who.int":                      {2 * time.Second, 0, 8, "World Health Organization", "disease outbreaks"},
	"api.ioda.inetintel.cc.gatech.edu": {time.Second, 0, 16, "IODA, Georgia Tech", "internet outages"},
	"api.worldbank.org":                {500 * time.Millisecond, 0, 16, "World Bank", "population and economy"},
	"api.frankfurter.dev":              {time.Second, 0, 8, "Frankfurter / central banks", "exchange rates"},
	"firms.modaps.eosdis.nasa.gov":     {2 * time.Second, 0, 160, "NASA FIRMS", "active fires"},
	"gibs.earthdata.nasa.gov":          {0, 0, 16, "NASA GIBS", "satellite imagery"},
	"nowcoast.noaa.gov":                {2 * time.Second, 0, 16, "NOAA nowCOAST", "global cloud mosaic"},
	"sdo.gsfc.nasa.gov":                {2 * time.Second, 0, 4, "NASA Solar Dynamics Observatory", "solar imagery"},
	"tiles.openfreemap.org":            {0, 0, 8, "OpenFreeMap / OpenStreetMap", "city street maps"},
	"aviationweather.gov":              {time.Second, 0, 24, "NOAA Aviation Weather Center", "airport reports and warnings to aircraft"},
	"nasstatus.faa.gov":                {time.Second, 0, 2, "US Federal Aviation Administration", "airport delays"},
	"www.ndbc.noaa.gov":                {time.Second, 0, 4, "NOAA National Data Buoy Center", "ocean buoys"},
	"www.ioc-sealevelmonitoring.org":   {time.Second, 0, 16, "IOC of UNESCO / VLIZ", "tide gauges"},
	"gml.noaa.gov":                     {time.Second, 0, 4, "NOAA Global Monitoring Laboratory", "carbon dioxide and methane"},
	"noaadata.apps.nsidc.org":          {time.Second, 0, 8, "NOAA / National Snow and Ice Data Center", "sea ice"},
	"www.cpc.ncep.noaa.gov":            {time.Second, 0, 2, "NOAA Climate Prediction Center", "El Niño index"},
	"data.giss.nasa.gov":               {time.Second, 0, 2, "NASA Goddard Institute for Space Studies", "global temperature"},
	"climate.metoffice.cloud":          {time.Second, 0, 2, "UK Met Office", "global temperature"},
	"webservices.volcano.si.edu":       {2 * time.Second, 0, 8, "Smithsonian Institution", "list of volcanoes"},
	"volcview.wr.usgs.gov":             {time.Second, 0, 8, "US Geological Survey", "volcano cameras"},
	"epic.gsfc.nasa.gov":               {time.Second, 0, 4, "NASA EPIC on DSCOVR", "pictures of the whole Earth"},
	"ll.thespacedevs.com":              {5 * time.Second, 60, 4, "The Space Devs", "rocket launches"},
	"www.cisa.gov":                     {time.Second, 0, 8, "US Cybersecurity and Infrastructure Security Agency", "software holes in active use"},
	"en.wikipedia.org":                 {time.Second, 0, 4, "Wikipedia", "news box and most read articles"},
	"cadataapi.state.gov":              {time.Second, 0, 4, "US Department of State", "travel advice"},
	"www.gov.uk":                       {500 * time.Millisecond, 0, 4, "UK Foreign Office, GOV.UK", "travel advice and emergency numbers"},
	"api.unhcr.org":                    {time.Second, 0, 4, "UN Refugee Agency", "displaced people"},
	"de1.api.radio-browser.info":       {time.Second, 0, 8, "Radio Browser (open community directory)", "list of radio stations"},
	"fi1.api.radio-browser.info":       {time.Second, 0, 8, "Radio Browser (open community directory)", "list of radio stations"},
	"date.nager.at":                    {500 * time.Millisecond, 0, 2, "Nager.Date (open source)", "public holidays"},
	"nagerholidays.com":                {500 * time.Millisecond, 0, 2, "Nager.Date (open source)", "public holidays"},
	"api.rainviewer.com":               {time.Second, 0, 2, "RainViewer", "rain radar"},
	"tilecache.rainviewer.com":         {50 * time.Millisecond, 0, 4, "RainViewer", "rain radar"},
	"api.coingecko.com":                {4 * time.Second, 700, 8, "CoinGecko", "prices of share tokens, coins and currencies"},
	"ws.kraken.com":                    {time.Second, 0, 1, "Kraken", "live prices"},
	"api.kraken.com":                   {1100 * time.Millisecond, 0, 8, "Kraken", "price charts"},
	"futures.kraken.com":               {time.Second, 0, 8, "Kraken Futures", "gold, silver, oil and gas"},
	"forex-api.coin.z.com":             {300 * time.Millisecond, 0, 4, "GMO Coin (Japan)", "the currency market"},
	"indodax.com":                      {time.Second, 0, 4, "Indodax (Indonesia)", "digital dollar in rupiah"},
	"api.bitso.com":                    {time.Second, 0, 4, "Bitso (Mexico)", "dollar in pesos"},
	"home.treasury.gov":                {2 * time.Second, 0, 8, "US Department of the Treasury", "borrowing rates"},
	"api.fiscaldata.treasury.gov":      {time.Second, 0, 4, "US Department of the Treasury", "government debt"},
	"data.bis.org":                     {2 * time.Second, 0, 24, "Bank for International Settlements", "central bank interest rates"},
	"api.imf.org":                      {2 * time.Second, 0, 16, "International Monetary Fund", "economic forecasts, trade"},
	"sdmx.oecd.org":                    {2 * time.Second, 0, 8, "OECD", "share indexes by month"},
	"www.fao.org":                      {2 * time.Second, 0, 4, "UN Food and Agriculture Organization", "world food prices"},
	"www.newyorkfed.org":               {2 * time.Second, 0, 4, "Federal Reserve Bank of New York", "supply chain pressure"},
	"www.federalreserve.gov":           {time.Second, 0, 4, "US Federal Reserve", "its announcements"},
	"www.ecb.europa.eu":                {time.Second, 0, 4, "European Central Bank", "its announcements"},
	"www.bankofengland.co.uk":          {time.Second, 0, 4, "Bank of England", "its announcements"},
	"meri.digitraffic.fi":              {time.Second, 0, 16, "Fintraffic (Finland)", "ships and port calls"},
	"kystdatahuset.kystverket.no":      {2 * time.Second, 0, 24, "Norwegian Coastal Administration", "ships"},
	"finnhub.io":                       {1300 * time.Millisecond, 30000, 1, "Finnhub", "US share prices, with a key of your own"},
	"stream.aisstream.io":              {time.Second, 0, 1, "aisstream.io", "ships, with a key of your own"},
	"services9.arcgis.com":             {500 * time.Millisecond, 0, 24, "IMF PortWatch", "ports, straits and sea trade"},
	"www.mardep.gov.hk":                {time.Second, 0, 4, "Hong Kong Marine Department", "arrivals of ships"},
	"bwt.cbp.gov":                      {time.Second, 0, 4, "US Customs and Border Protection", "waits at land borders"},
	"www.pegelonline.wsv.de":           {time.Second, 0, 4, "German Waterways Administration", "level of the Rhine"},
	"evtms-rpts.pancanal.com":          {2 * time.Second, 0, 4, "Panama Canal Authority", "level of the canal's lake"},
	"waterservices.usgs.gov":           {time.Second, 0, 8, "US Geological Survey", "level of the Mississippi"},
	"opendata.adsb.fi":                 {2 * time.Second, 4000, 24, "adsb.fi", "aircraft near a place, second by second"},
	"codeload.github.com":              {2 * time.Second, 0, 24, "Virtual Radar Server community", "which flight goes where"},
	"www.hongkongairport.com":          {time.Second, 0, 8, "Hong Kong International Airport", "its board"},
	"www.taoyuan-airport.com":          {time.Second, 0, 8, "Taoyuan International Airport", "its board"},
	"asrv.avinor.no":                   {time.Second, 0, 4, "Avinor (Norway)", "boards of its airports"},
	"data.elexon.co.uk":                {time.Second, 0, 8, "Elexon (Great Britain)", "electricity of Great Britain"},
	"odre.opendatasoft.com":            {time.Second, 0, 8, "RTE (France)", "electricity of France"},
	"www.smard.de":                     {400 * time.Millisecond, 0, 8, "Bundesnetzagentur (Germany)", "electricity of Germany"},
	"api.energidataservice.dk":         {time.Second, 0, 8, "Energinet (Denmark)", "electricity of Denmark"},
	"driftsdata.statnett.no":           {time.Second, 0, 8, "Statnett (Norway)", "electricity of the Nordic and Baltic countries"},
	"tr.ons.org.br":                    {time.Second, 0, 8, "ONS (Brazil)", "electricity of Brazil"},
	"www.caiso.com":                    {time.Second, 0, 8, "California ISO", "electricity of California"},
	"public-api.misoenergy.org":        {time.Second, 0, 8, "MISO (United States)", "electricity of the US Midwest and South"},
	"service.taipower.com.tw":          {time.Second, 0, 8, "Taiwan Power Company", "electricity of Taiwan"},
	"erp.powergrid.gov.bd":             {time.Second, 0, 8, "Power Grid Bangladesh", "electricity of Bangladesh"},
	"www.cenace.gob.mx":                {time.Second, 0, 8, "CENACE (Mexico)", "electricity of Mexico"},
	"www.tepco.co.jp":                  {time.Second, 0, 8, "TEPCO Power Grid (Japan)", "electricity of the Tokyo region"},
	"niggrid.org":                      {time.Second, 0, 8, "Nigerian Independent System Operator", "electricity of Nigeria"},
	"www.cloudflarestatus.com":         {time.Second, 0, 4, "Cloudflare", "how its service is doing"},
	"status.aws.amazon.com":            {time.Second, 0, 4, "Amazon Web Services", "how its service is doing"},
	"azure.status.microsoft":           {time.Second, 0, 4, "Microsoft Azure", "how its service is doing"},
	"status.cloud.google.com":          {time.Second, 0, 4, "Google Cloud", "how its service is doing"},
	"status.digitalocean.com":          {time.Second, 0, 4, "DigitalOcean", "how its service is doing"},
	"www.githubstatus.com":             {time.Second, 0, 4, "GitHub", "how its service is doing"},
	"status.openai.com":                {time.Second, 0, 4, "OpenAI", "how its service is doing"},
	"status.claude.com":                {time.Second, 0, 4, "Anthropic", "how its service is doing"},
	"www.wikimediastatus.net":          {time.Second, 0, 4, "Wikimedia", "how its service is doing"},
	"www.redditstatus.com":             {time.Second, 0, 4, "Reddit", "how its service is doing"},
	"discordstatus.com":                {time.Second, 0, 4, "Discord", "how its service is doing"},
	"slack-status.com":                 {time.Second, 0, 4, "Slack", "how its service is doing"},
	"www.zoomstatus.com":               {time.Second, 0, 4, "Zoom", "how its service is doing"},
	"status.dropbox.com":               {time.Second, 0, 4, "Dropbox", "how its service is doing"},
	"status.proton.me":                 {time.Second, 0, 4, "Proton", "how its service is doing"},
	"www.canvastatus.com":              {time.Second, 0, 4, "Canva", "how its service is doing"},
	"status.epicgames.com":             {time.Second, 0, 4, "Epic Games", "how its service is doing"},
	"eyes.nasa.gov":                    {time.Second, 0, 2, "NASA Deep Space Network", "contact with spacecraft"},
	"query.wikidata.org":               {3 * time.Second, 0, 16, "Wikidata", "leaders, factories"},
	"api.data.ipu.org":                 {2 * time.Second, 0, 24, "Inter-Parliamentary Union", "elections to parliaments"},
	"ourworldindata.org":               {400 * time.Millisecond, 0, 8, "Our World in Data", "how people live, harvests"},
	"data.unesco.org":                  {2 * time.Second, 0, 32, "UNESCO", "world heritage and traditions"},
	"comtradeapi.un.org":               {3 * time.Second, 400, 8, "United Nations Comtrade", "trade by goods and partner"},
	"api.climatetrace.org":             {time.Second, 0, 16, "Climate TRACE", "works, factories and mines"},
	"feeds.bbci.co.uk":                 {time.Second, 0, 4, "BBC", "headlines"},
	"www.aljazeera.com":                {time.Second, 0, 4, "Al Jazeera", "headlines"},
	"www.theguardian.com":              {time.Second, 0, 4, "The Guardian", "headlines"},
	"rss.dw.com":                       {time.Second, 0, 4, "Deutsche Welle", "headlines"},
	"www.france24.com":                 {time.Second, 0, 4, "France 24", "headlines"},
	"feeds.npr.org":                    {time.Second, 0, 4, "NPR", "headlines"},
	"en.antaranews.com":                {time.Second, 0, 4, "Antara (Indonesia)", "headlines"},
	"www.japantimes.co.jp":             {time.Second, 0, 4, "The Japan Times", "headlines"},
	"www.channelnewsasia.com":          {time.Second, 0, 4, "CNA (Singapore)", "headlines"},
	"news.un.org":                      {time.Second, 0, 4, "UN News", "headlines"},
	"www.abc.net.au":                   {time.Second, 0, 4, "ABC Australia", "headlines"},
	"www.premiumtimesng.com":           {time.Second, 0, 4, "Premium Times (Nigeria)", "headlines"},
	"www.thehindu.com":                 {time.Second, 0, 4, "The Hindu (India)", "headlines"},
	"www.dawn.com":                     {time.Second, 0, 4, "Dawn (Pakistan)", "headlines"},
	"agenciabrasil.ebc.com.br":         {time.Second, 0, 4, "Agencia Brasil", "headlines"},
	"www.thedailystar.net":             {time.Second, 0, 4, "The Daily Star (Bangladesh)", "headlines"},
	"www.aa.com.tr":                    {time.Second, 0, 4, "Anadolu Agency (Türkiye)", "headlines"},
	"www.rfi.fr":                       {time.Second, 0, 4, "RFI (France)", "headlines"},
	"www.sabcnews.com":                 {time.Second, 0, 4, "SABC News (South Africa)", "headlines"},
	"www.ansa.it":                      {time.Second, 0, 4, "ANSA (Italy)", "headlines"},
	"en.yna.co.kr":                     {time.Second, 0, 4, "Yonhap (South Korea)", "headlines"},
	"www.batimes.com.ar":               {time.Second, 0, 4, "Buenos Aires Times (Argentina)", "headlines"},
	"www.cbc.ca":                       {time.Second, 0, 4, "CBC (Canada)", "headlines"},
	"saudigazette.com.sa":              {time.Second, 0, 4, "Saudi Gazette (Saudi Arabia)", "headlines"},
}

var (
	ErrBlocked = errors.New("host is not on the allowlist")
	ErrBudget  = errors.New("daily request budget reached")
	ErrPrivate = errors.New("address is not public")
)

// Pause means that nothing may be sent to a host before a certain time: the
// service asked for it, or GIOS has used up what it allows itself for a day.
type Pause struct {
	Host  string
	Until time.Time
	Spent bool // the second of the two
}

func (p *Pause) Error() string {
	until := p.Until.UTC().Format("2 Jan 15:04 UTC")
	if p.Spent {
		return fmt.Sprintf("%v for %s, which starts again %s", ErrBudget, p.Host, until)
	}
	return fmt.Sprintf("%s has asked GIOS to pause until %s", p.Host, until)
}

func (p *Pause) Is(err error) bool { return p.Spent && err == ErrBudget }

// pauseFor reads how long a refusal asks a client to wait.
func pauseFor(after string, now time.Time) time.Duration {
	wait := 5 * time.Minute
	if s, err := strconv.Atoi(after); err == nil {
		wait = time.Duration(min(s, 86400)) * time.Second
	} else if t, err := http.ParseTime(after); err == nil {
		wait = t.Sub(now)
	}
	return max(5*time.Second, min(wait, 24*time.Hour))
}

// Check applies the allowlist to a URL.
func Check(u *url.URL) error {
	if u.Scheme != "https" && u.Scheme != "wss" {
		return fmt.Errorf("%w: %s is not encrypted", ErrBlocked, u.Scheme)
	}
	if _, ok := Allow[u.Hostname()]; !ok || (u.Port() != "" && u.Port() != "443") || u.User != nil {
		return fmt.Errorf("%w: %s", ErrBlocked, u.Host)
	}
	return nil
}

// publicOnly refuses connections to private, loopback and link-local
// addresses, so a poisoned DNS answer cannot aim GIOS at the home network.
func publicOnly(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return fmt.Errorf("%w: %s", ErrPrivate, host)
	}
	return nil
}

// Usage is today's traffic to one host.
type Usage struct {
	Host     string `json:"host"`
	Org      string `json:"org"`
	For      string `json:"for"`
	Requests int    `json:"requests"`
	Cost     int    `json:"cost"`
	Daily    int    `json:"daily"`
	Bytes    int64  `json:"bytes"`
	Errors   int    `json:"errors"`
	LastCode int    `json:"lastCode"`
	LastAt   int64  `json:"lastAt"`
	Quiet    int64  `json:"quiet,omitempty"` // the host wants no requests before this moment
}

type hostState struct {
	gate  sync.Mutex // serialises pacing
	next  time.Time
	usage Usage
	day   string
}

// Client performs allowlisted requests.
type Client struct {
	HTTP  *http.Client
	radio *http.Client
	mu    sync.Mutex
	hosts map[string]*hostState
	tags  map[string]string // URL -> ETag or Last-Modified
	slots chan struct{}
	now   func() time.Time
}

// New builds a client that allows a dozen requests in flight at once.
func New() *Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	// Behind a corporate proxy the proxy itself has a private address, and it
	// becomes the party that resolves names, so the address check moves there.
	if os.Getenv("HTTPS_PROXY") == "" && os.Getenv("https_proxy") == "" {
		dialer.Control = publicOnly
	}
	return &Client{
		radio: &http.Client{
			Transport: &http.Transport{
				Proxy: http.ProxyFromEnvironment, DialContext: dialer.DialContext, ForceAttemptHTTP2: true, MaxIdleConnsPerHost: 4,
				IdleConnTimeout: 30 * time.Second, TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: 15 * time.Second,
			},
			CheckRedirect: func(r *http.Request, via []*http.Request) error {
				if len(via) > 5 {
					return errors.New("too many redirects")
				}
				return CheckStream(r.URL)
			},
		},
		HTTP: &http.Client{
			Transport: &http.Transport{
				Proxy: http.ProxyFromEnvironment, DialContext: dialer.DialContext, ForceAttemptHTTP2: true,
				MaxIdleConns: 64, MaxIdleConnsPerHost: 8, IdleConnTimeout: 90 * time.Second,
				TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: 40 * time.Second,
				// Finds connections that died while the computer slept or changed networks.
				HTTP2: &http.HTTP2Config{SendPingTimeout: 20 * time.Second, PingTimeout: 10 * time.Second},
			},
			CheckRedirect: func(r *http.Request, via []*http.Request) error {
				if len(via) > 4 {
					return errors.New("too many redirects")
				}
				if name, ok := r.Context().Value(secret{}).(string); ok && r.URL.Host != via[0].URL.Host {
					r.Header.Del(name) // a key is for one service only
				}
				return Check(r.URL)
			},
		},
		hosts: map[string]*hostState{}, tags: map[string]string{}, slots: make(chan struct{}, 12), now: time.Now,
	}
}

func (c *Client) host(name string) *hostState {
	c.mu.Lock()
	defer c.mu.Unlock()
	h := c.hosts[name]
	if h == nil {
		host, purse, _ := strings.Cut(name, " ")
		r := Allow[host]
		if purse != "" {
			r.For = purse
		}
		h = &hostState{usage: Usage{Host: name, Org: r.Org, For: r.For, Daily: r.Daily}}
		c.hosts[name] = h
	}
	if day := c.now().UTC().Format(time.DateOnly); h.day != day {
		h.day = day
		h.usage.Requests, h.usage.Cost, h.usage.Bytes, h.usage.Errors = 0, 0, 0, 0
	}
	return h
}

// Req is one request. Cost is how many units of the host's daily budget it
// spends; Open-Meteo, for instance, counts every location in a batch.
type Req struct {
	URL     string
	Purse   string // a budget of its own, where a host gives one to part of its service
	Cost    int
	Fresh   bool // skip the conditional-request shortcut
	Timeout time.Duration
	Secret  [2]string // a header with a key, so that it is never part of an address
}

// Resp is a completed response. NotModified means the caller already has the
// current data.
type Resp struct {
	Status      int
	Body        []byte
	Type        string
	NotModified bool
}

// Unreached tells a missing connection from a host that answered badly. The
// login page of a public network, which answers in place of every host and
// cannot prove to be any of them, counts as no connection too.
func Unreached(err error) bool {
	op, stranger := (*net.OpError)(nil), (*tls.CertificateVerificationError)(nil)
	return errors.As(err, &op) && (op.Op == "dial" || op.Op == "proxyconnect") || errors.As(err, &stranger)
}

type secret struct{}

// Get fetches a URL, waiting its turn for the host.
func (c *Client) Get(ctx context.Context, q Req) (*Resp, error) {
	u, err := url.Parse(q.URL)
	if err != nil {
		return nil, err
	}
	if err := Check(u); err != nil {
		return nil, err
	}
	rule := Allow[u.Hostname()]
	cost := max(1, q.Cost)
	h := c.host(strings.TrimSpace(u.Hostname() + " " + q.Purse))

	c.mu.Lock()
	if h.usage.Quiet > c.now().Unix() {
		defer c.mu.Unlock()
		return nil, &Pause{Host: u.Hostname(), Until: time.Unix(h.usage.Quiet, 0)}
	}
	if rule.Daily > 0 && h.usage.Cost+cost > rule.Daily {
		c.mu.Unlock()
		return nil, &Pause{Host: u.Hostname(), Until: c.now().UTC().Truncate(24 * time.Hour).Add(24 * time.Hour), Spent: true}
	}
	h.usage.Cost += cost
	h.usage.Requests++
	c.mu.Unlock()

	if rule.Gap > 0 {
		h.gate.Lock()
		wait := time.Until(h.next)
		h.next = time.Now().Add(max(0, wait) + rule.Gap)
		h.gate.Unlock()
		select {
		case <-time.After(max(0, wait)):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	if q.Timeout == 0 {
		q.Timeout = 45 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, q.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, q.URL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", Agent)
	if q.Secret[0] != "" {
		req = req.WithContext(context.WithValue(ctx, secret{}, q.Secret[0]))
		req.Header.Set(q.Secret[0], q.Secret[1])
	}
	req.Header.Set("Accept-Encoding", "gzip") // unpacked by read, which counts what was really sent
	c.mu.Lock()
	tag := c.tags[q.URL]
	c.mu.Unlock()
	if tag != "" && !q.Fresh {
		if tag[0] == '"' || tag[0] == 'W' {
			req.Header.Set("If-None-Match", tag)
		} else {
			req.Header.Set("If-Modified-Since", tag)
		}
	}

	res, err := c.HTTP.Do(req)
	if err != nil {
		c.note(h, 0, 0, true)
		if Unreached(err) { // the host never heard of it, so it costs nothing
			c.mu.Lock()
			h.usage.Cost = max(0, h.usage.Cost-cost)
			c.mu.Unlock()
		}
		if e := (*url.Error)(nil); errors.As(err, &e) { // some questions are thousands of characters long
			e.URL = u.Hostname()
		}
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotModified {
		c.note(h, res.StatusCode, 0, false)
		return &Resp{Status: res.StatusCode, NotModified: true}, nil
	}
	limit := rule.MaxMB << 20
	body, sent, err := read(res, limit+1)
	c.note(h, res.StatusCode, sent, err != nil || res.StatusCode >= 400)
	switch {
	case err != nil:
		return nil, err
	case int64(len(body)) > limit:
		return nil, fmt.Errorf("%s sent more than %d MB", u.Hostname(), rule.MaxMB)
	case res.StatusCode == http.StatusTooManyRequests, res.StatusCode == http.StatusServiceUnavailable && res.Header.Get("Retry-After") != "":
		until := c.now().Add(pauseFor(res.Header.Get("Retry-After"), c.now()))
		c.mu.Lock()
		h.usage.Quiet = max(h.usage.Quiet, until.Unix())
		c.mu.Unlock()
		return &Resp{Status: res.StatusCode, Body: body}, &Pause{Host: u.Hostname(), Until: until}
	case res.StatusCode >= 400:
		return &Resp{Status: res.StatusCode, Body: body}, fmt.Errorf("%s answered HTTP %d", u.Hostname(), res.StatusCode)
	}
	if t := res.Header.Get("ETag"); t != "" || res.Header.Get("Last-Modified") != "" {
		if t == "" {
			t = res.Header.Get("Last-Modified")
		}
		c.mu.Lock()
		c.tags[q.URL] = t
		c.mu.Unlock()
	}
	return &Resp{Status: res.StatusCode, Body: body, Type: res.Header.Get("Content-Type")}, nil
}

// Radio is the name under which listening is counted.
const Radio = "radio stations"

// CheckStream holds a radio address to the rules for radio: encrypted, no
// credentials in it. The dialer refuses private addresses. Stations live on
// hosts of their own, so the allowlist cannot name them; they are contacted
// only when someone presses play, and only from GIOS's own station list.
func CheckStream(u *url.URL) error {
	if u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return fmt.Errorf("%w: radio needs an https address", ErrBlocked)
	}
	return nil
}

// Stream opens a radio stream, or a piece of one. The caller must close it.
func (c *Client) Stream(ctx context.Context, address string, header map[string]string) (*http.Response, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	if err := CheckStream(u); err != nil {
		return nil, err
	}
	h := c.host(Radio)
	c.mu.Lock()
	h.usage.Org, h.usage.For = "The station being played", "radio, only while it plays"
	h.usage.Requests++
	c.mu.Unlock()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", Agent)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	res, err := c.radio.Do(req)
	if err != nil {
		c.note(h, 0, 0, true)
		return nil, err
	}
	c.note(h, res.StatusCode, 0, res.StatusCode >= 400)
	res.Body = &metered{res.Body, func(n int64) { c.note(h, res.StatusCode, n, false) }}
	return res, nil
}

// metered books traffic while it flows, since a stream may never end.
type metered struct {
	io.ReadCloser
	book func(int64)
}

func (m *metered) Read(b []byte) (int, error) {
	n, err := m.ReadCloser.Read(b)
	if n > 0 {
		m.book(int64(n))
	}
	return n, err
}

// counter counts the bytes that came over the network.
type counter struct {
	r io.Reader
	n int64
}

func (c *counter) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.n += int64(n)
	return n, err
}

// read unpacks an answer, up to a size limit that holds for the unpacked data
// as well, and says how many bytes were really sent.
func read(res *http.Response, limit int64) (body []byte, sent int64, err error) {
	wire := &counter{r: res.Body}
	var from io.Reader = wire
	if strings.EqualFold(res.Header.Get("Content-Encoding"), "gzip") {
		z, err := gzip.NewReader(wire)
		if err == io.EOF {
			return nil, wire.n, nil // nothing was packed
		} else if err != nil {
			return nil, wire.n, err
		}
		from = z
	}
	body, err = io.ReadAll(io.LimitReader(from, limit))
	return body, wire.n, err
}

func (c *Client) note(h *hostState, code int, n int64, failed bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	h.usage.LastCode, h.usage.LastAt = code, c.now().Unix()
	h.usage.Bytes += n
	if failed {
		h.usage.Errors++
	}
}

// Usage lists every allowed host with today's traffic, busiest first.
func (c *Client) Usage() []Usage {
	for name := range Allow {
		c.host(name)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Usage, 0, len(c.hosts))
	for _, h := range c.hosts {
		out = append(out, h.usage)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Requests != out[j].Requests {
			return out[i].Requests > out[j].Requests
		}
		return out[i].Host < out[j].Host
	})
	return out
}

// Restore carries a day's spending and any pause across a restart, so that
// relaunching the app never doubles the load on a free service.
func (c *Client) Restore(day string, spent map[string]Usage) {
	today := day == c.now().UTC().Format(time.DateOnly)
	for name, u := range spent {
		host, _, _ := strings.Cut(name, " ")
		if _, ok := Allow[host]; !ok && name != Radio {
			continue
		}
		h := c.host(name)
		c.mu.Lock()
		h.usage.Quiet = max(h.usage.Quiet, u.Quiet)
		if today {
			h.usage.Requests += u.Requests
			h.usage.Cost += u.Cost
			h.usage.Bytes += u.Bytes
		}
		c.mu.Unlock()
	}
}

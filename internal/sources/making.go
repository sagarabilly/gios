package sources

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"gios/internal/egress"
)

// This file is about what is grown, made and sold: harvests, the large works
// of industry, and who sells the goods everybody needs.

// ---------------------------------------------------------------- harvests

// Harvest is how much of one food each country brings in, the largest first.
type Harvest struct {
	Key   string   `json:"key"`
	Name  string   `json:"name"`
	Year  int      `json:"year"`
	World float64  `json:"world"`
	ISO3  []string `json:"iso3"`
	T     []int64  `json:"t"` // tonnes
}

var harvests = []struct{ key, name, table string }{
	{"rice", "Rice", "rice-production"}, {"wheat", "Wheat", "wheat-production"}, {"maize", "Maize", "maize-production"}, {"soy", "Soybeans", "soybean-production"},
	{"potato", "Potatoes", "potato-production"}, {"cassava", "Cassava", "cassava-production"}, {"yams", "Yams", "yams-production"}, {"cane", "Sugar cane", "sugar-cane-production"}, {"beet", "Sugar beet", "sugar-beet-production"},
	{"palm", "Palm oil", "palm-oil-production"}, {"coffee", "Coffee", "coffee-bean-production"}, {"cocoa", "Cocoa", "cocoa-bean-production"},
	{"banana", "Bananas", "banana-production"}, {"tomato", "Tomatoes", "tomato-production"}, {"avocado", "Avocados", "avocado-production"}, {"cashew", "Cashews", "cashew-nut-production"},
	{"meat", "Meat", "meat-production-tonnes"}, {"chicken", "Chicken", "chicken-meat-production"}, {"pork", "Pork", "pigmeat-production-tonnes"}, {"milk", "Milk", "milk-production-tonnes"}, {"fish", "Fish and seafood", "fish-seafood-production"},
}

func fetchHarvests(ctx context.Context, env *Env) (*Result, error) {
	got := make([]*Harvest, len(harvests))
	list := make([]string, len(harvests))
	for i, h := range harvests {
		list[i] = h.table
	}
	missed, last := tables(ctx, env, list, func(i int, body []byte) error {
		h, err := readHarvest(body, env)
		if err == nil {
			h.Key, h.Name = harvests[i].key, harvests[i].name
			got[i] = h
		}
		return err
	})
	got = slices.DeleteFunc(got, func(h *Harvest) bool { return h == nil })
	if len(got) < len(harvests)/2 { // what is already kept is better than half a list
		return nil, last
	}
	res, err := jsonBlob("harvests", got, env.Now().Unix(), len(got))
	if err == nil && missed > 0 {
		res.Retry, res.Note = 6*time.Hour, fmt.Sprintf("%d of %d tables did not come (%v).", missed, len(harvests), last)
	}
	return res, err
}

func readHarvest(body []byte, env *Env) (*Harvest, error) {
	type row struct {
		iso  string
		year int
		t    float64
	}
	var h Harvest
	var rows []row
	years := map[int]int{}
	if err := grapher(body, "", env.Now().UTC().Year(), func(code string, year int, v string) {
		t := num(v)
		if code == "OWID_WRL" {
			h.World = t
		} else if env.Geo.ByISO3(code) != nil && t > 0 {
			rows = append(rows, row{code, year, t})
			years[year]++
		}
	}); err != nil {
		return nil, err
	}
	for y, n := range years {
		if n > years[h.Year] || n == years[h.Year] && y > h.Year {
			h.Year = y
		}
	}
	// A country whose record stopped years ago does not belong beside the others.
	rows = slices.DeleteFunc(rows, func(r row) bool { return r.year < h.Year-2 })
	slices.SortFunc(rows, func(a, b row) int { return cmp.Or(cmp.Compare(b.t, a.t), cmp.Compare(a.iso, b.iso)) })
	sum := 0.0
	for _, r := range rows {
		h.ISO3, h.T = append(h.ISO3, r.iso), append(h.T, int64(math.Round(r.t)))
		sum += r.t
	}
	if h.World < sum*0.8 {
		h.World = sum
	}
	h.World = math.Round(h.World)
	return &h, nil
}

// ---------------------------------------------------------------- goods

// goods are named by their numbers in the Harmonized System, which all customs use.
var goods = []struct{ code, name, group, about string }{
	{"8542", "Computer chips", "tech", "Integrated circuits, inside everything electronic"},
	{"8471", "Computers", "tech", "Computers and the parts that process data"},
	{"8517", "Phones, network gear", "tech", "Telephones, smartphones and network equipment"},
	{"8486", "Machines that make chips", "tech", "Equipment for making semiconductors and screens"},
	{"8541", "Solar cells, diodes", "tech", "Solar cells, light diodes and transistors"},
	{"8507", "Batteries", "tech", "Rechargeable batteries"},
	{"8703", "Cars", "vehicles", "Cars for people"},
	{"8708", "Car parts", "vehicles", "Parts for cars and lorries"},
	{"8802", "Aircraft", "vehicles", "Aeroplanes, helicopters and spacecraft"},
	{"8901", "Ships", "vehicles", "Cargo and passenger ships"},
	{"3004", "Medicines", "health", "Medicines ready for use"},
	{"3002", "Vaccines, blood products", "health", "Vaccines, blood, antibodies and cultures"},
	{"9018", "Medical instruments", "health", "Instruments for doctors, surgeons and dentists"},
	{"2709", "Crude oil", "energy", "Oil as it comes from the ground"},
	{"2710", "Fuels from oil", "energy", "Petrol, diesel, kerosene and other refined oil"},
	{"2711", "Natural gas", "energy", "Through pipes and as a cold liquid"},
	{"2701", "Coal", "energy", "Hard coal"},
	{"2601", "Iron ore", "raw", "What steel is made of"},
	{"2603", "Copper ore", "raw", "What wires are made of"},
	{"2836", "Lithium, soda", "raw", "Carbonates, among them lithium for batteries"},
	{"2846", "Rare earths", "raw", "Compounds of rare earths, for magnets and screens"},
	{"8105", "Cobalt", "raw", "For batteries and hard alloys"},
	{"7601", "Aluminium", "raw", "Raw aluminium"},
	{"7208", "Steel sheet", "raw", "Hot-rolled sheet of iron and steel"},
	{"4001", "Natural rubber", "raw", "For tyres"},
	{"3102", "Nitrogen fertiliser", "food", "For fields everywhere"},
	{"3104", "Potash fertiliser", "food", "From a few large mines"},
	{"1001", "Wheat", "food", "For bread, noodles and feed"},
	{"1006", "Rice", "food", "Raw, husked and polished"},
	{"1005", "Maize", "food", "For food, feed and fuel"},
	{"1201", "Soybeans", "food", "For feed and oil"},
	{"1511", "Palm oil", "food", "For cooking, food, soap and fuel"},
	{"0901", "Coffee", "food", "Raw and roasted"},
	{"1801", "Cocoa beans", "food", "What chocolate is made of"},
	{"6109", "T-shirts", "wear", "T-shirts and vests"},
	{"6403", "Leather shoes", "wear", "Shoes with leather uppers"},
}

// Flow is who sells or buys one kind of goods, the largest first.
type Flow struct {
	Total float64   `json:"total"` // US dollars
	ISO3  []string  `json:"iso3"`
	V     []float64 `json:"v"`
	N     int       `json:"n"`               // how many countries told
	Heard []string  `json:"heard,omitempty"` // sellers that are counted by what their buyers told
}

// Good is one kind of goods with its sellers and buyers.
type Good struct {
	Code  string `json:"code"`
	Name  string `json:"name"`
	Group string `json:"group"`
	About string `json:"about"`
	Out   Flow   `json:"out"`
	In    Flow   `json:"in"`
}

// Goods is the whole table for one year.
type Goods struct {
	Year int    `json:"year"`
	Of   []Good `json:"of"`
}

type tradeRow struct {
	Reporter int     `json:"reporterCode"`
	Partner  int     `json:"partnerCode"`
	Flow     string  `json:"flowCode"`
	Code     string  `json:"cmdCode"`
	Value    float64 `json:"primaryValue"`
}

func parseComtrade(b []byte) ([]tradeRow, error) {
	var d struct {
		Data  *[]tradeRow
		Error any
	}
	if err := readJSON(b, &d); err != nil {
		return nil, err
	}
	if d.Data == nil {
		return nil, fmt.Errorf("the UN refused the question: %v", d.Error)
	}
	return *d.Data, nil
}

const comtrade = "https://comtradeapi.un.org/public/v1/preview/C/A/HS?partner2Code=0&customsCode=C00&motCode=0"

// askTrade puts one question. The service lets nobody hurry: whoever does is
// told to wait for a moment, and that is what happens here.
func askTrade(ctx context.Context, env *Env, q string) ([]tradeRow, error) {
	for try := 0; ; try++ {
		r, err := env.HTTP.Get(ctx, egress.Req{Fresh: true, Timeout: 45 * time.Second, URL: comtrade + q})
		if err == nil {
			return parseComtrade(r.Body)
		}
		p := (*egress.Pause)(nil)
		if !errors.As(err, &p) || p.Spent || try == 3 || time.Until(p.Until) > time.Minute {
			return nil, err
		}
		select {
		case <-time.After(time.Until(p.Until) + time.Second):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// The UN's trade statistics use the UN's numbers for countries, with a few of
// their own, such as 842 for the United States and 490 for Taiwan.
var m49 = func() map[int]string {
	out := map[int]string{}
	for f := range strings.FieldsSeq(`AFG4 ALB8 DZA12 AND20 AGO24 AIA660 ATG28 ARG32 ARM51 ABW533 AUS36 AUT40 AZE31 BHS44 BHR48 BGD50 BRB52 BLR112 BEL56 BLZ84 BEN204 BMU60 BTN64 BOL68 BIH70 BWA72 VGB92 BRA76
BRN96 BGR100 BFA854 BDI108 CPV132 KHM116 CMR120 CAN124 CYM136 CAF140 TCD148 CHL152 CHN156 HKG344 MAC446 COL170 COM174 COG178 COK184 CRI188 CIV384 HRV191 CUB192 CUW531 CYP196 CZE203 PRK408 COD180 DNK208 DJI262 DMA212 DOM214 ECU218
EGY818 SLV222 GNQ226 ERI232 EST233 SWZ748 ETH231 FRO234 FLK238 FJI242 FIN246 FRA251 PYF258 FSM583 GAB266 GMB270 GEO268 DEU276 GHA288 GRC300 GRL304 GRD308 GTM320 GIN324 GNB624 GUY328 HTI332 HND340 HUN348 ISL352 IND699 IDN360 IRN364
IRQ368 IRL372 ISR376 ITA380 JAM388 JPN392 JOR400 KAZ398 KEN404 KIR296 KWT414 KGZ417 LAO418 LVA428 LBN422 LSO426 LBR430 LBY434 LTU440 LUX442 MDG450 MWI454 MYS458 MDV462 MLI466 MLT470 MHL584 MRT478 MUS480 MEX484 MNG496 MNE499 MSR500
MAR504 MOZ508 MMR104 MNP580 NAM516 NRU520 NPL524 NLD528 NCL540 NZL554 NIC558 NER562 NGA566 NIU570 MKD807 NOR579 OMN512 PAK586 PLW585 PAN591 PNG598 PRY600 PER604 PHL608 POL616 PRT620 QAT634 KOR410 MDA498 ROU642 RUS643 RWA646 SHN654
KNA659 LCA662 SXM534 SPM666 VCT670 WSM882 SMR674 STP678 SAU682 SEN686 SRB688 SYC690 SLE694 SGP702 SVK703 SVN705 SLB90 SOM706 ZAF710 SSD728 ESP724 LKA144 PSE275 SDN729 SUR740 SWE752 CHE757 SYR760 TJK762 THA764 TLS626 TGO768 TON776
TTO780 TUN788 TUR792 TKM795 TCA796 TUV798 UGA800 UKR804 ARE784 GBR826 TZA834 URY858 USA842 UZB860 VUT548 VEN862 VNM704 WLF876 YEM887 ZMB894 ZWE716 TWN490`) {
		n, _ := strconv.Atoi(f[3:])
		out[n] = f[:3]
	}
	return out
}()

var m49Of = func() map[string]int {
	out := map[string]int{}
	for n, iso := range m49 {
		out[iso] = n
	}
	return out
}()

// tradeYear is the newest year that most countries have told by now. They
// take half a year and more.
func tradeYear(now time.Time) int {
	if now.Month() >= time.August {
		return now.Year() - 1
	}
	return now.Year() - 2
}

func flowOf(rows []tradeRow, dir string) Flow {
	type seller struct {
		iso string
		v   float64
	}
	var f Flow
	var l []seller
	seen := map[int]bool{}
	for _, r := range rows {
		if iso := m49[r.Reporter]; r.Flow == dir && iso != "" && r.Value > 0 && !seen[r.Reporter] {
			seen[r.Reporter] = true
			l = append(l, seller{iso, r.Value})
			f.Total += r.Value
		}
	}
	slices.SortFunc(l, func(a, b seller) int { return cmp.Compare(b.v, a.v) })
	f.N, f.Total = len(l), math.Round(f.Total)
	for _, r := range l[:min(len(l), 60)] {
		f.ISO3, f.V = append(f.ISO3, r.iso), append(f.V, math.Round(r.v))
	}
	return f
}

// tidy makes a name of what the source sometimes gives instead: "CHN-Yulin_methanol".
func tidy(s string) string {
	return strings.TrimSpace(strings.NewReplacer("_", " ", " ,", ",").Replace(coded.ReplaceAllString(s, "")))
}

var coded = regexp.MustCompile(`^[A-Z]{3}[-_]`)

// silent are the large sellers that do not tell the UN what they sell, or not
// in time. Leaving them out would name the wrong country as the largest seller.
func silent(group, code string) [][]string {
	l := [][]string{{"TWN", "RUS"}}
	if group == "energy" {
		l = append(l, []string{"ARE", "IRQ"}, []string{"IRN", "VEN"})
	}
	if group == "raw" {
		l = append(l, []string{"COD"})
	}
	if code == "8802" { // the United States tell most of their aircraft under a heading of their own
		l = append(l, []string{"USA"})
	}
	return l
}

// hear adds what buyers told about sellers. A country that told itself is
// believed, unless buyers name at least twice as much for the one heading
// that is known to be incomplete.
func hear(f Flow, bought []tradeRow, code string) Flow {
	sum := map[string]float64{}
	seen := map[[2]int]bool{}
	for _, r := range bought {
		if k := [2]int{r.Partner, r.Reporter}; r.Flow == "M" && r.Value > 0 && m49[r.Reporter] != "" && m49[r.Partner] != "" && !seen[k] {
			seen[k] = true
			sum[m49[r.Partner]] += r.Value
		}
	}
	for iso, v := range sum {
		v = math.Round(v)
		i := slices.Index(f.ISO3, iso)
		if i >= 0 {
			if code != "8802" || v < 2*f.V[i] {
				continue
			}
			f.Total -= f.V[i]
			f.ISO3, f.V = slices.Delete(slices.Clone(f.ISO3), i, i+1), slices.Delete(slices.Clone(f.V), i, i+1)
		}
		at := 0
		for at < len(f.V) && (f.V[at] > v || f.V[at] == v && f.ISO3[at] < iso) {
			at++
		}
		f.ISO3, f.V = slices.Insert(slices.Clone(f.ISO3), at, iso), slices.Insert(slices.Clone(f.V), at, v)
		f.Total += v
		f.Heard = append(f.Heard, iso)
	}
	slices.Sort(f.Heard)
	return f
}

// fetchGoods asks for one kind of goods after the other. If the UN wants a
// longer rest in between, what has come is shown and the others follow later.
func fetchGoods(ctx context.Context, env *Env) (*Result, error) {
	g := Goods{Year: tradeYear(env.Now().UTC())}
	had := map[string]Good{}
	if old, _, _ := env.Store.GetKV("blob:goods"); old != nil {
		var o Goods
		_, body, _ := strings.Cut(string(old), "\n")
		if json.Unmarshal([]byte(body), &o) == nil && o.Year == g.Year {
			for _, x := range o.Of {
				had[x.Code] = x
			}
		}
	}
	whole := len(had) >= len(goods) // then every one of them is a month old
	var last error
	var rest time.Duration
	missing := 0
	for i, k := range goods {
		if x, ok := had[k.code]; ok && (!whole || rest > 0) {
			g.Of = append(g.Of, x)
			continue
		}
		if rest > 0 {
			missing++
			continue
		}
		rows, err := askTrade(ctx, env, fmt.Sprintf("&period=%d&partnerCode=0&cmdCode=%s&flowCode=X,M", g.Year, k.code))
		var bought []tradeRow
		for _, l := range silent(k.group, k.code) {
			if err != nil || len(rows) == 0 {
				break
			}
			var n []string
			for _, iso := range l {
				n = append(n, strconv.Itoa(m49Of[iso]))
			}
			select {
			case <-time.After(4 * time.Second):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			var b []tradeRow
			if b, err = askTrade(ctx, env, fmt.Sprintf("&period=%d&partnerCode=%s&cmdCode=%s&flowCode=M", g.Year, strings.Join(n, ","), k.code)); err == nil {
				bought = append(bought, b...)
			}
		}
		if err != nil {
			rows = nil // half an answer would name the wrong countries
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if p := (*egress.Pause)(nil); errors.As(err, &p) {
			rest = max(time.Minute, time.Until(p.Until)+30*time.Second)
		} else if egress.Unreached(err) {
			rest = 10 * time.Minute
		}
		switch x, ok := had[k.code]; {
		case len(rows) > 0:
			g.Of = append(g.Of, Good{Code: k.code, Name: k.name, Group: k.group, About: k.about, Out: hear(flowOf(rows, "X"), bought, k.code), In: flowOf(rows, "M")})
		case ok:
			g.Of = append(g.Of, x)
		default:
			missing, last = missing+1, cmp.Or(err, errors.New("the UN knows nothing of "+k.name))
		}
		if i < len(goods)-1 && rest == 0 {
			select { // somebody may be looking at a country's trade at the same time
			case <-time.After(4 * time.Second):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
	}
	if len(g.Of) == 0 {
		return nil, last
	}
	res, err := jsonBlob("goods", g, env.Now().Unix(), len(g.Of))
	if err == nil && missing > 0 {
		res.Retry, res.Note = cmp.Or(rest, 12*time.Hour), fmt.Sprintf("%d of %d kinds of goods are still to come.", missing, len(goods))
	}
	return res, err
}

// Pair is one line of what a country trades: a chapter of the customs tariff, or another country.
type Pair struct {
	Key string  `json:"k"`
	V   float64 `json:"v"`
}

// Commerce is what one country sells and buys, and with whom.
type Commerce struct {
	ISO3 string  `json:"iso3"`
	Year int     `json:"year"`
	Out  float64 `json:"out"`
	In   float64 `json:"in"`
	Sell []Pair  `json:"sell"` // by chapter
	Buy  []Pair  `json:"buy"`
	To   []Pair  `json:"to"`
	From []Pair  `json:"from"`
}

func pairs(rows []tradeRow, flow string, key func(tradeRow) string) []Pair {
	l := []Pair{}
	seen := map[string]bool{}
	for _, r := range rows {
		if k := key(r); r.Flow == flow && k != "" && r.Value > 0 && !seen[k] {
			seen[k] = true
			l = append(l, Pair{k, math.Round(r.Value)})
		}
	}
	slices.SortFunc(l, func(a, b Pair) int { return cmp.Compare(b.V, a.V) })
	return l[:min(len(l), 20)]
}

// FetchCommerce asks the UN what one country trades. If the country has not
// told about the newest year, the two before are tried.
func FetchCommerce(ctx context.Context, env *Env, iso string) (*Commerce, error) {
	n := m49Of[iso]
	if n == 0 {
		return nil, errors.New("The UN's trade statistics do not have this country on its own.")
	}
	ask := func(year int, more string) ([]tradeRow, error) {
		return askTrade(ctx, env, fmt.Sprintf("&reporterCode=%d&period=%d&%s", n, year, more))
	}
	newest := tradeYear(env.Now().UTC())
	for y := newest; y > newest-3; y-- {
		rows, err := ask(y, "partnerCode=0&cmdCode=AG2&flowCode=X,M")
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			continue
		}
		chapter := func(r tradeRow) string { return r.Code }
		partner := func(r tradeRow) string { return m49[r.Partner] }
		c := &Commerce{ISO3: iso, Year: y, Sell: pairs(rows, "X", chapter), Buy: pairs(rows, "M", chapter)}
		for _, r := range rows {
			switch r.Flow {
			case "X":
				c.Out += r.Value
			case "M":
				c.In += r.Value
			}
		}
		c.Out, c.In = math.Round(c.Out), math.Round(c.In)
		if rows, err = ask(y, "cmdCode=TOTAL&flowCode=X"); err != nil {
			return nil, err
		}
		c.To = pairs(rows, "X", partner)
		if rows, err = ask(y, "cmdCode=TOTAL&flowCode=M"); err != nil {
			return nil, err
		}
		c.From = pairs(rows, "M", partner)
		return c, nil
	}
	return nil, errors.New("This country has told the UN nothing about its trade in recent years.")
}

// ---------------------------------------------------------------- industry

// Plants is every large works and mine, as columns.
type Plants struct {
	Year  int       `json:"year"` // of the emissions
	Kinds []string  `json:"kinds"`
	Name  []string  `json:"name"`
	ISO3  []string  `json:"iso3"`
	Kind  []int     `json:"kind"`
	Lat   []float64 `json:"lat"`
	Lon   []float64 `json:"lon"`
	CO2   []float64 `json:"co2"` // tonnes a year, estimated; 0 where nobody has
	Cap   []float64 `json:"cap"` // tonnes a year, or barrels a day for refineries; 0 where not told
	Owner []string  `json:"owner"`
	How   []string  `json:"how"` // the process, or how many work there
}

func (p *Plants) add(kind int, name, iso, owner, how string, lat, lon, co2, size float64) {
	p.Kind, p.Name, p.ISO3, p.Owner, p.How = append(p.Kind, kind), append(p.Name, name), append(p.ISO3, iso), append(p.Owner, owner), append(p.How, how)
	p.Lat, p.Lon, p.CO2, p.Cap = append(p.Lat, digits(lat, 6)), append(p.Lon, digits(lon, 6)), append(p.CO2, digits(co2, 4)), append(p.Cap, digits(size, 4))
}

// works are the kinds Climate TRACE locates. A capacity is read only where
// the organisation gives it as a size that makes sense by itself.
var works = []struct {
	kind, sector string
	sized        bool
	most         int
}{
	{"Steel", "iron-and-steel", true, 700}, {"Aluminium", "aluminum", true, 400}, {"Cement", "cement", true, 1000}, {"Chemicals", "chemicals", true, 500}, {"Plastics base", "petrochemical-steam-cracking", true, 300},
	{"Oil refining", "oil-and-gas-refining", true, 800}, {"Paper", "pulp-and-paper", true, 500}, {"Glass", "glass", false, 400}, {"Textiles", "textiles-leather-apparel", false, 500}, {"Food industry", "food-beverage-tobacco", false, 500},
	{"Coal mines", "coal-mining", false, 700}, {"Iron mines", "iron-mining", false, 500}, {"Copper mines", "copper-mining", false, 500}, {"Bauxite mines", "bauxite-mining", false, 300},
}

// makers are the kinds only Wikidata has, and by far not all of them.
var makers = map[string]string{"Q41793764": "Cars", "Q47509284": "Cars", "Q4168959": "Chips", "Q190928": "Shipyards"}
var makerKinds = []string{"Cars", "Chips", "Shipyards"}

func parseAssets(b []byte, p *Plants, kind int, sized bool, env *Env) (int, error) {
	var d struct {
		Assets []struct {
			Name, Country, AssetType string
			EmissionsSummary         []struct{ Capacity, EmissionsQuantity *float64 }
			Owners                   []struct{ CompanyName string }
			Centroid                 *struct{ Geometry []float64 }
		}
	}
	if err := readJSON(b, &d); err != nil {
		return 0, err
	}
	n := 0
	for _, a := range d.Assets {
		if a.Centroid == nil || len(a.Centroid.Geometry) != 2 || a.Name == "" || env.Geo.ByISO3(a.Country) == nil {
			continue
		}
		var co2, size float64
		if len(a.EmissionsSummary) > 0 {
			if v := a.EmissionsSummary[0].EmissionsQuantity; v != nil {
				co2 = *v
			}
			if v := a.EmissionsSummary[0].Capacity; v != nil && sized {
				size = *v
			}
		}
		owner := ""
		if len(a.Owners) > 0 {
			owner = strings.TrimSpace(a.Owners[0].CompanyName)
		}
		p.add(kind, tidy(a.Name), a.Country, owner, a.AssetType, a.Centroid.Geometry[1], a.Centroid.Geometry[0], co2, size)
		n++
	}
	return n, nil
}

var wkt = regexp.MustCompile(`^Point\((-?[\d.]+) (-?[\d.]+)\)$`)

func addMakers(rows []binding, p *Plants, first int, env *Env) int {
	seen := map[string]bool{}
	for _, r := range rows {
		at := wkt.FindStringSubmatch(r["at"].Value)
		id, kind, name := r["f"].Value, makers[itemOf(r["c"].Value)], r["fLabel"].Value
		if at == nil || kind == "" || seen[id] || item.MatchString(name) || env.Geo.ByISO3(r["iso"].Value) == nil {
			continue
		}
		seen[id] = true
		how := ""
		if n := num(r["staff"].Value); n >= 50 {
			how = strconv.Itoa(int(n)) + " people"
		}
		p.add(first+slices.Index(makerKinds, kind), name, r["iso"].Value, r["owner"].Value, how, num(at[2]), num(at[1]), 0, 0)
	}
	return len(seen)
}

const makersQuery = `SELECT ?f ?fLabel ?c ?at ?iso (SAMPLE(?ol) AS ?owner) (MAX(?n) AS ?staff) WHERE { VALUES ?c { wd:Q41793764 wd:Q47509284 wd:Q4168959 wd:Q190928 } ?f wdt:P31 ?c; wdt:P625 ?at; wdt:P17/wdt:P298 ?iso. FILTER NOT EXISTS{?f wdt:P576 ?x} FILTER NOT EXISTS{?f wdt:P3999 ?y} FILTER NOT EXISTS{?f wdt:P582 ?z} OPTIONAL{?f wdt:P1128 ?n} OPTIONAL{?f wdt:P127|wdt:P137 ?o. ?o rdfs:label ?ol. FILTER(LANG(?ol)="en")} SERVICE wikibase:label{bd:serviceParam wikibase:language "en,mul,de,fr,es,it,nl,pl,sv"} } GROUP BY ?f ?fLabel ?c ?at ?iso`

func fetchPlants(ctx context.Context, env *Env) (*Result, error) {
	p := &Plants{Year: env.Now().UTC().Year() - 1}
	n, missed := 0, []string{}
	var last error
	for i, w := range works {
		p.Kinds = append(p.Kinds, w.kind)
		r, err := env.HTTP.Get(ctx, egress.Req{Fresh: true, Timeout: time.Minute, URL: fmt.Sprintf("https://api.climatetrace.org/v6/assets?limit=%d&subsectors=%s&year=%d", w.most, w.sector, p.Year)})
		got := 0
		if err == nil {
			got, err = parseAssets(r.Body, p, i, w.sized, env)
		}
		if err != nil || got == 0 {
			missed, last = append(missed, w.kind), cmp.Or(err, errors.New("nothing came"))
		}
		n += got
	}
	if n < 2000 {
		return nil, fmt.Errorf("too few works came: %w", cmp.Or(last, errors.New("no reason given")))
	}
	p.Kinds = append(p.Kinds, makerKinds...)
	if rows, err := askWikidata(ctx, env, makersQuery); err != nil {
		missed = append(missed, makerKinds...)
	} else {
		n += addMakers(rows, p, len(works), env)
	}
	res, err := jsonBlob("plants", p, env.Now().Unix(), n)
	if err == nil && len(missed) > 0 {
		res.Retry, res.Note = 6*time.Hour, "These did not come and will be asked for again: "+strings.ToLower(strings.Join(missed, ", "))+"."
	}
	return res, err
}

func makingFeeds() []Source {
	return []Source{
		{ID: "harvests", Name: "Harvests, meat, milk and fish", Org: "FAO via Our World in Data", Class: "academic", Home: "https://ourworldindata.org/agricultural-production", Terms: "CC BY 4.0", Every: 14 * days, Fetch: fetchHarvests},
		{ID: "goods", Name: "Who sells and buys 36 kinds of goods", Org: "United Nations Comtrade", Class: "official", Home: "https://comtradeplus.un.org/", Terms: "Free to use, credit UN Comtrade", Every: 30 * days, Fetch: fetchGoods},
		{ID: "plants", Name: "Large works, factories and mines", Org: "Climate TRACE and Wikidata", Class: "academic", Home: "https://climatetrace.org/", Terms: "CC BY 4.0; CC0", Every: 30 * days, Fetch: fetchPlants},
	}
}

// Package geo answers "where is this?" without calling anyone: great-circle
// maths, point-in-country lookup, the theatre cities and a headline gazetteer.
package geo

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"unicode"
)

const EarthKm = 6371.0088

func rad(d float64) float64 { return d * math.Pi / 180 }
func deg(r float64) float64 { return r * 180 / math.Pi }

// Km is the great-circle distance between two points.
func Km(lat1, lon1, lat2, lon2 float64) float64 {
	dLat, dLon := rad(lat2-lat1), rad(lon2-lon1)
	a := math.Pow(math.Sin(dLat/2), 2) + math.Cos(rad(lat1))*math.Cos(rad(lat2))*math.Pow(math.Sin(dLon/2), 2)
	return 2 * EarthKm * math.Asin(math.Min(1, math.Sqrt(a)))
}

// Bearing is the initial compass bearing from the first point to the second.
func Bearing(lat1, lon1, lat2, lon2 float64) float64 {
	y := math.Sin(rad(lon2-lon1)) * math.Cos(rad(lat2))
	x := math.Cos(rad(lat1))*math.Sin(rad(lat2)) - math.Sin(rad(lat1))*math.Cos(rad(lat2))*math.Cos(rad(lon2-lon1))
	return math.Mod(deg(math.Atan2(y, x))+360, 360)
}

// AngleDiff is the unsigned difference between two bearings, 0 to 180.
func AngleDiff(a, b float64) float64 {
	d := math.Mod(math.Abs(a-b), 360)
	if d > 180 {
		return 360 - d
	}
	return d
}

var rose = [...]string{"N", "NNE", "NE", "ENE", "E", "ESE", "SE", "SSE", "S", "SSW", "SW", "WSW", "W", "WNW", "NW", "NNW"}

// Compass names a bearing.
func Compass(b float64) string { return rose[int(math.Mod(b+11.25, 360)/22.5)] }

// CapShare is the fraction of the Earth's surface within r km of a point.
func CapShare(r float64) float64 { return (1 - math.Cos(math.Min(math.Pi, r/EarthKm))) / 2 }

// Country is one Natural Earth admin-0 unit.
type Country struct {
	ID     int     `json:"id"`
	ISO3   string  `json:"iso3"`
	ISO2   string  `json:"iso2"`
	FIPS   string  `json:"fips"`
	Name   string  `json:"name"`
	Short  string  `json:"short"`
	Region string  `json:"region"`
	Lat    float64 `json:"lat"`
	Lon    float64 `json:"lon"`
	Rank   int     `json:"rank"`
	Pop    int64   `json:"pop"`

	Polys [][][][2]float64 `json:"polys,omitempty"`
	boxes [][4]float64
}

// City is a place whose weather and air can be followed.
type City struct {
	ID      int     `json:"id"`
	Name    string  `json:"name"`
	ISO3    string  `json:"iso3"`
	Admin   string  `json:"admin"`
	Lat     float64 `json:"lat"`
	Lon     float64 `json:"lon"`
	Pop     int64   `json:"pop"`
	Elev    float64 `json:"elev"`
	TZ      string  `json:"tz"`
	Capital bool    `json:"capital"`
}

// Theatres are the countries that every copy watches: the ten with the most
// people and the rest of the G20, most populous first. The reader can add others.
var Theatres = []string{
	"IND", "CHN", "USA", "IDN", "PAK", "NGA", "BRA", "BGD", "RUS", "ETH", "MEX", "JPN", "TUR", "DEU", "GBR", "FRA", "ZAF", "ITA", "KOR", "ARG", "CAN", "SAU", "AUS",
}

// G20 are the nineteen countries of the group. Its other two members, the
// European Union and the African Union, are not countries.
var G20 = []string{"ARG", "AUS", "BRA", "CAN", "CHN", "DEU", "FRA", "GBR", "IDN", "IND", "ITA", "JPN", "KOR", "MEX", "RUS", "SAU", "TUR", "USA", "ZAF"}

//go:embed data/countries.json.gz
var countriesGz []byte

//go:embed data/cities.json
var citiesJSON []byte

//go:embed data/towns.json.gz
var townsGz []byte

//go:embed data/spots.json.gz
var spotsGz []byte

//go:embed data/gazetteer.json.gz
var gazetteerGz []byte

type vertex struct {
	lat, lon float64
	c        *Country
}

type place struct {
	Mention
	reach int // how far the name can be trusted, see tools/prep-geo.mjs
}

// Spot is a town that serves to say where something is.
type Spot struct {
	Name     string
	Lat, Lon float64
	ISO3     string
}

// DB is the loaded geography. Only the list of watched countries can change
// after Load.
type DB struct {
	Countries []*Country
	iso3      map[string]*Country
	iso2      map[string]*Country
	fips      map[string]*Country
	name      map[string]*Country
	city      map[int]*City
	towns     map[string][]City // of every country, capital first
	spots     []Spot            // sorted by country
	spotsOf   map[string][]Spot
	zones     map[string]string
	watch     atomic.Pointer[watch]
	coast     map[[2]int][]vertex         // 2-degree cells
	places    map[string]place            // names that mean the same to everybody
	home      map[string]map[string]place // names by country, also those that mean something else abroad
	maxWords  int
}

func gunzip(b []byte, v any) error {
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return err
	}
	raw, err := io.ReadAll(zr)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}

const cellDeg = 2.0

func cellOf(lat, lon float64) [2]int {
	return [2]int{int(math.Floor(lat / cellDeg)), int(math.Floor(lon / cellDeg))}
}

// Load parses the embedded datasets and builds the lookup indexes.
func Load() (*DB, error) {
	db := &DB{
		iso3: map[string]*Country{}, iso2: map[string]*Country{}, fips: map[string]*Country{}, name: map[string]*Country{},
		city: map[int]*City{}, towns: map[string][]City{}, coast: map[[2]int][]vertex{}, places: map[string]place{}, home: map[string]map[string]place{},
	}
	if err := gunzip(countriesGz, &db.Countries); err != nil {
		return nil, err
	}
	for _, c := range db.Countries {
		// Small territories share their parent's code; the parent wins.
		if old := db.iso3[c.ISO3]; old == nil || c.Pop > old.Pop {
			db.iso3[c.ISO3] = c
			if c.ISO2 != "" {
				db.iso2[c.ISO2] = c
			}
		}
		if c.FIPS != "" && db.fips[c.FIPS] == nil {
			db.fips[c.FIPS] = c
		}
		db.name[Fold(c.Name)] = c
		db.name[Fold(c.Short)] = c
		for _, poly := range c.Polys {
			box := [4]float64{90, 180, -90, -180}
			for i, p := range poly[0] {
				box[0], box[1] = math.Min(box[0], p[1]), math.Min(box[1], p[0])
				box[2], box[3] = math.Max(box[2], p[1]), math.Max(box[3], p[0])
				if i%2 == 0 {
					k := cellOf(p[1], p[0])
					db.coast[k] = append(db.coast[k], vertex{p[1], p[0], c})
				}
			}
			c.boxes = append(c.boxes, box)
		}
	}
	for iso, name := range everyday {
		c := db.iso3[iso]
		c.Name, db.name[Fold(name)] = name, c
	}
	db.iso3["USA"].Short = "United States"
	for _, c := range db.Countries {
		if len([]rune(c.Name)) <= 14 {
			c.Short = c.Name // "South Sudan" needs no "S. Sudan"
		}
	}
	db.iso3["GBR"].Short = "UK"
	// Codes GDELT uses that Natural Earth leaves blank.
	for code, iso := range map[string]string{"IS": "ISR", "NO": "NOR", "WE": "PSE", "GZ": "PSE", "OD": "SSD"} {
		db.fips[code] = db.iso3[iso]
	}
	var first, more []City
	if err := json.Unmarshal(citiesJSON, &first); err != nil {
		return nil, err
	}
	if err := gunzip(townsGz, &more); err != nil {
		return nil, err
	}
	for _, c := range append(first, more...) {
		db.city[c.ID] = &c
		db.towns[c.ISO3] = append(db.towns[c.ISO3], c)
	}
	db.zones = zonesOf(db.towns)
	if err := db.loadSpots(); err != nil {
		return nil, err
	}
	if err := db.Watch(nil); err != nil {
		return nil, err
	}
	return db, db.loadGazetteer()
}

func (db *DB) ByISO3(s string) *Country { return db.iso3[s] }
func (db *DB) ByISO2(s string) *Country { return db.iso2[strings.ToUpper(s)] }
func (db *DB) ByFIPS(s string) *Country { return db.fips[s] }
func (db *DB) ByName(s string) *Country { return db.name[Fold(s)] }
func (db *DB) City(id int) *City        { return db.city[id] }

// CitiesOf lists the cities of a country that can be followed, capital first.
func (db *DB) CitiesOf(iso3 string) []City { return db.towns[iso3] }

// Browsers still call some time zones by their older names.
var oldZones = map[string]string{
	"Asia/Kolkata": "Asia/Calcutta", "Asia/Ho_Chi_Minh": "Asia/Saigon", "Asia/Kathmandu": "Asia/Katmandu", "Asia/Yangon": "Asia/Rangoon", "Europe/Kyiv": "Europe/Kiev",
	"America/Argentina/Buenos_Aires": "America/Buenos_Aires", "America/Nuuk": "America/Godthab", "Atlantic/Faroe": "Atlantic/Faeroe", "Africa/Asmara": "Africa/Asmera",
	"Pacific/Chuuk": "Pacific/Truk", "Pacific/Pohnpei": "Pacific/Ponape", "America/Argentina/Cordoba": "America/Cordoba", "America/Indiana/Indianapolis": "America/Indianapolis",
}

func zonesOf(towns map[string][]City) map[string]string {
	out, most := map[string]string{}, map[string]int64{}
	for iso, l := range towns {
		for _, c := range l {
			if out[c.TZ] == "" || c.Pop > most[c.TZ] {
				out[c.TZ], most[c.TZ] = iso, c.Pop
			}
		}
	}
	for name, old := range oldZones {
		if out[name] != "" {
			out[old] = out[name]
		} else if out[old] != "" {
			out[name] = out[old]
		}
	}
	return out
}

// Zones tells which country lives by each time zone, so that the window can
// guess where the reader is without asking anybody.
func (db *DB) Zones() map[string]string { return db.zones }

// Spare is how many countries can be added. Open-Meteo gives away 10,000
// answers a day, and the cities of 31 countries need two thirds of them.
const Spare = 8

type watch struct {
	added, all []string
	cities     []City
}

// Watch replaces the countries that are watched besides the Theatres.
func (db *DB) Watch(more []string) error {
	w := &watch{all: slices.Clone(Theatres)}
	for _, iso := range more {
		if slices.Contains(w.all, iso) {
			continue
		}
		c := db.ByISO3(iso)
		if c == nil {
			return fmt.Errorf("GIOS knows no country %q", iso)
		}
		if len(db.towns[iso]) == 0 {
			return fmt.Errorf("GIOS knows no city of %s", c.Name)
		}
		w.added, w.all = append(w.added, iso), append(w.all, iso)
	}
	if len(w.added) > Spare {
		return fmt.Errorf("no more than %d countries can be added, because the free weather service sets a limit", Spare)
	}
	for _, iso := range w.all {
		w.cities = append(w.cities, db.towns[iso]...)
	}
	db.watch.Store(w)
	return nil
}

// Watched lists the watched countries, the Theatres first. Added lists only
// the others, and Cities the cities of all of them.
func (db *DB) Watched() []string { return db.watch.Load().all }
func (db *DB) Added() []string   { return db.watch.Load().added }
func (db *DB) Cities() []City    { return db.watch.Load().cities }

func inRing(lat, lon float64, ring [][2]float64) bool {
	in := false
	for i, j := 0, len(ring)-1; i < len(ring); j, i = i, i+1 {
		if (ring[i][1] > lat) != (ring[j][1] > lat) &&
			lon < (ring[j][0]-ring[i][0])*(lat-ring[i][1])/(ring[j][1]-ring[i][1])+ring[i][0] {
			in = !in
		}
	}
	return in
}

// At returns the country containing a point, or nil at sea.
func (db *DB) At(lat, lon float64) *Country {
	for _, c := range db.Countries {
		for i, b := range c.boxes {
			if lat < b[0] || lat > b[2] || lon < b[1] || lon > b[3] || !inRing(lat, lon, c.Polys[i][0]) {
				continue
			}
			hole := false
			for _, h := range c.Polys[i][1:] {
				hole = hole || inRing(lat, lon, h)
			}
			if !hole {
				return c
			}
		}
	}
	return nil
}

// Near returns the country at a point or, offshore, the closest one within
// maxKm, with the distance to its shore. Offshore earthquakes matter most to
// the coast they are nearest.
func (db *DB) Near(lat, lon, maxKm float64) (*Country, float64) {
	if c := db.At(lat, lon); c != nil {
		return c, 0
	}
	var best *Country
	bestKm := maxKm
	k := cellOf(lat, lon)
	dy := int(math.Ceil(maxKm / 111 / cellDeg))
	dx := int(math.Ceil(maxKm / 111 / math.Max(0.15, math.Cos(rad(lat))) / cellDeg))
	n := int(360 / cellDeg)
	for y := -dy; y <= dy; y++ {
		for x := -dx; x <= dx; x++ {
			cx := k[1] + x
			if cx < -n/2 {
				cx += n
			} else if cx >= n/2 {
				cx -= n
			}
			for _, v := range db.coast[[2]int{k[0] + y, cx}] {
				if d := Km(lat, lon, v.lat, v.lon); d < bestKm {
					best, bestKm = v.c, d
				}
			}
		}
	}
	return best, bestKm
}

// NearestCity returns the closest watched city and its distance.
func (db *DB) NearestCity(lat, lon float64) (*City, float64) {
	var best *City
	d := math.Inf(1)
	cities := db.Cities()
	for i := range cities {
		if k := Km(lat, lon, cities[i].Lat, cities[i].Lon); k < d {
			best, d = &cities[i], k
		}
	}
	return best, d
}

func (db *DB) loadSpots() error {
	var rows [][4]any
	if err := gunzip(spotsGz, &rows); err != nil {
		return err
	}
	for _, r := range rows {
		db.spots = append(db.spots, Spot{r[0].(string), r[1].(float64), r[2].(float64), r[3].(string)})
	}
	db.spotsOf = map[string][]Spot{}
	for from, i := 0, 1; i <= len(db.spots); i++ {
		if i == len(db.spots) || db.spots[i].ISO3 != db.spots[from].ISO3 {
			db.spotsOf[db.spots[from].ISO3] = db.spots[from:i]
			from = i
		}
	}
	return nil
}

// NearestSpot finds the closest of the towns that are the largest in their
// square degree, among those of one country if it is named.
func (db *DB) NearestSpot(lat, lon float64, iso3 string) (at Spot, km float64) {
	l := db.spots
	if iso3 != "" {
		l = db.spotsOf[iso3]
	}
	km = math.Inf(1)
	for i := range l {
		if math.Abs(l[i].Lat-lat)*111 < km {
			if d := Km(lat, lon, l[i].Lat, l[i].Lon); d < km {
				at, km = l[i], d
			}
		}
	}
	return at, km
}

// From writes how a point lies from a town: "120 km SSW of Tamale".
func (s Spot) From(lat, lon, km float64) string {
	d := fmt.Sprintf("%.0f", km)
	if km >= 100 {
		d = fmt.Sprintf("%.0f", math.Round(km/10)*10)
	}
	if len(d) > 3 {
		d = d[:len(d)-3] + "," + d[len(d)-3:]
	}
	if km < 5 {
		return "near " + s.Name
	}
	return fmt.Sprintf("%s km %s of %s", d, Compass(Bearing(s.Lat, s.Lon, lat, lon)), s.Name)
}

// Whereabouts describes a point by the closest town, or by its coordinates far out.
func (db *DB) Whereabouts(lat, lon float64) string {
	if at, km := db.NearestSpot(lat, lon, ""); km <= 1500 {
		if c := db.ByISO3(at.ISO3); c != nil {
			return at.From(lat, lon, km) + ", " + c.Name
		}
	}
	ns, ew := "N", "E"
	if lat < 0 {
		ns = "S"
	}
	if lon < 0 {
		ew = "W"
	}
	return fmt.Sprintf("%.1f°%s %.1f°%s", math.Abs(lat), ns, math.Abs(lon), ew)
}

var foldMap = map[rune]string{
	'á': "a", 'à': "a", 'â': "a", 'ä': "a", 'ã': "a", 'å': "a", 'ā': "a", 'ă': "a", 'ą': "a", 'é': "e", 'è': "e", 'ê': "e", 'ë': "e", 'ē': "e", 'ę': "e", 'ě': "e",
	'í': "i", 'ì': "i", 'î': "i", 'ï': "i", 'ī': "i", 'ı': "i", 'ó': "o", 'ò': "o", 'ô': "o", 'ö': "o", 'õ': "o", 'ø': "o", 'ō': "o", 'ú': "u", 'ù': "u", 'û': "u",
	'ü': "u", 'ū': "u", 'ů': "u", 'ç': "c", 'ć': "c", 'č': "c", 'ñ': "n", 'ń': "n", 'ň': "n", 'ş': "s", 'ś': "s", 'š': "s", 'ž': "z", 'ź': "z", 'ż': "z", 'ý': "y",
	'ğ': "g", 'ł': "l", 'ř': "r", 'ť': "t", 'ď': "d", 'đ': "d", 'ß': "ss", 'æ': "ae", 'œ': "oe", '\'': "", '’': "", '‘': "", 'ʻ': "", '`': "",
	'ḩ': "h", 'ḥ': "h", 'ţ': "t", 'ṭ': "t", 'ș': "s", 'ț': "t", 'ŏ': "o", 'ŭ': "u", 'ő': "o", 'ű': "u", '\u0307': "", // the dot that İ leaves behind
}

// Fold lowercases a name and strips diacritics and apostrophes.
func Fold(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if v, ok := foldMap[r]; ok {
			b.WriteString(v)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Names that people use, where the atlas has a formal or an outdated one.
var everyday = map[string]string{
	"RUS": "Russia", "KOR": "South Korea", "PRK": "North Korea", "LAO": "Laos", "BRN": "Brunei", "SWZ": "Eswatini", "CPV": "Cabo Verde", "FSM": "Micronesia", "GMB": "Gambia",
	"CZE": "Czechia", "FRO": "Faroe Islands", "STP": "São Tomé and Príncipe", "HMD": "Heard and McDonald Islands", "SGS": "South Georgia and the South Sandwich Islands",
}

// What else headlines call a country and its people. The name itself needs no
// entry, and neither does the plural.
var aliases = map[string]string{
	"AFG": "afghan", "AGO": "angolan", "ALB": "albanian", "ARE": "uae, u.a.e, emirati", "ARG": "argentine, argentinian, argentinean", "ARM": "armenian", "AUS": "australian, aussie", "AUT": "austrian",
	"AZE": "azerbaijani, azeri", "BDI": "burundian", "BEL": "belgian", "BEN": "beninese", "BFA": "burkinabe", "BGD": "bangladeshi", "BGR": "bulgarian", "BHR": "bahraini", "BHS": "bahamian",
	"BIH": "bosnia, bosnian", "BLR": "belarusian, belarussian", "BLZ": "belizean", "BOL": "bolivian", "BRA": "brazilian", "BRB": "barbadian", "BTN": "bhutanese", "CAN": "canadian", "CHE": "swiss",
	"CHL": "chilean", "CHN": "chinese, inner mongolian", "CIV": "ivory coast, ivorian", "CMR": "cameroonian", "COD": "congo, dr congo, drc, democratic republic of congo, congolese",
	"COG": "republic of congo, congo brazzaville", "COL": "colombian", "COM": "comorian", "CPV": "cape verde, cape verdean", "CRI": "costa rican", "CUB": "cuban", "CYP": "cypriot", "CZE": "czech republic, czech",
	"DEU": "german", "DJI": "djiboutian", "DNK": "danish", "DOM": "dominican", "DZA": "algerian", "ECU": "ecuadorian, ecuadorean", "EGY": "egyptian", "ERI": "eritrean", "ESP": "spanish, spaniard",
	"EST": "estonian", "ETH": "ethiopian", "FIN": "finnish", "FJI": "fijian", "FLK": "falkland islands, falklands, malvinas", "FRA": "french", "GAB": "gabonese",
	"GBR": "uk, u.k, britain, great britain, british, briton, scottish, welsh, northern irish", "GEO": "georgian", "GHA": "ghanaian", "GMB": "gambian", "GRC": "greek", "GRL": "greenlandic, greenlander",
	"GTM": "guatemalan", "GUY": "guyanese", "HND": "honduran", "HRV": "croatian, croat", "HTI": "haitian", "HUN": "hungarian", "IDN": "indonesian", "IND": "indian", "IRL": "irish", "IRN": "iranian",
	"IRQ": "iraqi", "ISL": "icelandic", "ISR": "israeli", "ITA": "italian", "JAM": "jamaican", "JOR": "jordanian", "JPN": "japanese", "KAZ": "kazakh", "KEN": "kenyan", "KGZ": "kyrgyz", "KHM": "cambodian",
	"KOR": "republic of korea, south korean, s. korea, s. korean", "KWT": "kuwaiti", "LAO": "laotian", "LBN": "lebanese", "LBR": "liberian", "LBY": "libyan", "LKA": "sri lankan", "LTU": "lithuanian",
	"LVA": "latvian", "MAC": "macau", "MAR": "moroccan", "MDA": "moldovan", "MDG": "malagasy", "MDV": "maldivian", "MEX": "mexican", "MKD": "macedonian, north macedonian", "MLI": "malian", "MLT": "maltese",
	"MMR": "burma, burmese", "MNE": "montenegrin", "MNG": "mongolian", "MOZ": "mozambican", "MRT": "mauritanian", "MUS": "mauritian", "MWI": "malawian", "MYS": "malaysian", "NAM": "namibian",
	"NER": "nigerien", "NGA": "nigerian", "NIC": "nicaraguan", "NLD": "dutch", "NOR": "norwegian", "NPL": "nepali, nepalese", "NZL": "new zealander", "OMN": "omani", "PAK": "pakistani", "PAN": "panamanian",
	"PER": "peruvian", "PHL": "philippine, filipino, filipina", "POL": "polish", "PRI": "puerto rican", "PRK": "north korean, n. korea, n. korean", "PRT": "portuguese", "PRY": "paraguayan",
	"PSE": "gaza, gazan, west bank, palestinian", "QAT": "qatari", "ROU": "romanian", "RUS": "russian", "RWA": "rwandan", "SAU": "saudi", "SDN": "sudanese", "SEN": "senegalese", "SGP": "singaporean",
	"SLE": "sierra leonean", "SLV": "salvadoran, salvadorean", "SOM": "somali", "SRB": "serbian", "SSD": "south sudanese, s. sudan, s. sudanese", "SUR": "surinamese", "SVK": "slovak, slovakian",
	"SVN": "slovenian, slovene", "SWE": "swedish, swede", "SWZ": "swaziland, swazi", "SYC": "seychellois", "SYR": "syrian", "TCD": "chadian", "TGO": "togolese", "THA": "thai", "TJK": "tajik", "TKM": "turkmen",
	"TLS": "east timor, timorese", "TON": "tongan", "TTO": "trinidad, trinidadian", "TUN": "tunisian", "TUR": "turkiye, turkish, turk", "TWN": "taiwanese", "TZA": "tanzanian", "UGA": "ugandan", "UKR": "ukrainian",
	"URY": "uruguayan", "USA": "us, u.s, usa, u.s.a, america, american", "UZB": "uzbek", "VEN": "venezuelan", "VNM": "viet nam, vietnamese", "YEM": "yemeni", "ZAF": "south african, s. africa, s. african",
	"ZMB": "zambian", "ZWE": "zimbabwean",
}

// Names that are far more often a person, a thing or a different place.
var notPlaces = map[string]bool{"jersey": true, "guernsey": true, "georgia": true, "dominica": true, "palau": true, "niue": true}

// These are countries only where something is in them or comes from them.
var people = map[string]bool{"chad": true, "jordan": true}
var within = map[string]bool{"in": true, "from": true, "across": true}

// Names that hold the name of a place and mean something else.
var notThere = []string{
	"latin america", "latin american", "south america", "south american", "north america", "north american", "central america", "central american", "new england", "gulf of mexico", "indian ocean",
	"south china sea", "east china sea", "sea of japan", "gulf of thailand", "philippine sea", "irish sea", "norwegian sea", "georgian bay", "georgian college", "bristol myers", "guinea pig", "norwegian cruise",
}

type word struct {
	s      string
	joined bool // a hyphen stands before it
	tied   bool // a hyphen and a small word follow, as in "Iran-backed"
}

// cut takes a text apart at everything but letters, apostrophes and dots, and
// leaves out the letters of a currency, as in "US$".
func cut(text string) (out []word) {
	from, rs := -1, []rune(text)
	for i := 0; i <= len(rs); i++ {
		if i < len(rs) && (unicode.IsLetter(rs[i]) || unicode.IsMark(rs[i]) || rs[i] == '\'' || rs[i] == '’' || rs[i] == '.') {
			if from < 0 {
				from = i
			}
			continue
		}
		if from >= 0 {
			if s := strings.Trim(string(rs[from:i]), "'’"); s != "" && (i == len(rs) || rs[i] != '$') {
				out = append(out, word{s, from > 1 && rs[from-1] == '-' && unicode.IsLetter(rs[from-2]), i+1 < len(rs) && rs[i] == '-' && unicode.IsLower(rs[i+1])})
			}
			from = -1
		}
	}
	return out
}

// spaced is a name the way the lists hold it.
func spaced(name string) string {
	return strings.Trim(strings.ReplaceAll(Fold(name), "-", " "), ".")
}

// These four are named like countries, and sport and politics treat them so.
var homeNations = map[string]bool{"England": true, "Scotland": true, "Wales": true, "Northern Ireland": true}

func (db *DB) loadGazetteer() error {
	var doc struct {
		Provinces []string
		Places    [][]any
	}
	if err := gunzip(gazetteerGz, &doc); err != nil {
		return err
	}
	longest := func(key string) { db.maxWords = max(db.maxWords, strings.Count(key, " ")+1) }
	for _, r := range doc.Places {
		p := place{Mention{r[0].(string), r[1].(float64), r[2].(float64), r[3].(string), !homeNations[r[0].(string)], doc.Provinces[int(r[5].(float64))]}, int(r[4].(float64))}
		key := spaced(p.Name)
		if len(r) > 6 {
			key = spaced(r[6].(string))
		}
		longest(key)
		if db.home[p.ISO3] == nil {
			db.home[p.ISO3] = map[string]place{}
		}
		db.home[p.ISO3][key] = p
		if p.reach == 0 {
			db.places[key] = p
		}
	}
	nation := func(key string, c *Country) {
		longest(key)
		db.places[key] = place{Mention: Mention{Name: c.Name, Lat: c.Lat, Lon: c.Lon, ISO3: c.ISO3}}
	}
	for _, c := range db.Countries {
		if n := spaced(c.Name); len(n) > 3 && !notPlaces[n] {
			nation(n, c)
		}
	}
	for iso, names := range aliases {
		for n := range strings.SplitSeq(names, ", ") {
			nation(n, db.iso3[iso])
		}
	}
	for _, n := range notThere {
		db.places[n] = place{}
	}
	return nil
}

// Mention is a place named in some text.
type Mention struct {
	Name     string  `json:"name"`
	Lat      float64 `json:"lat"`
	Lon      float64 `json:"lon"`
	ISO3     string  `json:"iso3"`
	Specific bool    `json:"specific"` // a city or province rather than a whole country
	Province string  `json:"-"`
}

// Mentions finds the places named in a headline. Only capitalised words count,
// so "a nice day" never lands on the Riviera. A newsroom at home in a country,
// if there is one, means the places of its own country first.
func (db *DB) Mentions(text, home string) []Mention {
	return db.find(text, func(key string) (place, bool) {
		if p, ok := db.home[home][key]; ok && p.reach < 2 {
			return p, true
		}
		p, ok := db.places[key]
		return p, ok
	})
}

// Areas finds the places of one country in a list that is known to be about
// it. There, Victoria is a state and Nice a city.
func (db *DB) Areas(text, iso3 string) []Mention {
	return db.find(text, func(key string) (place, bool) { p, ok := db.home[iso3][key]; return p, ok })
}

func (db *DB) find(text string, look func(key string) (place, bool)) []Mention {
	words := cut(text)
	// The longest name that starts here, and how many words it has.
	at := func(i int) (place, int) {
		if i >= len(words) || !unicode.IsUpper([]rune(words[i].s)[0]) {
			return place{}, 0
		}
		for n := min(db.maxWords, len(words)-i); n >= 1; n-- {
			var b strings.Builder
			for _, w := range words[i : i+n-1] {
				b.WriteString(w.s + " ")
			}
			last := strings.TrimSuffix(strings.TrimSuffix(words[i+n-1].s, "'s"), "’s") // Indonesia's
			key := strings.Trim(Fold(b.String()+last), ".")
			p, ok := look(key)
			if !ok && strings.HasSuffix(key, "s") { // the Russians
				p, ok = look(key[:len(key)-1])
				ok = ok && !p.Specific
			}
			if ok && (key != "us" || last == "US") && (!people[key] || i > 0 && within[strings.ToLower(words[i-1].s)]) {
				return p, n
			}
		}
		return place{}, 0
	}
	var out []Mention
	seen := map[string]bool{}
	end := -1 // of the last name
	for i := 0; i < len(words); {
		p, n := at(i)
		if n == 0 {
			i++
			continue
		}
		from, to := i, i+n
		i = to
		if p.Name == "" || words[to-1].tied {
			continue
		}
		// Between hyphens, a city needs another place beside it: "Sydney-Hobart",
		// but not the Swiss Crans-Montana or somebody called Rogers-Irvine.
		if p.Specific && words[from].joined && end != from {
			continue
		}
		if p.Specific && to < len(words) && words[to].joined {
			if _, more := at(to); more == 0 {
				continue
			}
		}
		end = to
		if id := p.ISO3 + p.Name; !seen[id] {
			seen[id] = true
			out = append(out, p.Mention)
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Specific && !out[b].Specific })
	return out
}

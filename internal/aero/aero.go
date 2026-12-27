// Package aero knows which call sign flies between which airports, so a plane
// on the globe gets its route without a question to anyone. The table comes
// from the Virtual Radar Server community's standing data, which is in the
// public domain (CC0). It ships inside the program and is renewed now and then.
package aero

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/csv"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gios/internal/geo"
)

// Archive is where the public tables come from.
const Archive = "https://codeload.github.com/vradarserver/standing-data/tar.gz/refs/heads/main"

// Airport is one end of a route.
type Airport struct {
	ICAO string  `json:"icao"`
	IATA string  `json:"iata,omitempty"`
	Name string  `json:"name"`
	City string  `json:"city,omitempty"`
	ISO2 string  `json:"iso2,omitempty"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
	Feet float64 `json:"ft,omitempty"`
}

// Airline is who flies under a three-letter call sign.
type Airline struct {
	ICAO string `json:"icao"`
	IATA string `json:"iata,omitempty"`
	Name string `json:"name"`
}

const wide = 8 // letters kept of a call sign; none is longer

// Table is everything known, packed so that 600 000 call signs take 10 MB.
type Table struct {
	Built    int64 // when the source published it
	Airports []Airport
	Airlines []Airline // sorted by ICAO code
	Calls    []byte    // call signs, sorted, each filled up to eight bytes
	Of       []uint32  // the route that each call sign flies
	Ends     []uint32  // where each route ends in Ports
	Ports    []uint16  // the airports of every route, one after the other

	icao, iata map[string]uint16
}

// Len is how many call signs the table holds.
func (t *Table) Len() int { return len(t.Calls) / wide }

func (t *Table) index() {
	t.icao, t.iata = make(map[string]uint16, len(t.Airports)), make(map[string]uint16, len(t.Airports))
	for i, a := range t.Airports {
		t.icao[a.ICAO] = uint16(i)
		if a.IATA != "" {
			t.iata[a.IATA] = uint16(i)
		}
	}
}

func pad(call string) (b [wide]byte, ok bool) {
	call = strings.ToUpper(strings.TrimSpace(call))
	if len(call) < 4 || len(call) > wide {
		return b, false
	}
	copy(b[:], call)
	return b, true
}

// Route lists the airports a call sign flies between, in order.
func (t *Table) Route(call string) []*Airport {
	key, ok := pad(call)
	if !ok {
		return nil
	}
	n := t.Len()
	i := sort.Search(n, func(i int) bool { return bytes.Compare(t.Calls[i*wide:(i+1)*wide], key[:]) >= 0 })
	if i == n || !bytes.Equal(t.Calls[i*wide:(i+1)*wide], key[:]) {
		return nil
	}
	r, from := t.Of[i], uint32(0)
	if r > 0 {
		from = t.Ends[r-1]
	}
	out := make([]*Airport, 0, 3)
	for _, p := range t.Ports[from:t.Ends[r]] {
		out = append(out, &t.Airports[p])
	}
	return out
}

// Airport finds an airport by its three or four letter code.
func (t *Table) Airport(code string) *Airport {
	code = strings.ToUpper(strings.TrimSpace(code))
	if i, ok := t.icao[code]; ok {
		return &t.Airports[i]
	}
	if i, ok := t.iata[code]; ok && len(code) == 3 {
		return &t.Airports[i]
	}
	return nil
}

// Airline names whoever owns a call sign's three letters. Private planes fly
// under their registration, which has no such letters.
func (t *Table) Airline(call string) *Airline {
	call = strings.ToUpper(strings.TrimSpace(call))
	if len(call) < 4 || strings.ContainsFunc(call[:3], func(r rune) bool { return r < 'A' || r > 'Z' }) || call[3] < '0' || call[3] > '9' {
		return nil
	}
	i, ok := slices.BinarySearchFunc(t.Airlines, call[:3], func(a Airline, c string) int { return strings.Compare(a.ICAO, c) })
	if !ok {
		return nil
	}
	return &t.Airlines[i]
}

// Calls turns what is printed on a ticket, such as GA402, into the call signs
// it may fly under, such as GIA402. A call sign comes back as it is.
func (t *Table) CallsFor(flight string) []string {
	flight = strings.ToUpper(strings.Join(strings.Fields(flight), ""))
	flight = strings.ReplaceAll(flight, "-", "")
	out := []string{}
	if len(flight) >= 3 && len(flight) <= 7 && flight[2] >= '0' && flight[2] <= '9' {
		number := strings.TrimLeft(flight[2:], "0")
		for _, a := range t.Airlines {
			if a.IATA == flight[:2] && number != "" {
				out = append(out, a.ICAO+number)
			}
		}
		// Several airlines may share two letters. Those that fly this number come first.
		sort.SliceStable(out, func(i, j int) bool { return t.Route(out[i]) != nil && t.Route(out[j]) == nil })
	}
	if len(flight) >= 3 && len(flight) <= wide {
		out = append(out, flight)
	}
	return out
}

// Leg picks the part of a route that a plane is on. It answers only when the
// plane is where a flight between the two would be: call signs change hands,
// and a wrong destination is worse than none.
func (t *Table) Leg(call string, lat, lon, track float64) (from, to *Airport) {
	r := t.Route(call)
	best := math.Inf(1)
	for i := 0; i+1 < len(r); i++ {
		a, b := r[i], r[i+1]
		if a == b {
			continue
		}
		whole, gone, left := geo.Km(a.Lat, a.Lon, b.Lat, b.Lon), geo.Km(a.Lat, a.Lon, lat, lon), geo.Km(lat, lon, b.Lat, b.Lon)
		detour := gone + left - whole
		if detour > 150+0.22*whole {
			continue
		}
		// Between the same two points a plane may fly either way. Near the ends
		// it turns, so the heading only counts in the middle.
		if off := geo.AngleDiff(track, geo.Bearing(lat, lon, b.Lat, b.Lon)); gone > 120 && left > 160 && off > 75 {
			continue
		} else if score := detour + 2*off; score < best {
			best, from, to = score, a, b
		}
	}
	return from, to
}

// ---------------------------------------------------------------- the table in use

//go:embed aero.bin.gz
var baked []byte

var (
	mu    sync.Mutex
	inUse *Table
)

// Get returns the table in use, unpacking the one inside the program at first.
func Get() *Table {
	mu.Lock()
	defer mu.Unlock()
	if inUse == nil {
		t, err := Unpack(baked)
		if err != nil {
			t = &Table{}
			t.index()
		}
		inUse = t
	}
	return inUse
}

// Use replaces the table with a newer one.
func Use(b []byte) error {
	t, err := Unpack(b)
	if err != nil {
		return err
	}
	if old := Get(); t.Built < old.Built {
		return nil // the program has been updated since
	}
	mu.Lock()
	inUse = t
	mu.Unlock()
	return nil
}

// Unpack reads a packed table.
func Unpack(b []byte) (*Table, error) {
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	var t Table
	if err := gob.NewDecoder(z).Decode(&t); err != nil {
		return nil, err
	}
	if len(t.Of) != t.Len() || len(t.Ends) == 0 || int(t.Ends[len(t.Ends)-1]) != len(t.Ports) {
		return nil, errors.New("the route table is damaged")
	}
	for i := range t.Airports {
		t.Airports[i].City = city(&t.Airports[i])
	}
	for i := range t.Airlines {
		t.Airlines[i].today()
	}
	t.index()
	return &t, nil
}

// Pack writes a table for Unpack.
func (t *Table) Pack() ([]byte, error) {
	var b bytes.Buffer
	z, err := gzip.NewWriterLevel(&b, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if err := errors.Join(gob.NewEncoder(z).Encode(t), z.Close()); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Build reads the public archive and keeps what a plane's route needs.
func Build(archive io.Reader) (*Table, error) {
	z, err := gzip.NewReader(archive)
	if err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	t := &Table{}
	places := map[string]Airport{}
	routes := map[string]string{}
	const most = 400 << 20 // of unpacked data; today it is 24 MB
	files := tar.NewReader(io.LimitReader(z, most))
	for {
		f, err := files.Next()
		if err == io.EOF {
			break
		} else if err != nil {
			return nil, fmt.Errorf("unexpected format: %w", err)
		}
		_, name, _ := strings.Cut(f.Name, "/")
		if t.Built == 0 && !f.ModTime.IsZero() {
			t.Built = f.ModTime.Unix()
		}
		if f.Typeflag != tar.TypeReg || !strings.HasSuffix(name, ".csv") {
			continue
		}
		var take func(col func(string) string)
		switch {
		case strings.HasPrefix(name, "airports/schema-01/"):
			take = func(col func(string) string) {
				lat, err1 := strconv.ParseFloat(col("Latitude"), 64)
				lon, err2 := strconv.ParseFloat(col("Longitude"), 64)
				feet, _ := strconv.ParseFloat(col("AltitudeFeet"), 64)
				if err1 != nil || err2 != nil || math.Abs(lat) > 90 || math.Abs(lon) > 180 {
					return
				}
				places[col("Code")] = Airport{ICAO: col("Code"), IATA: col("IATA"), Name: col("Name"), City: col("Location"), ISO2: col("CountryISO2"),
					Lat: math.Round(lat*1e4) / 1e4, Lon: math.Round(lon*1e4) / 1e4, Feet: feet}
			}
		case name == "airlines/schema-01/airlines.csv":
			take = func(col func(string) string) {
				if len(col("ICAO")) == 3 && col("Name") != "" {
					t.Airlines = append(t.Airlines, Airline{ICAO: col("ICAO"), IATA: col("IATA"), Name: col("Name")})
				}
			}
		case strings.HasPrefix(name, "routes/schema-01/"):
			take = func(col func(string) string) {
				if key, ok := pad(col("Callsign")); ok && strings.Contains(col("AirportCodes"), "-") {
					routes[string(key[:])] = col("AirportCodes")
				}
			}
		default:
			continue
		}
		r := csv.NewReader(files)
		r.FieldsPerRecord, r.ReuseRecord, r.LazyQuotes = -1, true, true
		head := map[string]int{}
		for {
			row, err := r.Read()
			if err == io.EOF {
				break
			} else if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			if len(head) == 0 {
				for i, h := range row {
					head[strings.TrimPrefix(h, "\ufeff")] = i
				}
				continue
			}
			take(func(h string) string {
				if i, ok := head[h]; ok && i < len(row) {
					return strings.Clone(strings.TrimSpace(row[i]))
				}
				return ""
			})
		}
	}
	if len(routes) < 100000 || len(places) < 5000 || len(t.Airlines) < 1000 {
		return nil, fmt.Errorf("unexpected format: %d routes, %d airports and %d airlines", len(routes), len(places), len(t.Airlines))
	}
	t.fill(places, routes)
	return t, nil
}

func (t *Table) fill(places map[string]Airport, routes map[string]string) {
	calls := make([]string, 0, len(routes))
	used := map[string]bool{}
	for c, r := range routes {
		calls = append(calls, c)
		for a := range strings.SplitSeq(r, "-") {
			used[a] = true
		}
	}
	sort.Strings(calls)
	for code := range used {
		if a, ok := places[code]; ok {
			t.Airports = append(t.Airports, a)
		}
	}
	sort.Slice(t.Airports, func(i, j int) bool { return t.Airports[i].ICAO < t.Airports[j].ICAO })
	sort.Slice(t.Airlines, func(i, j int) bool { return t.Airlines[i].ICAO < t.Airlines[j].ICAO })
	t.Airlines = slices.CompactFunc(t.Airlines, func(a, b Airline) bool { return a.ICAO == b.ICAO })
	t.index()
	seen := map[string]uint32{}
next:
	for _, c := range calls {
		r := routes[c]
		n, ok := seen[r]
		if !ok {
			at := len(t.Ports)
			for a := range strings.SplitSeq(r, "-") {
				i, known := t.icao[a]
				if !known {
					t.Ports = t.Ports[:at]
					continue next
				}
				t.Ports = append(t.Ports, i)
			}
			n = uint32(len(t.Ends))
			t.Ends = append(t.Ends, uint32(len(t.Ports)))
			seen[r] = n
		}
		t.Calls = append(t.Calls, c...)
		t.Of = append(t.Of, n)
	}
}

// Age is how old the table is.
func (t *Table) Age(now time.Time) time.Duration { return now.Sub(time.Unix(t.Built, 0)) }

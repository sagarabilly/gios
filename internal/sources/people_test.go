package sources

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"gios/internal/lands"
)

func newYear() *Env {
	return &Env{Geo: world, Now: func() time.Time { return time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC) }}
}

func names(l []Leader) string {
	var s []string
	for _, x := range l {
		s = append(s, strings.TrimSpace(x.Role+" "+x.Name))
	}
	return strings.Join(s, "; ")
}

func TestHeads(t *testing.T) {
	got := readHeadsPage(string(fixture(t, "heads.txt")), world)
	for iso, want := range map[string][2]string{
		"IDN": {"President Prabowo Subianto", "President Prabowo Subianto"}, // one cell for both offices
		"THA": {"King Vajiralongkorn", "Prime Minister Anutin Charnvirakul"},
		"GBR": {"King Charles III", "Prime Minister Andy Burnham"}, // a note follows the name
		"ATG": {"King Charles III; Governor-General Rodney Williams", "Prime Minister Gaston Browne"},
		"CHN": {"General Secretary of the Communist Party Xi Jinping; President Xi Jinping", "General Secretary of the Communist Party Xi Jinping; Premier Li Qiang"},
		"BRN": {"Sultan Hassanal Bolkiah", "Prime Minister Hassanal Bolkiah"}, // the second time without a link
		"HTI": {"", "Acting Prime Minister Alix Didier Fils-Aimé"},            // nobody is president
		"SMR": {"Captains Regent Gerardo Giovagnoli; Captains Regent William Casali", ""},
		"SDN": {"", "Prime Minister Kamil Idris"}, // a council without names
		"XKX": {"President Justina Shiroka Pula", "Prime Minister Albin Kurti"},
		"TWN": {"President Lai Ching-te", "Premier Cho Jung-tai"}, // a second heading names who claims it
	} {
		h := got[iso]
		if h == nil {
			t.Errorf("%s is missing", iso)
			continue
		}
		if s, g := names(h.State), names(h.Gov); s != want[0] || g != want[1] {
			t.Errorf("%s: %q and %q, want %q", iso, s, g, want)
		}
	}
	if s := names(got["CHE"].State); !strings.HasPrefix(s, "President Guy Parmelin; Vice President Ignazio Cassis; Karin Keller-Sutter") || len(got["CHE"].Gov) != 7 || strings.Contains(s, "Chiesa") {
		t.Errorf("the seven of Switzerland: %q", s)
	}
	if s := names(got["BIH"].State); !strings.Contains(s, "Croat member Darijana Filipović") || strings.Contains(names(got["BIH"].Gov), "member") {
		t.Errorf("the three of Bosnia: %q", s)
	}
}

func TestLeadersOfWikidata(t *testing.T) {
	row := func(iso, id, name, start, end string) string {
		return fmt.Sprintf(`{"iso":{"value":%q},"p":{"value":"http://www.wikidata.org/entity/%s"},"pLabel":{"value":%q},"start":{"value":%q},"end":{"value":%q}}`, iso, id, name, start, end)
	}
	rows, err := parseSparql([]byte(`{"results":{"bindings":[` + strings.Join([]string{
		row("USA", "Q1", "A", "2017-01-20T00:00:00Z", ""), row("USA", "Q1", "A", "2025-01-20T00:00:00Z", ""), // came back
		row("FRA", "Q2", "Gone", "2020-01-01T00:00:00Z", "2024-01-01T00:00:00Z"), row("FRA", "Q3", "Not yet", "2027-01-01T00:00:00Z", ""),
		row("DEU", "Q4", "Q4", "", ""), row("ZZZ", "Q5", "B", "", ""), row("JPN", "Q6", "C", "t1234", ""), row("ITA", "Q7", "D", "2020-01-01T00:00:00Z", "t99"),
	}, ",") + `]}}`))
	if err != nil {
		t.Fatal(err)
	}
	got := readHeads(rows, newYear())
	if len(got) != 2 || got["USA"][0].Since != "2025-01-20" || got["JPN"][0].Since != "" {
		t.Errorf("got %+v", got)
	}
}

func TestSamePerson(t *testing.T) {
	for _, x := range []struct {
		a, b string
		want bool
	}{
		{"Prabowo Subianto", "PRABOWO Subianto Djojohadikusumo", true}, {"Luiz Inácio Lula da Silva", "Luiz Inacio LULA da Silva", true}, {"Naruhito", "NARUHITO", true},
		{"Hun Sen", "Hun Manet", false}, {"Andrej Babiš", "Andrej Plenković", false}, {"", "X", false}, {"Kim Jong Un", "KIM Jong Un", true},
	} {
		if got := samePerson(x.a, x.b); got != x.want {
			t.Errorf("%s and %s: %v", x.a, x.b, got)
		}
	}
	if d := sinceLand("Prime Minister ANUTIN Charnvirakul (since 5 Sep 2025)", "Anutin Charnvirakul"); d != "2025-09-05" {
		t.Errorf("since %q", d)
	}
	if d := sinceLand("Prime Minister Sushila KARKI (since 12 September 2025)", "Balen Shah"); d != "" {
		t.Errorf("another person's day was taken: %q", d)
	}
}

func TestElections(t *testing.T) {
	r, err := ParseElections(fixture(t, "ipu-elections.json"), newYear())
	if err != nil {
		t.Fatal(err)
	}
	var l []Election
	if err := json.Unmarshal(r.Blobs["elections"].Data, &l); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for i, e := range l {
		k := e.ISO3 + e.Chamber + fmt.Sprint(e.Upper)
		if e.Day > "2026-12-29" || i > 0 && e.Day > l[i-1].Day {
			t.Errorf("%s on %s is out of order", k, e.Day)
		}
		if e.Next != "" && e.Next <= e.Day {
			t.Errorf("%s: the next election %s lies before the last", k, e.Next)
		}
		if seen[k] && e.Chamber != "" {
			t.Errorf("%s appears twice", k)
		}
		seen[k] = true
	}
	i := slices.IndexFunc(l, func(e Election) bool { return e.ISO3 == "JPN" && !e.Upper })
	if i < 0 || l[i].Chamber != "House of Representatives" || l[i].By[0] != (Bench{"Liberal Democratic Party (LDP)", 315}) {
		t.Errorf("Japan: %+v", l[max(i, 0)])
	}
}

// The IPU also lists councils nobody votes for, houses that are no more, formal names of countries and numbers in quotes.
func TestHousesOfParliament(t *testing.T) {
	var all, more struct {
		Data []json.RawMessage `json:"data"`
	}
	if json.Unmarshal(fixture(t, "ipu-houses.json"), &all) != nil || json.Unmarshal(fixture(t, "ipu-elections.json"), &more) != nil {
		t.Fatal("the examples cannot be read")
	}
	all.Data = append(all.Data, more.Data...)
	whole, _ := json.Marshal(all)
	r, err := ParseElections(whole, newYear())
	if err != nil {
		t.Fatal(err)
	}
	var l []Election
	if err := json.Unmarshal(r.Blobs["elections"].Data, &l); err != nil {
		t.Fatal(err)
	}
	type house struct {
		iso, name string
		named     bool
	}
	got := map[house]Election{}
	for _, e := range l {
		got[house{e.ISO3, e.Chamber, e.Named}] = e
		if e.ISO3 == "BFA" && e.Chamber != "People's Legislative Assembly" {
			t.Errorf("Burkina Faso still has its %s", e.Chamber)
		}
	}
	for _, h := range []house{
		{"SAU", "Shura Council", true}, {"ZAF", "National Council of Provinces", true}, {"JOR", "Senate", true}, {"ARE", "Federal National Council", false}, {"TJK", "National Assembly", false},
		{"RUS", "State Duma", false}, {"TUR", "Grand National Assembly of Türkiye", false}, {"KOR", "National Assembly", false}, {"HRV", "Croatian Parliament", false}, {"GMB", "National Assembly", false},
		{"IRN", "Islamic Parliament of Iran", false}, {"BOL", "Chamber of Deputies", false}, {"BFA", "People's Legislative Assembly", false},
	} {
		if _, ok := got[h]; !ok {
			t.Errorf("%s: no %s (appointed: %v)", h.iso, h.name, h.named)
		}
	}
	if m := got[house{"MEX", "Chamber of Deputies", false}]; len(m.By) != 4 || m.By[0] != (Bench{"National Regeneration Movement (Morena)", 236}) {
		t.Errorf("Mexico: %+v", m.By)
	}
}

func TestPartyNames(t *testing.T) {
	for in, want := range map[string]string{
		"jp-liberal_democratic_party_ldp": "Liberal Democratic Party (LDP)", "br-liberal_party_pl": "Liberal Party (PL)", "in-samajwadi_party_sp": "Samajwadi Party (SP)", "br-brazil_union_uni_o": "Brazil Union",
		"jp-democratic_party_for_the_people": "Democratic Party for the People", "independents": "Independents", "br-novo": "Novo", "": "", "id-national_mandate_party_pan": "National Mandate Party (PAN)",
		"id-indonesian_democratic_party_struggle_pdi_p": "Indonesian Democratic Party Struggle (PDIP)", "xx-forward_as_one": "Forward as One",
		"id-party_of_functional_groups_golkar_": "Party of Functional Groups (Golkar)", "tr-felicity_party_saadet_": "Felicity Party (Saadet)", "gb-green_party_0": "Green Party", "gb-reform-uk": "Reform UK", "de-ssw": "SSW",
		"fr-republicans_lr": "Republicans (LR)", "bd-national-citizen-party-(ncp)": "National Citizen Party (NCP)", "dk-socialist_people_s_party_sf_": "Socialist People's Party (SF)", "fr-horizons-(hor)": "Horizons (HOR)",
		"ca-bloc_qu__b__cois_bq": "Bloc Québécois", "de-alternative_germany_afd": "Alternative for Germany (AfD)",
	} {
		if got := partyName(in); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}

func owid(rows ...string) []byte {
	s := "\ufeffentity,code,year,value,other\n" + strings.Join(rows, "\n") + "\n"
	for i, iso := range []string{"AFG", "ALB", "DZA", "AGO", "ARG", "ARM", "AUS", "AUT", "AZE", "BHR", "BGD", "BLR", "BEL", "BEN", "BTN", "BOL", "BIH", "BWA", "BRA", "BGR"} {
		s += fmt.Sprintf("x,%s,2024,%d,%d\n", iso, i+1, i+50)
	}
	return []byte(s)
}

func TestGrapher(t *testing.T) {
	got := map[string]string{}
	err := grapher(owid("Indonesia,IDN,2019,4,", "Indonesia,IDN,2022,5,9", "Indonesia,IDN,2023,,7", "Asia,,2024,8,", "France,FRA,1990,3,", "Spain,ESP,2030,3,", "World,OWID_WRL,2024,99,"), "", 2026, func(c string, y int, v string) { got[c] = fmt.Sprint(y, " ", v) })
	if err != nil || got["IDN"] != "2022 5" || got["FRA"] != "" || got["ESP"] != "" || got[""] != "" || got["OWID_WRL"] != "2024 99" {
		t.Errorf("%v %v", got, err)
	}
	if err := grapher(owid("Indonesia,IDN,2019,4,6"), "other", 2026, func(c string, _ int, v string) { got[c] = v }); err != nil || got["IDN"] != "6" {
		t.Errorf("a named column: %q %v", got["IDN"], err)
	}
	for _, bad := range [][]byte{owid(), []byte("<html>"), []byte("entity,code,year,value\nx,IDN,2024,1\n")} {
		if err := grapher(bad, map[bool]string{true: "gone"}[len(bad) > 200], 2026, func(string, int, string) {}); err == nil {
			t.Errorf("%.30q was taken", bad)
		}
	}
}

func TestHarvest(t *testing.T) {
	h, err := readHarvest(owid("World,OWID_WRL,2024,1000,", "Indonesia,IDN,2024,500,", "Kenya,KEN,2010,900,", "Africa (FAO),,2024,800,"), newYear())
	if err != nil || h.World != 1000 || h.Year != 2024 || h.ISO3[0] != "IDN" || h.T[0] != 500 || slices.Contains(h.ISO3, "KEN") {
		t.Errorf("%+v %v", h, err)
	}
}

func TestTradeOfGoods(t *testing.T) {
	rows, err := parseComtrade([]byte(`{"data":[{"reporterCode":842,"partnerCode":0,"flowCode":"X","cmdCode":"8542","primaryValue":10},{"reporterCode":490,"partnerCode":0,"flowCode":"X","cmdCode":"8542","primaryValue":30},
		{"reporterCode":490,"partnerCode":0,"flowCode":"X","cmdCode":"8542","primaryValue":30},{"reporterCode":360,"partnerCode":0,"flowCode":"M","cmdCode":"8542","primaryValue":5},{"reporterCode":97,"partnerCode":0,"flowCode":"X","cmdCode":"8542","primaryValue":500}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if f := flowOf(rows, "X"); f.Total != 40 || f.N != 2 || fmt.Sprint(f.ISO3) != "[TWN USA]" { // the European Union as a whole is no country
		t.Errorf("%+v", f)
	}
	if _, err := parseComtrade([]byte(`{"error":"Maximum number of periods for preview is 1"}`)); err == nil {
		t.Error("a refusal was taken for an answer")
	}
	for in, want := range map[string]int{"2026-12-29": 2025, "2026-07-31": 2024, "2027-01-01": 2025} {
		d, _ := time.Parse(time.DateOnly, in)
		if got := tradeYear(d); got != want {
			t.Errorf("%s: %d, want %d", in, got, want)
		}
	}
	told := Flow{Total: 100, ISO3: []string{"CHN", "USA"}, V: []float64{70, 30}, N: 2}
	buyers := []tradeRow{{156, 490, "M", "8542", 60}, {156, 490, "M", "8542", 60}, {392, 490, "M", "8542", 25}, {156, 842, "M", "8542", 90}, {97, 490, "M", "8542", 999}}
	if f := hear(told, buyers, "8542"); f.Total != 185 || f.N != 2 || fmt.Sprint(f.ISO3, f.V, f.Heard) != "[TWN CHN USA] [85 70 30] [TWN]" {
		t.Errorf("heard from buyers: %+v", f)
	}
	if f := hear(told, buyers, "8802"); f.Total != 245 || fmt.Sprint(f.ISO3, f.Heard) != "[USA TWN CHN] [TWN USA]" {
		t.Errorf("aircraft: %+v", f)
	}
	if fmt.Sprint(told.ISO3) != "[CHN USA]" {
		t.Error("what a country told was changed")
	}
	for _, g := range goods {
		for _, l := range silent(g.group, g.code) {
			for _, iso := range l {
				if m49Of[iso] == 0 {
					t.Errorf("no number of the UN for %s", iso)
				}
			}
		}
	}
	codes := map[string]bool{}
	for _, g := range goods {
		if codes[g.code] || len(g.code) != 4 {
			t.Errorf("goods %s", g.code)
		}
		codes[g.code] = true
	}
	for _, iso := range world.Watched() {
		if m49Of[iso] == 0 {
			t.Errorf("no number of the UN for %s", iso)
		}
	}
}

func TestPlants(t *testing.T) {
	for in, want := range map[string]string{"CHN-Yulin_methanol": "Yulin methanol", "KPC Operation Coal Mine": "KPC Operation Coal Mine", "Formosa Corp. , Mailiao": "Formosa Corp., Mailiao"} {
		if got := tidy(in); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	p := &Plants{}
	n, err := parseAssets([]byte(`{"assets":[{"Name":"Krakatau Steel","Country":"IDN","AssetType":"BF","EmissionsSummary":[{"EmissionsQuantity":1234567.8,"Capacity":3000000}],"Owners":[{"CompanyName":"Krakatau"}],"Centroid":{"Geometry":[106.0,-6.0]}},
		{"Name":"Nowhere","Country":"IDN"},{"Name":"Unknown","Country":"ZZZ","Centroid":{"Geometry":[1,1]}}]}`), p, 0, true, newYear())
	if err != nil || n != 1 || p.Lat[0] != -6 || p.Lon[0] != 106 || p.CO2[0] != 1234568 || p.Cap[0] != 3000000 {
		t.Errorf("%d %+v %v", n, p, err)
	}
	rows, _ := parseSparql([]byte(`{"results":{"bindings":[{"f":{"value":"e/Q9"},"fLabel":{"value":"PAL Indonesia"},"c":{"value":"e/Q190928"},"at":{"value":"Point(112.7 -7.2)"},"iso":{"value":"IDN"},"staff":{"value":"1200"}},
		{"f":{"value":"e/Q9"},"fLabel":{"value":"PAL Indonesia"},"c":{"value":"e/Q190928"},"at":{"value":"Point(112.8 -7.2)"},"iso":{"value":"IDN"}},{"f":{"value":"e/Q10"},"fLabel":{"value":"Q10"},"c":{"value":"e/Q190928"},"at":{"value":"Point(1 2)"},"iso":{"value":"IDN"}}]}}`))
	if got := addMakers(rows, p, 14, newYear()); got != 1 || p.Kind[1] != 16 || p.Lat[1] != -7.2 || p.How[1] != "1200 people" {
		t.Errorf("%d %+v", got, p)
	}
	if l := len(p.Name); l != 2 || len(p.Owner) != l || len(p.How) != l || len(p.ISO3) != l || len(p.Cap) != l {
		t.Error("columns of different length")
	}
}

func TestLands(t *testing.T) {
	all := lands.All()
	if len(all) < 200 {
		t.Fatalf("only %d countries", len(all))
	}
	for _, iso := range world.Watched() {
		if l := all[iso]; l == nil || l.Form == "" || l.Capital == "" {
			t.Errorf("%s has no profile", iso)
		}
	}
	for iso := range all {
		if world.ByISO3(iso) == nil {
			t.Errorf("%s is not on the map", iso)
		}
	}
}

func TestClip(t *testing.T) {
	for _, x := range [][2]string{{"Short.", "Short."}, {"One sentence here. And then another one", "One sentence here."}, {"Led by many a Mr. Someone of note", "Led by many a Mr. Someone…"}, {"words without any end to them at all", "words without any end to…"}} {
		if got := clip(x[0], 26); got != x[1] {
			t.Errorf("%q", got)
		}
	}
}

func TestPartyNow(t *testing.T) {
	const n, p, d = "ontology#NormalRank", "ontology#PreferredRank", "ontology#DeprecatedRank"
	for want, l := range map[string][]membership{
		"Only":  {{"Only", "", "", n}},
		"New":   {{"Old", "1990", "2008", n}, {"New", "2008", "", n}},
		"":      {{"Never ended", "", "", n}, {"Left again", "2016", "2020", n}},
		"Later": {{"Never ended", "2001", "", n}, {"Later", "2016", "", n}},
		"Best":  {{"Best", "2001", "", p}, {"Side", "2016", "", n}, {"Wrong", "2020", "", d}},
	} {
		if got := partyNow(l); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	if got := partyNow([]membership{{"A", "", "", n}, {"B", "", "", n}}); got != "" {
		t.Errorf("two at once: %q", got)
	}
}

func TestBrackets(t *testing.T) {
	for in, want := range map[string]string{"(Federated States of) Congress": "Congress", "[The] National Assembly": "National Assembly", "a majority (see note 1). The LDP (led by X) won (notes 1, 2).": "a majority. The LDP (led by X) won."} {
		if got := bracket.ReplaceAllString(in, ""); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

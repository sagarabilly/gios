package aero

import (
	"cmp"
	"regexp"
	"strings"
)

// The public table names the town an airport stands in, which is often not the
// city that people fly to: Yogyakarta's airport is in Temon, Medan's in Kuala
// Namu. This is the city that is printed on a ticket.
var printed = func() map[string]string {
	out := map[string]string{}
	for l := range strings.SplitSeq(`
ACE Lanzarote|ADZ San Andrés|ANU Antigua|AOK Karpathos|ASU Asunción|BDA Bermuda|BEG Belgrade|BJX León|BKO Bamako|BLR Bengaluru|BOG Bogotá|BPN Balikpapan|BTH Batam|BVC Boa Vista|CCJ Kozhikode|CCP Concepción
CEB Cebu|CFU Corfu|CGP Chattogram|CHQ Chania|CIA Rome|CNN Kannur|COK Kochi|COR Córdoba|CRK Clark|CRL Charleroi|CTS Sapporo|DLI Da Lat|DMM Dammam|DPS Bali|DSS Dakar|DWC Dubai|EAP Basel-Mulhouse|EAS San Sebastián
EBL Erbil|EFL Kefalonia|EIS Tortola|EVE Harstad-Narvik|FAE Faroe Islands|FLR Florence|FRA Frankfurt|FUE Fuerteventura|GCI Guernsey|GCM Grand Cayman|GIG Rio de Janeiro|GOA Genoa|GOI Goa|GOX Goa|GUM Guam|HAU Haugesund|HET Hohhot
HIA Huai'an|HYN Taizhou|IEV Kyiv|IGU Foz do Iguaçu|INI Niš|IOM Isle of Man|JER Jersey|JHB Johor Bahru|JMK Mykonos|JTR Santorini|KBP Kyiv|KGS Kos|KNH Kinmen|KNO Medan|KOA Kona|KRS Kristiansand|LCA Larnaca|LCG A Coruña|LDE Lourdes
LHW Lanzhou|LOP Lombok|LPA Gran Canaria|LUM Mangshi|MAH Menorca|MCY Sunshine Coast|MDE Medellín|MFE McAllen|MFM Macau|MLA Malta|MLN Melilla|MME Teesside|MPH Boracay|MZG Magong|NAG Nagpur|NAP Naples|NAT Natal|NGO Nagoya|NLU Mexico City
NOC Knock|NTL Newcastle|NYO Nyköping|ODS Odesa|OGG Maui|OVD Asturias|PLS Providenciales|PLZ Gqeberha|PMI Palma de Mallorca|PQC Phu Quoc|PTY Panama City|PUF Pau|PXO Porto Santo|RDU Raleigh-Durham|RFD Rockford|RHO Rhodes|RMU Murcia
RZV Rize|SAL San Salvador|SAP San Pedro Sula|SBH St Barthélemy|SDU Rio de Janeiro|SEZ Mahé|SID Sal|SJO San José|SMI Samos|SPC La Palma|STT St Thomas|SVQ Seville|SZZ Szczecin|TER Terceira|TFN Tenerife|TFS Tenerife|TIR Tirupati
TRF Sandefjord|TRN Turin|TRV Thiruvananthapuram|UIH Quy Nhon|UPG Makassar|USH Ushuaia|USM Ko Samui|VCE Venice|VCS Con Dao|VGA Vijayawada|VIT Vitoria-Gasteiz|VOL Volos|XIY Xi'an|XNA Fayetteville|XRY Jerez de la Frontera|YIA Yogyakarta
ZCO Temuco|ZNZ Zanzibar|ZTH Zakynthos`, "\n") {
		for e := range strings.SplitSeq(l, "|") {
			if code, city, ok := strings.Cut(e, " "); ok {
				out[code] = city
			}
		}
	}
	return out
}()

// The public table is slow to learn that an airline has a new name or code: in
// it LATAM Brasil is still TAM, and Fuji Dream Airlines has the name of a
// company that is long gone. These are the names and codes that they fly under
// today. Each was found in two other places in December 2026, such as Wikidata,
// Wikipedia's list of airline codes and flight trackers, and fits the airports
// that its call signs serve. A dash keeps the code of the table.
var renamed = func() map[string]Airline {
	out := map[string]Airline{}
	for l := range strings.SplitSeq(`
AAH KH|ABQ PA|ABR AG|ACI - Aircalin|AIE 3H|AMV YJ|ANS OY|ARE LA LATAM Colombia|BBD - Bluebird Nordic|BGH 8H|BRQ - Buraq Air|BTN - Bhutan Airlines|CRQ YN|CVA 3C|DVR 3R|EFY - Clic Air|FAH - ASL Airlines Hungary|FCA - Fly-Coop Air Service
FDA JH Fuji Dream Airlines|GAO 5L|GLR 9M|GMT UJ Magnicharters|HFA E2|HKE - HK Express|IRB - Iran Airtour|IZG ZO|JJP - Jetstar Japan|JTD JO|KBZ - Mingalar Aviation Services|KHV - Air Cambodia|KZU - ULS Airlines Cargo|LAA - Libyan Airlines
LAE - LATAM Cargo Colombia|LAM - LAM Mozambique Airlines|LAP LA|LBT - Nouvelair|LCO - LATAM Cargo Chile|LCT YQ TAR Aerolíneas|LHA - Air Central|LLM YC|LNE LA LATAM Ecuador|LNI - Lion Air|LPE LA LATAM Perú|LRS RZ|LWA YL
LXP LA LATAM Express|LYM KG|MDF - Swiftair Hellas|MNE 4O|MTN C2|MXA XN|NGT - Air Dilijans|NRL N5|NYT YT|NYX OJ|OGN OG Originair|PAS IP Pelita Air|PIC - Pacific Airlines|PNX IS|PSC P6|RER - Aeroregional|RFD ZV|RON - Nauru Airlines
SAY U3 Sky Gates Airlines|SDG S5|SEH GQ|SFR - FlySafair|SHA N9|SHS 5G Shirak Avia|SHU HZ Aurora|SID 0S|SIF - AirSial|SNG - LJ Air|SQP PQ|SRN P8|SRU 2I Star Perú|SUT - Summit Air|SYL - Yakutia Airlines|SYR - Syrian Airlines|TAM LA LATAM Brasil|TAP - TAP Air Portugal|TCV - Cabo Verde Airlines|TGN IL
TJK 7J|TMG GM Asia Cargo Airlines|TNO 6R Avianca Cargo México|TOK BV Toki Air|TPA - Avianca Cargo|VRH VR|VTS 5V|WIA WM Winair|WST WU`, "\n") {
		for e := range strings.SplitSeq(l, "|") {
			if icao, rest, ok := strings.Cut(e, " "); ok {
				code, name, _ := strings.Cut(rest, " ")
				out[icao] = Airline{ICAO: icao, IATA: strings.Trim(code, "-"), Name: name}
			}
		}
	}
	return out
}()

// today gives an airline its present name and code.
func (a *Airline) today() {
	n := renamed[a.ICAO]
	a.IATA, a.Name = cmp.Or(n.IATA, a.IATA), cmp.Or(n.Name, a.Name)
}

var island = regexp.MustCompile(`-\S+ Island$`)

// city is where an airport takes you, in a few words.
func city(a *Airport) string {
	if c := printed[a.IATA]; c != "" && a.IATA != "" {
		return c
	}
	c, _, _ := strings.Cut(a.City, "/") // Beauvais/Tillé, Tampere / Pirkkala
	c, _, _ = strings.Cut(c, ",")       // Foshan, Guangdong Province
	c, _, _ = strings.Cut(c, " (")
	c = island.ReplaceAllString(strings.TrimSpace(c), "") // Bandung-Java Island
	switch a.ISO2 {
	case "PH", "TW", "CN", "VN":
		if c != "Ho Chi Minh City" {
			c = strings.TrimSuffix(c, " City") // Davao City, Kaohsiung City
		}
	}
	return c
}

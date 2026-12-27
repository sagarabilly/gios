package aero

import (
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

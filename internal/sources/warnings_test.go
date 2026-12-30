package sources

import "testing"

// Names exactly as national services sent them on 24 December 2026.
func TestWarnName(t *testing.T) {
	for in, want := range map[string]string{
		"Aviso de vientos de nivel naranja":              "Wind",
		"Aviso de costeros de nivel amarillo":            "Coastal hazards",
		"Aviso de polvo en suspensión de nivel amarillo": "Dust",
		"Aviso de nieblas de nivel amarillo":             "Fog",
		"Aviso de Frente Frío ":                          "Cold front",
		"Aviso de Temperaturas Extremas":                 "Extreme temperatures",
		"Temperaturas máximas elevadas":                  "Heat",
		"Temperaturas maximas elevadas":                  "Heat",
		"Altas Temperaturas Extremas":                    "Extreme heat",
		"SENSACIÓN TÉRMICA ELEVADA":                      "Heat",
		"Tormentas muy fuertes y severas":                "Thunderstorms",
		"lluvia tormenta eléctrica":                      "Rain and thunderstorms",
		"Viento Zonda":                                   "Zonda wind",
		"Viento y oleajes en el Caribe":                  "Wind and high waves",
		"Marea Alta":                                     "High tide",
		"Hujan Lebat dan Petir":                          "Heavy rain and thunderstorms",
		"VENT DE SABLE":                                  "Dust",
		"VENT VIOLENT":                                   "Strong wind",
		"Brume-Seche":                                    "Dust",
		"Pluie/période humide":                           "Rain",
		"أمطار":                                          "Rain",
		"غبار":                                           "Dust",
		"افزایش سرعت وزش باد و افزایش ارتفاع امواج دریا": "Wind and high waves",
		"Freezing rain, icing":                           "Freezing rain and ice",
		"Snow-Icewarning":                                "Snow and ice",
		"Yellow Snow-ice Warning":                        "Snow and ice",
		"Snow and Ice yellow":                            "Snow and ice",
		"Road ice and snow":                              "Icy roads and snow",
		"Rainwarning":                                    "Rain",
		"Yellow Gale":                                    "Gales",
		"gale-force gusts":                               "Gales",
		"storm-force gusts":                              "Storm-force wind",
		"Near gale 14-17 m/s":                            "Strong wind",
		"Sea gale":                                       "Gales at sea",
		"Wind Level 1":                                   "Wind",
		"Strong Wind and Large Waves Advisory":           "Strong wind and high waves",
		"Weather Warning: Snow Storm":                    "Snowstorm",
		"Severe coastalevent warning":                    "Coastal hazards",
		"Severe Thunderstorm warning":                    "Thunderstorms",
		"Flash flood probability watch":                  "Flash floods",
		"Riverine Flood":                                 "Flooding",
		"Flood Warning: South Hayling and South Eastoke": "Flooding",
		"storm surge":                                    "Storm surge",
		"winter storm":                                   "Winter storm",
		"snow squall":                                    "Snow squalls",
		"heavy persistent rain":                          "Heavy rain",
		"Strong rainfall":                                "Heavy rain",
		"Heavy precipitation!":                           "Heavy rain",
		"Meteorological risk of geological disaster":     "Landslides",
		"Haze alert dust/sand":                           "Haze and dust",
		"Dusty plankton":                                 "Dust",
		"Forest fire warning":                            "Fire weather",
		"cold wave":                                      "Cold wave",
		"Low temperature":                                "Cold",
		"Icy Road":                                       "Icy roads",
		"Ice":                                            "Ice",
		"Orange Warning":                                 "Weather warning",
		"Other dangers":                                  "Weather warning",
		"Meteorological Department Curacao":              "Weather warning",
		"Moderate avalanches warning":                    "Avalanches",
		"Large Coastal Surf":                             "High waves",
		"HURRICANE-FORCE GUSTS":                          "Hurricane-force wind", // over Germany, where no hurricane goes
		"Hurricane Warning":                              "Tropical cyclone",
		"violent storm gusts":                            "Storm-force wind",
		"blowing snow":                                   "Blowing snow",
		"DryAir Advisory":                                "Dry air",
		"Sheep Grazier Warning":                          "Danger to livestock",
		"High Water Level":                               "High water",
	} {
		if got := warnName(in); got != want {
			t.Errorf("%q became %q, want %q", in, got, want)
		}
	}
}

func TestTitleCase(t *testing.T) {
	for in, want := range map[string]string{
		"NORTH OSSETIA-ALANIA": "North Ossetia-Alania", "yamalo-nenets": "Yamalo-Nenets", "ROSTOV-ON-DON": "Rostov-on-Don", "GULF OF ALASKA": "Gulf of Alaska", "- north": "- North",
	} {
		if got := titleCase(in); got != want {
			t.Errorf("%q became %q, want %q", in, got, want)
		}
	}
}

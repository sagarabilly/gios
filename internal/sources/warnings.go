package sources

import (
	"regexp"
	"sort"
	"strings"

	"gios/internal/geo"
)

// National services name their warnings in their own language and style:
// "Aviso de vientos de nivel naranja", "Snow-Icewarning", "Yellow Gale". The
// hazards below are the closed list of names shown instead. Order matters:
// "flash flood" must be recognised, and used up, before plain "flood" is tried.
// Matching runs on folded text, so accents and capitals do not matter.
var hazardNames = compileHazards([][2]string{
	{"Hurricane-force wind", `hurricane[- ]force (winds?|gusts?)`},
	{"Tropical cyclone", `tropical (cyclone|storm)|cyclone|ciclon(e| tropical)?|hurricane|huracan|typhoon`},
	{"Tornado", `tornado(es)?`},
	{"Storm surge", `storm surge|marejada ciclonica`},
	{"Avalanches", `avalanch(es?)?|avalancha|lawinen?|valanghe`},
	{"Landslides", `landslides?|mudslides?|deslizamientos?|geological disasters?|remocion en masa|glissements? de terrain`},
	{"Flash floods", `flash floods?|crecidas? subitas?|flash flooding`},
	{"Coastal flooding", `coastal flood(ing)?|lakeshore flood(ing)?`},
	{"Flooding", `riverine floods?|flood(ing|s)?|inundac(ion|iones|ao|oes)|inondations?|crues?|banjir|hochwasser`},
	{"Snow squalls", `snow squalls?`},
	{"Snowstorm", `snow ?storms?|ventisca`},
	{"Blizzard", `blizzards?`},
	{"Winter storm", `winter storms?`},
	{"Freezing rain", `freezing (rain|drizzle)|verglas|glatteis|lluvias? engelantes?`},
	{"Icy roads", `icy (roads?|surfaces?)|road ice|glazed frost`},
	{"Snow and ice", `snow ?(-|and|/|&) ?ice`},
	{"Blowing snow", `(blowing|drifting) snow|snow drifts?`},
	{"Snow", `(light |heavy )?snow(falls?)?|nevadas?|neige|nevasca|\x{0628}\x{0631}\x{0641}|\x{062b}\x{0644}\x{0648}\x{062c}`},
	{"Thunderstorms", `thunder ?storms?|thunder|tormentas? electricas?|tormentas?|trovoadas?|orages?|petir|\x{0631}\x{0639}\x{062f}|\x{0639}\x{0648}\x{0627}\x{0635}\x{0641}`},
	{"Hail", `hail|granizo|grele`},
	{"Heavy rain", `(heavy|strong|extreme|intense) (persistent )?(rain(falls?)?|precipitations?)|persistent rain|lluvias? (muy )?(fuertes|intensas)|chuvas? intensas?|hujan (sangat )?lebat|(fortes|fuertes) (pluies|precipitaciones)`},
	{"Rain", `rain(falls?)?|lluvias?|precipitac(ion|iones|ao)|precipitations?|chuvas?|pluies?|hujan|\x{0628}\x{0627}\x{0631}\x{0627}\x{0646}|(\x{0623}|\x{0627})\x{0645}\x{0637}\x{0627}\x{0631}`},
	{"Dust", `dust(/sand)?|dusty|polvo( en suspension)?|poussieres?|(vents? de )?sable|sand ?storm|brume[- ]seche|calima|\x{063a}\x{0628}\x{0627}\x{0631}`},
	{"Haze", `haze`},
	{"Fog", `(dense |light |dangerous )?fog|nieblas?|visibility|brouillard|nevoeiro|\x{0636}\x{0628}\x{0627}\x{0628}`},
	{"Extreme heat", `extreme heat|altas temperaturas extremas|temperaturas extremas calor|canicule`},
	{"Heat", `heat ?waves?|heat|ondas? de calor|calor|high temperatures?|altas temperaturas|temperaturas ma(x|xi)mas elevadas|sensacion termica elevada|chaleur`},
	{"Extreme temperatures", `extreme temperatures?|temperaturas extremas`},
	{"Cold wave", `cold waves?|ondas? de frio|olas? de frio|cold spell`},
	{"Cold front", `cold fronts?|frentes? frios?`},
	{"Severe cold", `(severe|extreme) cold`},
	{"Cold", `cold|low temperatures?|bajas temperaturas|frio|froid|frosts?|heladas?|geadas?|\x{0633}\x{0631}\x{0645}\x{0627}`},
	{"Ice", `icing|icy|ice|hielo|gelo`},
	{"Zonda wind", `viento zonda`},
	{"Strong wind", `(strong|high) winds?|near gale|vents? violents?|vientos? fuertes?`},
	{"Storm-force wind", `storm[- ]force (winds?|gusts?)|violent storm (winds?|gusts?)`},
	{"Gales at sea", `sea gales?`},
	{"Gales", `gale([- ]force)?( winds?| gusts?)?|gales|vendaval`},
	{"Wind", `winds?( gusts?)?|vientos?|ventos?|vents?|gusts?|\x{0628}\x{0627}\x{062f}|\x{0631}\x{064a}\x{0627}\x{062d}`},
	{"Wind at sea", `small craft`},
	{"High waves", `(high|hazardous|rough) seas?|(large )?(coastal )?surfs?|(large )?waves?( height)?|oleajes?|marejadas?|houle|\x{0627}\x{0645}\x{0648}\x{0627}\x{062c}`},
	{"High tide", `high tides?|marea alta|pleamar`},
	{"High water", `high water( levels?)?`},
	{"Coastal hazards", `coastal ?events?|costeros?`},
	{"Fire weather", `(forest |bush ?|veld ?)?fires?( weather| danger)?|incendios? forestales?|incendios?`},
	{"Dry air", `dry ?air`},
	{"Poor air quality", `air quality|smog|smoke`},
	{"Drought", `droughts?|sequias?|secas?`},
	{"Bad driving weather", `traffic weather`},
	{"Danger to livestock", `sheep graziers?`},
	{"Storm", `storms?|tempestades?|tempetes?`},
})

type hazard struct {
	name string
	word *regexp.Regexp
}

func compileHazards(list [][2]string) []hazard {
	out := make([]hazard, len(list))
	for i, h := range list {
		// The word may be run together with "warning", as Austria does.
		out[i] = hazard{h[0], regexp.MustCompile(`(^|[^\pL])(` + h[1] + `)(?:warnings?)?($|[^\pL])`)}
	}
	return out
}

// warnName turns a service's own wording into one or two hazards in plain
// English. The original headline is kept with the event.
func warnName(s string) string {
	text := geo.Fold(strings.ToValidUTF8(s, "i"))
	type hit struct {
		name string
		at   int
	}
	var hits []hit
	for _, h := range hazardNames {
		first := -1
		for {
			m := h.word.FindStringSubmatchIndex(text)
			if m == nil {
				break
			}
			if first < 0 {
				first = m[4]
			}
			// Use the words up, so that a plainer hazard cannot claim them too.
			text = text[:m[4]] + strings.Repeat(" ", m[5]-m[4]) + text[m[5]:]
		}
		if first >= 0 {
			hits = append(hits, hit{h.name, first})
		}
	}
	if len(hits) == 0 {
		return "Weather warning"
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].at < hits[j].at })
	if len(hits) == 1 || strings.Contains(hits[0].name, " and ") {
		return hits[0].name
	}
	return hits[0].name + " and " + strings.ToLower(hits[1].name)
}

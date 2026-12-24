package model

import "testing"

func TestTidy(t *testing.T) {
	for _, c := range []struct {
		k        Kind
		in, want string
	}{
		{Fire, "Wildfire in Brazil 1031045", "Wildfire in Brazil"},
		{Fire, "Wildfire in South Sudan, Central African Republic 1034616", "Wildfire in South Sudan, Central African Republic"},
		{Fire, "Hutchinson Wildfire, Hutchinson, Texas", "Hutchinson Wildfire, Hutchinson, Texas"},
		{Flood, "Flood Watch, Maine", "Flood Watch, Maine"},
		{Volcano, "Eruption Etna", "Etna volcano eruption"},
		{Volcano, "Kikai Volcano, Japan", "Kikai volcano, Japan"},
		{Storm, "Tropical Cyclone ZITA-26", "Tropical Cyclone Zita"},
		{Storm, "Tropical Cyclone IN-FA-26", "Tropical Cyclone In-fa"},
		{Storm, "Tropical Cyclone 24P", "Tropical Cyclone 24P"},
		{Health, "Nipah virus infection-India", "Nipah virus infection, India"},
		{Health, "Influenza A(H5N1) - United States of America", "Influenza A(H5N1), United States"},
		{Health, "Circulating vaccine-derived poliovirus type 1 – Syrian Arab Republic", "Circulating vaccine-derived poliovirus type 1, Syria"},
		{Health, "Ebola disease caused by Bundibugyo virus, Democratic Republic of the Congo & Uganda", "Ebola disease caused by Bundibugyo virus, Democratic Republic of the Congo & Uganda"},
		{Drought, "Drought in Argentina, Bolivia, Brazil, Paraguay", "Drought in Argentina, Bolivia and 2 more countries"},
		{Drought, "Drought in Kenya, Somalia", "Drought in Kenya, Somalia"},
		{News, "Report - Russia says 12345", "Report - Russia says 12345"},
	} {
		if got := Tidy(c.k, c.in); got != c.want {
			t.Errorf("Tidy(%s, %q) = %q, want %q", c.k, c.in, got, c.want)
		}
		if again := Tidy(c.k, c.want); again != c.want {
			t.Errorf("Tidy is not stable: %q became %q", c.want, again)
		}
	}
}

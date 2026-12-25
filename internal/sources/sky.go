package sources

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"strings"
	"time"

	"gios/internal/egress"
	"gios/internal/geo"
	"gios/internal/model"
)

// ---------------------------------------------------------------- aircraft

// Fleet is a column-oriented snapshot of aircraft, which is a third the size
// of a list of objects.
type Fleet struct {
	T     int64     `json:"t"`
	Call  []string  `json:"call"`
	From  []string  `json:"from"` // country of registration
	Lat   []float64 `json:"lat"`
	Lon   []float64 `json:"lon"`
	Alt   []float64 `json:"alt"` // metres
	Speed []float64 `json:"spd"` // m/s
	Track []float64 `json:"trk"`
	Climb []float64 `json:"vs"` // m/s
	Age   []int64   `json:"age"`
}

// ParseOpenSky reads state vectors, keeping aircraft that are airborne and
// were heard from in the last minute.
func ParseOpenSky(b []byte) (*Fleet, error) {
	var d struct {
		Time   int64
		States [][]any
	}
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	f := &Fleet{T: d.Time}
	str := func(v any) string { s, _ := v.(string); return strings.TrimSpace(s) }
	val := func(v any) float64 { n, _ := v.(float64); return n }
	for _, s := range d.States {
		if len(s) < 14 || s[5] == nil || s[6] == nil {
			continue
		}
		grounded, _ := s[8].(bool)
		age := d.Time - int64(val(s[3]))
		if grounded || age > 60 {
			continue
		}
		alt := val(s[7])
		if s[7] == nil {
			alt = val(s[13])
		}
		f.Call = append(f.Call, str(s[1]))
		f.From = append(f.From, str(s[2]))
		f.Lat = append(f.Lat, round(val(s[6]), 3))
		f.Lon = append(f.Lon, round(val(s[5]), 3))
		f.Alt = append(f.Alt, math.Round(alt))
		f.Speed = append(f.Speed, math.Round(val(s[9])))
		f.Track = append(f.Track, math.Round(val(s[10])))
		f.Climb = append(f.Climb, round(val(s[11]), 1))
		f.Age = append(f.Age, age)
	}
	return f, nil
}

func fetchOpenSky(ctx context.Context, env *Env) (*Result, error) {
	// A worldwide snapshot costs 4 of the 400 anonymous credits per day.
	r, err := env.HTTP.Get(ctx, egress.Req{URL: "https://opensky-network.org/api/states/all", Cost: 4, Fresh: true, Timeout: 40 * time.Second})
	if err != nil {
		return nil, err
	}
	f, err := ParseOpenSky(r.Body)
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(f)
	if err != nil {
		return nil, err
	}
	res := &Result{Count: len(f.Lat), Blobs: map[string]Blob{"flights": {"application/json", b, f.T}}}
	res.Samples = append(res.Samples, model.Sample{Series: "flights", T: f.T, V: float64(len(f.Lat))})
	over := map[string]int{}
	for i := range f.Lat {
		if c := env.Geo.At(f.Lat[i], f.Lon[i]); c != nil {
			over[c.ISO3]++
		}
	}
	for _, iso := range geo.Theatres {
		res.Samples = append(res.Samples, model.Sample{Series: "flights." + iso, T: f.T, V: float64(over[iso])})
	}
	return res, nil
}

// Traffic returns live aircraft within 250 nautical miles of a city.
func Traffic(ctx context.Context, env *Env, c geo.City) ([]byte, error) {
	r, err := env.HTTP.Get(ctx, egress.Req{URL: fmt.Sprintf("https://api.adsb.lol/v2/point/%.3f/%.3f/250", c.Lat, c.Lon), Fresh: true, Timeout: 15 * time.Second})
	if err != nil {
		return nil, err
	}
	var d struct {
		Now float64 `json:"now"`
		AC  []struct {
			Hex    string   `json:"hex"`
			Flight string   `json:"flight"`
			Type   string   `json:"t"`
			Reg    string   `json:"r"`
			Alt    any      `json:"alt_baro"`
			GS     *float64 `json:"gs"`
			Track  *float64 `json:"track"`
			VS     *float64 `json:"baro_rate"`
			Lat    *float64 `json:"lat"`
			Lon    *float64 `json:"lon"`
			Emerg  string   `json:"emergency"`
		} `json:"ac"`
	}
	if err := json.Unmarshal(r.Body, &d); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	type craft struct {
		Hex   string   `json:"hex"`
		Call  string   `json:"call"`
		Type  string   `json:"type"`
		Reg   string   `json:"reg"`
		FL    float64  `json:"fl"` // hundreds of feet
		GS    *float64 `json:"gs"`
		Track *float64 `json:"trk"`
		VS    *float64 `json:"vs"`
		Lat   float64  `json:"lat"`
		Lon   float64  `json:"lon"`
		Emerg bool     `json:"emerg,omitempty"`
	}
	out := struct {
		T  int64   `json:"t"`
		AC []craft `json:"ac"`
	}{T: env.Now().Unix(), AC: []craft{}}
	for _, a := range d.AC {
		alt, airborne := a.Alt.(float64) // the string "ground" when parked
		if a.Lat == nil || a.Lon == nil || !airborne {
			continue
		}
		out.AC = append(out.AC, craft{a.Hex, strings.TrimSpace(a.Flight), a.Type, a.Reg, math.Round(alt / 100), a.GS, a.Track, a.VS, *a.Lat, *a.Lon,
			a.Emerg != "" && a.Emerg != "none"})
	}
	return json.Marshal(out)
}

// ---------------------------------------------------------------- imagery

// fetchClouds turns NOAA's hourly infrared mosaic of every geostationary
// weather satellite into a compact greyscale cloud layer.
func fetchClouds(ctx context.Context, env *Env) (*Result, error) {
	r, err := env.HTTP.Get(ctx, egress.Req{Fresh: true, Timeout: 60 * time.Second, URL: "https://nowcoast.noaa.gov/geoserver/satellite/wms?SERVICE=WMS&REQUEST=GetMap&VERSION=1.1.1&LAYERS=global_longwave_imagery_mosaic&SRS=EPSG:4326&BBOX=-180,-90,180,90&WIDTH=2048&HEIGHT=1024&FORMAT=image/png&TRANSPARENT=TRUE"})
	if err != nil {
		return nil, err
	}
	img, err := png.Decode(bytes.NewReader(r.Body))
	if err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	b := img.Bounds()
	out := image.NewGray(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if c.A < 128 { // outside satellite coverage near the poles
				continue
			}
			out.SetGray(x, y, color.Gray{Y: uint8((int(c.R) + int(c.G) + int(c.B)) / 3)})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, out, &jpeg.Options{Quality: 88}); err != nil {
		return nil, err
	}
	return &Result{Count: 1, Blobs: map[string]Blob{"clouds": {"image/jpeg", buf.Bytes(), env.Now().Unix()}}}, nil
}

// fetchSun gets the latest extreme-ultraviolet portrait of the Sun.
func fetchSun(ctx context.Context, env *Env) (*Result, error) {
	r, err := env.get(ctx, "https://sdo.gsfc.nasa.gov/assets/img/latest/latest_512_0193.jpg")
	if err != nil {
		return nil, err
	}
	if r.NotModified {
		return &Result{Same: true}, nil
	}
	if _, err := jpeg.DecodeConfig(bytes.NewReader(r.Body)); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	return &Result{Count: 1, Blobs: map[string]Blob{"sun": {"image/jpeg", r.Body, env.Now().Unix()}}}, nil
}

// Layers are the NASA GIBS products the globe may request, with the deepest
// zoom each one offers.
var Layers = map[string]Layer{
	"truecolor": {"VIIRS_NOAA20_CorrectedReflectance_TrueColor", "250m", "jpg", 8, "day", 0},
	"relief":    {"BlueMarble_ShadedRelief_Bathymetry", "500m", "jpeg", 7, "", 0},
	"night":     {"VIIRS_Black_Marble", "500m", "png", 7, "", 0},

	// Overlays: measurements in colour, clear where there is nothing.
	"sst":    {"GHRSST_L4_MUR_Sea_Surface_Temperature_Anomalies", "1km", "png", 6, "day", 60},
	"seaice": {"GHRSST_L4_MUR_Sea_Ice_Concentration", "1km", "png", 6, "day", 60},
	"rain":   {"IMERG_Precipitation_Rate_30min", "2km", "png", 5, "half", 8},
	"haze":   {"MODIS_Combined_Value_Added_AOD", "2km", "png", 5, "day", 36},
	"smoke":  {"OMPS_NOAA20_NadirMapper_AerosolIndex_380", "2km", "png", 5, "day", 30},
	"so2":    {"OMPS_NOAA20_SO2_Middle_Troposphere", "2km", "png", 5, "day", 30},
	"snow":   {"VIIRS_NOAA20_NDSI_Snow_Cover", "500m", "png", 7, "day", 30},
	"green":  {"VIIRS_NOAA20_NDVI_8Day", "500m", "png", 7, "day", 48},
	"soil":   {"SMAP_L4_Analyzed_Surface_Soil_Moisture", "2km", "png", 5, "day", 96},
	"land":   {"VIIRS_NOAA20_L3_Land_Surface_Temp_Daily_Day", "1km", "png", 6, "day", 72},
	"flood":  {"VIIRS_Combined_Flood_3-Day", "250m", "png", 8, "day", 30},
	"lights": {"VIIRS_NOAA20_DayNightBand", "1km", "png", 6, "day", 30},
	"people": {"GPW_Population_Density_2020", "1km", "png", 6, "", 0},
}

// Layer is one set of NASA map tiles.
type Layer struct {
	ID, Matrix, Ext string
	Max             int    // deepest zoom level
	Step            string // "" never changes, "day", or "half" an hour
	Lag             int    // hours until a new picture is complete
}

// HalfHour is how half-hourly pictures are named in addresses and files.
const HalfHour = "20060102T1504"

// TileURL builds a GIBS tile address from validated parts.
func TileURL(layer, date string, z, row, col int) (string, bool) {
	l, ok := Layers[layer]
	if !ok || z < 0 || z > l.Max || row < 0 || col < 0 {
		return "", false
	}
	// A tile is 288 degrees wide at level 0 and half as wide at each next one.
	if size := 288 / float64(int(1)<<z); float64(row)*size >= 180 || float64(col)*size >= 360 {
		return "", false
	}
	when := "default"
	if layer == "night" {
		when = "2016-01-01"
	}
	switch l.Step {
	case "day":
		if _, err := time.Parse(time.DateOnly, date); err != nil {
			return "", false
		}
		when = date
	case "half": // 20261225T0030, since a file name cannot hold a colon
		t, err := time.Parse(HalfHour, date)
		if err != nil || t.Minute()%30 != 0 {
			return "", false
		}
		when = t.Format("2006-01-02T15:04:05Z")
	}
	return fmt.Sprintf("https://gibs.earthdata.nasa.gov/wmts/epsg4326/best/%s/default/%s/%s/%d/%d/%d.%s", l.ID, when, l.Matrix, z, row, col, l.Ext), true
}

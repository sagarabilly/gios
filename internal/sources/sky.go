package sources

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"time"

	"gios/internal/egress"
)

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
	return &Result{Count: 1, Blobs: map[string]Blob{"clouds": {Type: "image/jpeg", Data: buf.Bytes(), At: env.Now().Unix()}}}, nil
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
	return &Result{Count: 1, Blobs: map[string]Blob{"sun": {Type: "image/jpeg", Data: r.Body, At: env.Now().Unix()}}}, nil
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

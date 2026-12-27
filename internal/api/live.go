package api

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"time"

	"gios/internal/aero"
	"gios/internal/sources"
)

// This file answers for what moves: aircraft, the boards of airports and the
// charts of prices. Each answer is shared for some seconds or minutes, so an
// open panel never asks a free service more often than it changes.

func (s *Server) live(m *http.ServeMux) {
	// The aircraft around a point. Places are rounded, so a small move of the
	// globe is answered from memory.
	m.HandleFunc("GET /api/planes/{lat}/{lon}", func(w http.ResponseWriter, r *http.Request) {
		lat, err1 := strconv.ParseFloat(r.PathValue("lat"), 64)
		lon, err2 := strconv.ParseFloat(r.PathValue("lon"), 64)
		if err1 != nil || err2 != nil || math.Abs(lat) > 90 || math.Abs(lon) > 180 || lat != math.Round(lat) || lon != math.Round(lon) {
			s.fail(w, http.StatusBadRequest, errors.New("ask for whole degrees"))
			return
		}
		s.lookup(w, r, func(ctx context.Context) (any, time.Duration, error) {
			v, err := sources.Near(ctx, s.Env, lat+0.001, lon+0.001, 250)
			return v, 9 * time.Second, err
		})
	})
	m.HandleFunc("GET /api/plane/{hex}", func(w http.ResponseWriter, r *http.Request) {
		s.lookup(w, r, func(ctx context.Context) (any, time.Duration, error) {
			v, err := sources.FetchPlane(ctx, s.Env, r.PathValue("hex"))
			return v, 5 * time.Second, err
		})
	})
	m.HandleFunc("GET /api/plane/{hex}/path", func(w http.ResponseWriter, r *http.Request) {
		s.lookup(w, r, func(ctx context.Context) (any, time.Duration, error) {
			v, err := sources.FetchPath(ctx, s.Env, r.PathValue("hex"))
			return v, 4 * time.Minute, err
		})
	})
	m.HandleFunc("GET /api/flight/{number}", func(w http.ResponseWriter, r *http.Request) {
		s.lookup(w, r, func(ctx context.Context) (any, time.Duration, error) {
			v, err := sources.FindFlight(ctx, s.Env, r.PathValue("number"))
			return v, 20 * time.Second, err
		})
	})
	m.HandleFunc("GET /api/board/{code}", func(w http.ResponseWriter, r *http.Request) {
		code := r.PathValue("code")
		if !slices.Contains(sources.BoardAirports(), code) {
			s.fail(w, http.StatusNotFound, errors.New("this airport does not publish its board freely"))
			return
		}
		s.lookup(w, r, func(ctx context.Context) (any, time.Duration, error) {
			v, err := sources.FetchBoard(ctx, s.Env, code)
			return v, 4 * time.Minute, err
		})
	})
	m.HandleFunc("GET /api/hubs", s.hubs)
	m.HandleFunc("GET /api/market/{id}/{span}", func(w http.ResponseWriter, r *http.Request) {
		id, span := r.PathValue("id"), r.PathValue("span")
		s.lookup(w, r, func(ctx context.Context) (any, time.Duration, error) {
			v, err := sources.History(ctx, s.Env, id, span)
			return v, map[string]time.Duration{"day": 4 * time.Minute, "week": 20 * time.Minute, "month": time.Hour, "year": 6 * time.Hour}[span], err
		})
	})
	m.HandleFunc("GET /api/course/{code}/{years}", func(w http.ResponseWriter, r *http.Request) {
		years := atoi(r.PathValue("years"), 1)
		if years != 1 && years != 5 && years != 20 {
			s.fail(w, http.StatusBadRequest, errors.New("ask for 1, 5 or 20 years"))
			return
		}
		s.lookup(w, r, func(ctx context.Context) (any, time.Duration, error) {
			v, err := sources.Course(ctx, s.Env, r.PathValue("code"), int(years)*366)
			return v, 6 * time.Hour, err
		})
	})
}

// hubs lists every airport that some known flight serves, busiest first.
func (s *Server) hubs(w http.ResponseWriter, _ *http.Request) {
	t := aero.Get()
	flights := make([]int, len(t.Airports))
	for _, r := range t.Of {
		from := uint32(0)
		if r > 0 {
			from = t.Ends[r-1]
		}
		for _, p := range t.Ports[from:t.Ends[r]] {
			flights[p]++
		}
	}
	order := make([]int, 0, len(flights))
	for i, n := range flights {
		if n > 0 {
			order = append(order, i)
		}
	}
	slices.SortStableFunc(order, func(a, b int) int { return flights[b] - flights[a] })
	out := struct {
		ICAO   []string  `json:"icao"`
		IATA   []string  `json:"iata"`
		Name   []string  `json:"name"`
		City   []string  `json:"city"`
		ISO3   []string  `json:"iso3"`
		Lat    []float64 `json:"lat"`
		Lon    []float64 `json:"lon"`
		N      []int     `json:"n"` // call signs that call there
		Boards []string  `json:"boards"`
	}{Boards: sources.BoardAirports()}
	for _, i := range order {
		a, iso := t.Airports[i], ""
		if c := s.Env.Geo.ByISO2(a.ISO2); c != nil {
			iso = c.ISO3
		}
		out.ICAO, out.IATA, out.Name, out.City, out.ISO3 = append(out.ICAO, a.ICAO), append(out.IATA, a.IATA), append(out.Name, a.Name), append(out.City, a.City), append(out.ISO3, iso)
		out.Lat, out.Lon, out.N = append(out.Lat, math.Round(a.Lat*1e3)/1e3), append(out.Lon, math.Round(a.Lon*1e3)/1e3), append(out.N, flights[i])
	}
	w.Header().Set("ETag", fmt.Sprintf(`"%d"`, t.Built))
	s.json(w, out)
}

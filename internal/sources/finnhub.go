package sources

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"gios/internal/egress"
)

// Finnhub tells the prices of US shares to everybody who signs up for a free
// key, for personal use. It asks not to be polled all the time, so GIOS takes
// a round every two minutes at an easy pace, below its 60 a minute, and a
// single question is enough to see that the exchange is still closed.

// strangers are signs of tokens that are no US share, or somebody else's.
var strangers = map[string]bool{"SPCX": true, "SKHY": true}

// owned tells whether a price comes from the exchange itself, so that a token
// which only follows it must keep out. The lock must be held.
func (b *board) owned(env *Env, id string, now int64) bool {
	return now-b.real[id] < 1800 && env.Key("finnhub") != ""
}

type finnhubQuote struct {
	Now  float64  `json:"c"`
	Day  *float64 `json:"dp"` // percent since the close before
	High float64  `json:"h"`
	Low  float64  `json:"l"`
	At   int64    `json:"t"`
}

// takeFinnhub enters one price. The lock must be held.
func (b *board) takeFinnhub(env *Env, id string, x finnhubQuote) bool {
	now := env.Now().Unix()
	if x.Now <= 0 || x.At <= 0 {
		return false // how Finnhub says that it does not know a sign
	}
	if q := b.q[id]; q != nil && q.Src != "Finnhub" && now-q.At < 86400 && (x.Now > q.Price*1.3 || x.Now < q.Price/1.3) {
		return false // the same letters, but hardly the same company
	}
	b.set(id, func(q *Quote) {
		q.Price, q.Day, q.High, q.Low, q.At, q.Src = x.Now, x.Day, x.High, x.Low, x.At, "Finnhub"
		q.Live, q.Thin, q.Shut = false, false, now-x.At > 1200
	})
	b.real[id] = now
	return true
}

func (b *board) fetchFinnhub(ctx context.Context, env *Env) (*Result, error) {
	key := env.Key("finnhub")
	b.mu.Lock()
	b.open(env)
	b.mu.Unlock()
	n, asked := 0, 0
	var last error
	for _, in := range instruments {
		if in.group != "index" && in.group != "share" || strangers[in.id] {
			continue
		}
		if env.Key("finnhub") != key {
			break // switched off in the middle of a round
		}
		var x finnhubQuote
		r, err := env.HTTP.Get(ctx, egress.Req{URL: "https://finnhub.io/api/v1/quote?symbol=" + url.QueryEscape(in.id), Secret: [2]string{"X-Finnhub-Token", key}, Fresh: true})
		if r != nil && r.Status == http.StatusUnauthorized {
			return nil, errors.New("Finnhub does not accept this key")
		} else if r != nil && r.Status == http.StatusForbidden {
			continue // not in the free plan
		} else if p := (*egress.Pause)(nil); errors.As(err, &p) || ctx.Err() != nil || egress.Unreached(err) {
			return nil, err
		}
		if err == nil {
			err = readJSON(r.Body, &x)
		}
		if asked++; err != nil {
			last = err
			continue
		}
		b.mu.Lock()
		same := asked == 1 && b.still(in.id, x, env.Now().Unix())
		if b.takeFinnhub(env, in.id, x) {
			n++
		}
		b.mu.Unlock()
		if same {
			return &Result{Same: true, Note: "The exchange is closed. These are its last prices."}, nil
		}
	}
	if n == 0 {
		if last == nil {
			last = errors.New("Finnhub gave no price that GIOS follows")
		}
		return nil, last
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.result(env, n, fmt.Sprintf("Prices of the shares themselves. The change is since the close before. %d of %d answered.", n, asked))
}

// still tells that nobody has traded since the last whole round, and confirms
// the prices of that round. The lock must be held.
func (b *board) still(id string, x finnhubQuote, now int64) bool {
	q := b.q[id]
	if q == nil || q.Src != "Finnhub" || q.At != x.At || now-x.At < 1200 || !q.Shut || len(b.real) < 2 {
		return false
	}
	for k := range b.real {
		b.real[k] = now
	}
	return true
}

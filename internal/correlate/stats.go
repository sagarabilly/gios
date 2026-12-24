package correlate

import (
	"cmp"
	"math"
	"slices"
	"sort"
)

// surprise is the probability of seeing n or more events in a window by
// chance alone, given k events seen over the reference exposure.
//
// The background rate is itself uncertain when history is short, so it gets a
// Gamma prior centred on the worldwide average for that area. The predictive
// distribution is then negative binomial, which is wider than a Poisson with
// a plugged-in rate and so slower to call something unusual.
func surprise(n, k int, exposure, window, priorRate float64) (p, expected float64) {
	const shape0 = 0.5
	if window <= 0 || exposure <= 0 {
		return 1, 0
	}
	if priorRate <= 0 {
		priorRate = 0.5 / exposure
	}
	r := shape0 + float64(k)
	rate := shape0/priorRate + exposure
	expected = r / rate * window
	if n <= 0 {
		return 1, expected
	}
	q := rate / (rate + window)
	term := math.Exp(r * math.Log(q))
	cdf := 0.0
	for i := 0; i < n; i++ {
		cdf += term
		term *= (r + float64(i)) / float64(i+1) * (1 - q)
	}
	return math.Max(0, math.Min(1, 1-cdf)), expected
}

// benjaminiHochberg converts p-values to q-values: the expected share of
// false alarms among everything at least this striking.
func benjaminiHochberg(p []float64) []float64 {
	n := len(p)
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	sort.Slice(idx, func(a, b int) bool { return p[idx[a]] < p[idx[b]] })
	q := make([]float64, n)
	low := 1.0
	for i := n - 1; i >= 0; i-- {
		low = math.Min(low, p[idx[i]]*float64(n)/float64(i+1))
		q[idx[i]] = low
	}
	return q
}

// binomialTail is P(X >= k) for X ~ Binomial(n, p).
func binomialTail(k, n int, p float64) float64 {
	if k <= 0 {
		return 1
	}
	term, cdf := math.Pow(1-p, float64(n)), 0.0
	for i := 0; i < k; i++ {
		cdf += term
		term *= float64(n-i) / float64(i+1) * p / (1 - p)
	}
	return math.Max(0, 1-cdf)
}

// window is a closed search interval in unix seconds.
type window struct{ from, to int64 }

// countIn counts sorted times inside a window.
func countIn(times []int64, w window) int {
	lo, _ := slices.BinarySearch(times, w.from)
	hi, _ := slices.BinarySearch(times, w.to+1)
	return max(0, hi-lo)
}

// shiftResult compares what was observed with what sliding the records gives.
type shiftResult struct {
	Anchors  int
	Hits     int     // anchors with at least one B in the window
	Expected float64 // mean hits under the null
	Low      float64 // 2.5th and 97.5th percentile of the null
	High     float64
	P        float64
	Tested   bool // false when there is too little history to judge
}

// shiftTest asks whether events of one type follow another more often than
// chance. Each row of near holds the times of B events inside one anchor's
// footprint, and wins the matching search window.
//
// The null slides the whole B record against the A record around a loop. That
// keeps B's own clustering and geography intact and breaks only its timing
// relative to A, so bursts and hot spots cannot pose as a relationship. With
// enough history the slides are whole days, which also protects against two
// feeds that merely share a daily rhythm.
//
// An event at time t falls in a window [from, to] slid by s exactly when s
// lies in [from-t, to-t]. Marking those ranges once and summing gives the
// count for every possible slide in a single pass.
func shiftTest(near [][]int64, wins []window, t0, t1 int64) shiftResult {
	span := t1 - t0
	res := shiftResult{Anchors: len(wins), P: 1}
	step := int64(86400)
	if span < 60*86400 {
		step = 3 * 3600
	}
	slots := span / step
	span = slots * step // an exact number of slides around the loop
	longest := int64(0)
	for _, w := range wins {
		longest = max(longest, w.to-w.from)
	}
	guard := min(longest, span/4)/step + 1
	if slots-2*guard < 19 {
		return res // too little history to say anything
	}

	delta := make([]int32, slots+1)
	type run struct{ lo, hi int64 }
	var runs []run
	for i, ts := range near {
		runs = runs[:0]
		length := min(wins[i].to-wins[i].from, span-1)
		for _, t := range ts {
			a := (wins[i].from - t) % span
			if a < 0 {
				a += span
			}
			b := a + length
			if b >= span {
				runs = append(runs, run{0, min((b-span)/step, slots-1)})
				b = span - 1
			}
			if lo, hi := (a+step-1)/step, min(b/step, slots-1); lo <= hi {
				runs = append(runs, run{lo, hi})
			}
		}
		// Several B events can satisfy the same slide; count the anchor once.
		slices.SortFunc(runs, func(x, y run) int { return cmp.Compare(x.lo, y.lo) })
		end := int64(-1)
		for _, r := range runs {
			if lo := max(r.lo, end+1); lo <= r.hi {
				delta[lo]++
				delta[r.hi+1]--
				end = r.hi
			}
		}
	}

	null := make([]float64, 0, slots)
	level := 0
	for j := range slots {
		level += int(delta[j])
		if j == 0 {
			res.Hits = level
		}
		// Slides close to the true alignment would share a real effect, so
		// they are left out of the null.
		if j >= guard && j < slots-guard {
			null = append(null, float64(level))
		}
	}
	mean, variance, free := spread(null)
	res.Expected = mean
	if free < 12 {
		return res // the slides repeat each other too much to learn from
	}
	res.P = tail(float64(res.Hits), mean, variance, free)
	res.Tested = true
	sort.Float64s(null)
	res.Low = null[int(0.025*float64(len(null)))]
	res.High = null[min(len(null)-1, int(0.975*float64(len(null))))]
	return res
}

// spread summarises the null counts. Neighbouring slides resemble each other,
// so free is how many truly independent slides the series is worth, from its
// integrated autocorrelation time.
func spread(x []float64) (mean, variance, free float64) {
	n := float64(len(x))
	for _, v := range x {
		mean += v / n
	}
	for _, v := range x {
		variance += (v - mean) * (v - mean) / (n - 1)
	}
	if variance == 0 {
		return mean, 0, n
	}
	tau := 1.0
	for k := 1; k < len(x)/4; k++ {
		c := 0.0
		for i := k; i < len(x); i++ {
			c += (x[i] - mean) * (x[i-k] - mean)
		}
		rho := c / (n - 1) / variance
		if rho < 0.05 {
			break
		}
		tau += 2 * rho
	}
	return mean, variance, n / tau
}

// tail is the chance of a count at least this high given the null's mean and
// variance, which are themselves estimates from free independent slides. It
// takes the more cautious of two answers: a negative binomial, right when
// counts are small and lopsided, and Student's t, right when they are large.
func tail(hits, mean, variance, free float64) float64 {
	df := free - 1
	v := variance * (1 + 1/free) * df / (df - 2)

	nb := 1.0
	if hits > 0 {
		term, ratio := 0.0, func(i float64) float64 { return mean / (i + 1) } // Poisson
		if over := v - mean; over > 1e-6*mean && mean > 0 {
			r := mean * mean / over
			q := r / (r + mean)
			term = r * math.Log(q)
			ratio = func(i float64) float64 { return (r + i) / (i + 1) * (1 - q) }
		} else {
			term = -mean
		}
		p, cdf := math.Exp(term), 0.0
		for i := 0.0; i < hits; i++ {
			cdf += p
			p *= ratio(i)
		}
		nb = math.Max(0, 1-cdf)
	}
	if variance == 0 {
		return nb
	}
	t := (hits - 0.5 - mean) / math.Sqrt(variance*(1+1/free))
	// Wallace's transform of t to a normal deviate, good to two decimals.
	z := math.Sqrt(df*math.Log1p(t*t/df)) * (8*df + 1) / (8*df + 3)
	if t < 0 {
		z = -z
	}
	return math.Min(1, math.Max(nb, 0.5*math.Erfc(z/math.Sqrt2)))
}

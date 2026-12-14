package forum

import (
	"cmp"
	"errors"
	"slices"
	"time"

	"forumapp/internal/assert"
)

var errTopCapacity = errors.New("too many posts to rank in one request")

type TopPeriod string

func (p TopPeriod) Days() int {
	return map[TopPeriod]int{"week": 7, "month": 30, "year": 365}[p]
}

func rankPosts(a, b PostSummary) int {
	return cmp.Or(cmp.Compare(b.Score(), a.Score()), b.CreatedAt.Compare(a.CreatedAt),
		cmp.Compare(b.ID, a.ID))
}

// Scan in publication order, retaining only the best 20 between batches. An older
// high-scoring post must not disappear behind a page of newer posts.
func (s Systems) Top(period TopPeriod, viewer UserID) ([]PostSummary, error) {
	days := period.Days()
	if days == 0 {
		return nil, ErrInvalidInput
	}
	const limit = 20
	const maxBatches = 100
	now := s.clock().UTC()
	span := time.Duration(days) * 24 * time.Hour
	window := PostWindow{Since: now.Add(-span), Until: now}
	query := PostQuery{Limit: maxPosts, Window: &window}
	best := make([]PostSummary, 0, maxPosts+limit)
	for batch := 0; batch <= maxBatches; batch++ {
		if batch == maxBatches {
			query.Limit = 1 // Probe for overflow rather than returning a partial ranking.
		}
		posts, err := s.ListSummaries(query, viewer)
		if err != nil {
			return nil, err
		}
		for _, p := range posts {
			at := p.CreatedAt.UnixMilli()
			if !assert.Check(s.ctx, at >= window.Since.UnixMilli(), "post above lower bound") ||
				!assert.Check(s.ctx, at <= window.Until.UnixMilli(), "post below upper bound") ||
				!assert.Check(s.ctx, window.BeforeID == "" || at < window.Until.UnixMilli() ||
					p.ID < window.BeforeID, "ranking cursor advances") {
				return nil, assert.ErrInvariant
			}
			// CouchDB indexes milliseconds. Use the full timestamp at both edges.
			if !p.CreatedAt.Before(window.Since) && !p.CreatedAt.After(now) {
				best = append(best, p)
			}
		}
		slices.SortFunc(best, rankPosts)
		best = best[:min(len(best), limit)]
		if len(posts) < query.Limit {
			if !s.checkRanking(best, now, span) {
				return nil, assert.ErrInvariant
			}
			return best, nil
		}
		last := posts[len(posts)-1]
		window.Until, window.BeforeID = last.CreatedAt, last.ID
	}
	return nil, errTopCapacity
}

func (s Systems) checkRanking(posts []PostSummary, now time.Time, span time.Duration) bool {
	for i, p := range posts {
		age := now.Sub(p.CreatedAt)
		if !assert.Check(s.ctx, age >= 0 && age <= span, "ranked post in selected period") ||
			!assert.Check(s.ctx, i == 0 || posts[i-1].Score() >= p.Score(), "score descending") ||
			!assert.Check(s.ctx, i == 0 || posts[i-1].Score() != p.Score() ||
				!posts[i-1].CreatedAt.Before(p.CreatedAt), "newer post wins score tie") {
			return false
		}
	}
	return true
}

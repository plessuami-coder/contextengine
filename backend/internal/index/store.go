package index

import (
	"math"
	"sort"
	"sync"
	"time"
)

type Article struct {
	ID         string    `json:"id"`
	Title      string    `json:"title"`
	Body       string    `json:"body"`
	Embedding  []float32 `json:"-"`
	IngestedAt time.Time `json:"ingested_at"`
}

type Neighbour struct {
	ID         string  `json:"id"`
	Title      string  `json:"title"`
	Snippet    string  `json:"snippet"`
	Similarity float64 `json:"similarity"`
}

type Store struct {
	mu       sync.RWMutex
	articles map[string]*Article
}

func New() *Store {
	return &Store{articles: map[string]*Article{}}
}

func (s *Store) Put(a *Article) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if a.IngestedAt.IsZero() {
		a.IngestedAt = time.Now()
	}
	s.articles[a.ID] = a
}

func (s *Store) Get(id string) (*Article, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.articles[id]
	return a, ok
}

func (s *Store) Len() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.articles)
}

func (s *Store) All() []*Article {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Article, 0, len(s.articles))
	for _, a := range s.articles {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].IngestedAt.After(out[j].IngestedAt) })
	return out
}

func cosine(a, b []float32) float64 {
	if len(a) == 0 || len(b) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

func (s *Store) TopK(query []float32, k int, excludeID string) []Neighbour {
	s.mu.RLock()
	defer s.mu.RUnlock()
	scored := make([]Neighbour, 0, len(s.articles))
	for id, a := range s.articles {
		if id == excludeID || a.Embedding == nil {
			continue
		}
		sim := cosine(query, a.Embedding)
		snippet := a.Body
		if len(snippet) > 320 {
			snippet = snippet[:320] + "..."
		}
		scored = append(scored, Neighbour{
			ID: id, Title: a.Title, Snippet: snippet, Similarity: sim,
		})
	}
	sort.Slice(scored, func(i, j int) bool { return scored[i].Similarity > scored[j].Similarity })
	if k > len(scored) {
		k = len(scored)
	}
	return scored[:k]
}

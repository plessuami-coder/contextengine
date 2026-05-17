package usage

import (
	"sync"
	"time"
)

type Entry struct {
	Timestamp   time.Time `json:"ts"`
	Tokens      int       `json:"tokens"`
	Stage       string    `json:"stage"`
	JobID       string    `json:"job_id,omitempty"`
	DailyTotal  int       `json:"daily_total"`
}

type DayStat struct {
	Date     string `json:"date"`
	Tokens   int    `json:"tokens"`
	Calls    int    `json:"calls"`
	Audits   int    `json:"audits"`
}

type Tracker struct {
	mu        sync.RWMutex
	startedAt time.Time
	byDate    map[string]*DayStat
	byStage   map[string]map[string]int // date -> stage -> tokens
	history   []Entry
	budget    int
}

func New(budget int) *Tracker {
	return &Tracker{
		startedAt: time.Now(),
		byDate:    map[string]*DayStat{},
		byStage:   map[string]map[string]int{},
		history:   []Entry{},
		budget:    budget,
	}
}

func today() string { return time.Now().Format("2006-01-02") }

func (t *Tracker) Record(tokens int, stage, jobID string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	d := today()
	if _, ok := t.byDate[d]; !ok {
		t.byDate[d] = &DayStat{Date: d}
	}
	if _, ok := t.byStage[d]; !ok {
		t.byStage[d] = map[string]int{}
	}
	t.byDate[d].Tokens += tokens
	t.byDate[d].Calls++
	t.byStage[d][stage] += tokens

	entry := Entry{
		Timestamp:  time.Now(),
		Tokens:     tokens,
		Stage:      stage,
		JobID:      jobID,
		DailyTotal: t.byDate[d].Tokens,
	}
	t.history = append(t.history, entry)
	if len(t.history) > 5000 {
		t.history = t.history[len(t.history)-5000:]
	}
}

func (t *Tracker) RecordAudit() {
	t.mu.Lock()
	defer t.mu.Unlock()
	d := today()
	if _, ok := t.byDate[d]; !ok {
		t.byDate[d] = &DayStat{Date: d}
	}
	t.byDate[d].Audits++
}

type Snapshot struct {
	Date              string         `json:"date"`
	TokensToday       int            `json:"tokens_today"`
	CallsToday        int            `json:"calls_today"`
	AuditsToday       int            `json:"audits_today"`
	StageBreakdown    map[string]int `json:"stage_breakdown"`
	UptimeSeconds     int            `json:"uptime_seconds"`
	BudgetUsedPercent float64        `json:"budget_used_percent"`
}

func (t *Tracker) Snapshot() Snapshot {
	t.mu.RLock()
	defer t.mu.RUnlock()
	d := today()
	day := t.byDate[d]
	if day == nil {
		day = &DayStat{Date: d}
	}
	stages := map[string]int{}
	for k, v := range t.byStage[d] {
		stages[k] = v
	}
	pct := 0.0
	if t.budget > 0 {
		pct = float64(day.Tokens) / float64(t.budget) * 100
	}
	return Snapshot{
		Date:              day.Date,
		TokensToday:       day.Tokens,
		CallsToday:        day.Calls,
		AuditsToday:       day.Audits,
		StageBreakdown:    stages,
		UptimeSeconds:     int(time.Since(t.startedAt).Seconds()),
		BudgetUsedPercent: pct,
	}
}

type TimelinePoint struct {
	Date   string `json:"date"`
	Tokens int    `json:"tokens"`
	Calls  int    `json:"calls"`
	Audits int    `json:"audits"`
}

func (t *Tracker) Timeline(days int) []TimelinePoint {
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := make([]TimelinePoint, 0, days)
	now := time.Now()
	for i := days - 1; i >= 0; i-- {
		d := now.AddDate(0, 0, -i).Format("2006-01-02")
		if day := t.byDate[d]; day != nil {
			out = append(out, TimelinePoint{Date: d, Tokens: day.Tokens, Calls: day.Calls, Audits: day.Audits})
		} else {
			out = append(out, TimelinePoint{Date: d})
		}
	}
	return out
}

func (t *Tracker) Recent(limit int) []Entry {
	t.mu.RLock()
	defer t.mu.RUnlock()
	if limit > len(t.history) {
		limit = len(t.history)
	}
	return append([]Entry{}, t.history[len(t.history)-limit:]...)
}

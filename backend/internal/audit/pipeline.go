package audit

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"

	"contextengine/internal/index"
	"contextengine/internal/mimo"
	"contextengine/internal/usage"
)

type Pipeline struct {
	client  *mimo.Client
	store   *index.Store
	tracker *usage.Tracker
	topK    int
}

func New(client *mimo.Client, store *index.Store, tracker *usage.Tracker, topK int) *Pipeline {
	return &Pipeline{client: client, store: store, tracker: tracker, topK: topK}
}

type StageOutcome struct {
	Stage    string `json:"stage"`
	Output   string `json:"output"`
	Tokens   int    `json:"tokens"`
	ElapsedMs int64  `json:"elapsed_ms"`
	Err      string `json:"err,omitempty"`
}

type AuditResult struct {
	JobID       string            `json:"job_id"`
	ArticleID   string            `json:"article_id"`
	Title       string            `json:"title"`
	Neighbours  []index.Neighbour `json:"neighbours"`
	Stages      []StageOutcome    `json:"stages"`
	TotalTokens int               `json:"total_tokens"`
	ElapsedMs   int64             `json:"elapsed_ms"`
	HealthScore int               `json:"health_score"`
}

func newJobID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (p *Pipeline) Ingest(ctx context.Context, id, title, body string) error {
	emb := p.client.Embed(ctx, []string{truncate(body, 6000)})
	if emb.TotalTokens > 0 {
		p.tracker.Record(emb.TotalTokens, "embed", "")
	}
	a := &index.Article{ID: id, Title: title, Body: body}
	if len(emb.Vectors) > 0 {
		a.Embedding = emb.Vectors[0]
	}
	p.store.Put(a)
	return nil
}

func (p *Pipeline) Audit(ctx context.Context, id, title, body string) AuditResult {
	jobID := newJobID()
	t0 := time.Now()

	if _, ok := p.store.Get(id); !ok {
		_ = p.Ingest(ctx, id, title, body)
	}
	art, _ := p.store.Get(id)

	neighbours := []index.Neighbour{}
	if art != nil && len(art.Embedding) > 0 {
		neighbours = p.store.TopK(art.Embedding, p.topK, id)
	}

	neighboursText := strings.Builder{}
	for _, n := range neighbours {
		fmt.Fprintf(&neighboursText, "[%s · sim=%.3f]\n%s\n\n", n.Title, n.Similarity, n.Snippet)
	}

	// Stage 1: classify
	classify := p.runStage(ctx, mimo.StageClassify, fmt.Sprintf("Title: %s\n\n%s", title, truncate(body, 5000)), jobID)

	// Stages 2 & 3: parallel
	var wg sync.WaitGroup
	wg.Add(2)
	var contradict, gap StageOutcome
	go func() {
		defer wg.Done()
		contradict = p.runStage(ctx, mimo.StageContradict,
			fmt.Sprintf("FOCUS ARTICLE\n%s\n\nNEIGHBOURS\n%s", truncate(body, 4000), truncate(neighboursText.String(), 4000)),
			jobID)
	}()
	go func() {
		defer wg.Done()
		gap = p.runStage(ctx, mimo.StageGapFinder,
			fmt.Sprintf("FOCUS ARTICLE\n%s\n\nNEIGHBOURS\n%s", truncate(body, 4000), truncate(neighboursText.String(), 4000)),
			jobID)
	}()
	wg.Wait()

	// Stage 4: synthesis
	report := p.runStage(ctx, mimo.StageHealthReport,
		fmt.Sprintf("PRIOR FINDINGS\n--- classify ---\n%s\n\n--- contradict ---\n%s\n\n--- gap-finder ---\n%s",
			truncate(classify.Output, 3000), truncate(contradict.Output, 3000), truncate(gap.Output, 3000)),
		jobID)

	p.tracker.RecordAudit()

	stages := []StageOutcome{classify, contradict, gap, report}
	total := 0
	for _, s := range stages {
		total += s.Tokens
	}

	return AuditResult{
		JobID:       jobID,
		ArticleID:   id,
		Title:       title,
		Neighbours:  neighbours,
		Stages:      stages,
		TotalTokens: total,
		ElapsedMs:   time.Since(t0).Milliseconds(),
		HealthScore: extractHealthScore(report.Output),
	}
}

func (p *Pipeline) runStage(ctx context.Context, stage, prompt, jobID string) StageOutcome {
	r := p.client.Chat(ctx, stage, prompt, 0.2, 3072)
	if r.TotalTokens > 0 {
		p.tracker.Record(r.TotalTokens, stage, jobID)
	}
	return StageOutcome{
		Stage:     stage,
		Output:    r.Content,
		Tokens:    r.TotalTokens,
		ElapsedMs: r.ElapsedMs,
		Err:       r.Err,
	}
}

func (p *Pipeline) Ask(ctx context.Context, question string, topK int) (string, []index.Neighbour, int, error) {
	emb := p.client.Embed(ctx, []string{question})
	if emb.TotalTokens > 0 {
		p.tracker.Record(emb.TotalTokens, "ask-embed", "")
	}
	if emb.Err != "" {
		return "", nil, 0, fmt.Errorf("embed: %s", emb.Err)
	}
	if topK == 0 {
		topK = 5
	}
	var query []float32
	if len(emb.Vectors) > 0 {
		query = emb.Vectors[0]
	}
	neighbours := p.store.TopK(query, topK, "")

	context := strings.Builder{}
	for _, n := range neighbours {
		fmt.Fprintf(&context, "[%s]\n%s\n\n", n.Title, n.Snippet)
	}
	r := p.client.Chat(ctx, mimo.StageAsk,
		fmt.Sprintf("CONTEXT\n%s\n\nQUESTION: %s", truncate(context.String(), 6000), question),
		0.3, 1500)
	if r.TotalTokens > 0 {
		p.tracker.Record(r.TotalTokens, "ask", "")
	}
	if r.Err != "" {
		return "", neighbours, r.TotalTokens, fmt.Errorf(r.Err)
	}
	return r.Content, neighbours, r.TotalTokens, nil
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

func extractHealthScore(report string) int {
	// naive scan for digits 0-100 near "score"
	lower := strings.ToLower(report)
	idx := strings.Index(lower, "score")
	if idx < 0 {
		return 75
	}
	tail := lower[idx:]
	score := 0
	parsing := false
	for _, ch := range tail {
		if ch >= '0' && ch <= '9' {
			score = score*10 + int(ch-'0')
			parsing = true
			if score > 100 {
				score /= 10
				break
			}
		} else if parsing {
			break
		}
	}
	if score == 0 {
		return 75
	}
	return score
}

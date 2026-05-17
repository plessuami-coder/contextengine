package mimo

import (
	"context"
	"errors"
	"time"

	openai "github.com/sashabaranov/go-openai"

	"contextengine/internal/config"
)

type Client struct {
	cfg    *config.Config
	api    *openai.Client
	embed  *openai.Client
}

type ChatResult struct {
	Content      string
	PromptTokens int
	OutputTokens int
	TotalTokens  int
	ElapsedMs    int64
	Err          string
}

type EmbedResult struct {
	Vectors     [][]float32
	TotalTokens int
	ElapsedMs   int64
	Err         string
}

func New(cfg *config.Config) *Client {
	apiCfg := openai.DefaultConfig(cfg.MimoAPIKey)
	apiCfg.BaseURL = cfg.MimoBaseURL
	cli := openai.NewClientWithConfig(apiCfg)
	return &Client{cfg: cfg, api: cli, embed: cli}
}

const (
	StageClassify     = "classify"
	StageContradict   = "contradict"
	StageGapFinder    = "gap-finder"
	StageHealthReport = "health-report"
	StageAsk          = "ask"
)

var stagePrompts = map[string]string{
	StageClassify: `You are a knowledge base taxonomist. Examine the article and produce:
1. Primary topic + 1-3 subtopics
2. Article type (tutorial, reference, runbook, policy, marketing)
3. Freshness signals (timestamps, version refs, deprecated tech)
4. Target audience (engineer, PM, customer, internal)
Return concise prose with explicit bullet points.`,
	StageContradict: `You are a documentation conflict analyst. Compare the focus article against the provided neighbour articles. Identify:
- Factual contradictions (cite quoted spans)
- Version skew (older vs newer guidance disagreement)
- Deprecated patterns still being referenced
- Inconsistent terminology
Be specific. Skip findings you cannot ground in the text.`,
	StageGapFinder: `You are a knowledge gap analyst. Given the focus article and its neighbourhood:
- List missing related topics that should plausibly exist
- Flag broken or implicit cross-references
- Identify orphan articles with no inbound links
- Note coverage holes in the topic taxonomy
Provide actionable suggestions.`,
	StageHealthReport: `You are a senior technical writer producing a knowledge base health report. Synthesize the prior agents' findings into:
1. Executive summary (2-3 sentences)
2. Priority-ranked remediation list (Critical / High / Medium / Low)
3. Per-article action items
4. Overall health score 0-100`,
	StageAsk: `You are a knowledge base assistant. Answer the user's question using the provided context articles. Cite article titles when referencing. If the context is insufficient, say so explicitly.`,
}

func (c *Client) Chat(ctx context.Context, stage, userText string, temperature float32, maxTokens int) ChatResult {
	system, ok := stagePrompts[stage]
	if !ok {
		system = "You are a helpful knowledge base assistant."
	}
	if maxTokens == 0 {
		maxTokens = 2048
	}
	t0 := time.Now()
	if c.cfg.MimoAPIKey == "" {
		return ChatResult{Err: "MIMO_API_KEY not set", ElapsedMs: time.Since(t0).Milliseconds()}
	}
	resp, err := c.api.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model:       c.cfg.MimoModel,
		Temperature: temperature,
		MaxTokens:   maxTokens,
		Messages: []openai.ChatCompletionMessage{
			{Role: openai.ChatMessageRoleSystem, Content: system},
			{Role: openai.ChatMessageRoleUser, Content: userText},
		},
	})
	if err != nil {
		return ChatResult{Err: err.Error(), ElapsedMs: time.Since(t0).Milliseconds()}
	}
	if len(resp.Choices) == 0 {
		return ChatResult{Err: "empty response", ElapsedMs: time.Since(t0).Milliseconds()}
	}
	return ChatResult{
		Content:      resp.Choices[0].Message.Content,
		PromptTokens: resp.Usage.PromptTokens,
		OutputTokens: resp.Usage.CompletionTokens,
		TotalTokens:  resp.Usage.TotalTokens,
		ElapsedMs:    time.Since(t0).Milliseconds(),
	}
}

func (c *Client) Embed(ctx context.Context, texts []string) EmbedResult {
	t0 := time.Now()
	if len(texts) == 0 {
		return EmbedResult{Err: "no texts", ElapsedMs: time.Since(t0).Milliseconds()}
	}
	if c.cfg.MimoAPIKey == "" {
		return EmbedResult{Err: "MIMO_API_KEY not set", ElapsedMs: time.Since(t0).Milliseconds()}
	}
	resp, err := c.embed.CreateEmbeddings(ctx, openai.EmbeddingRequest{
		Input: texts,
		Model: openai.EmbeddingModel(c.cfg.MimoEmbedModel),
	})
	if err != nil {
		return EmbedResult{Err: err.Error(), ElapsedMs: time.Since(t0).Milliseconds()}
	}
	vectors := make([][]float32, len(resp.Data))
	for i, d := range resp.Data {
		vectors[i] = d.Embedding
	}
	return EmbedResult{
		Vectors:     vectors,
		TotalTokens: resp.Usage.TotalTokens,
		ElapsedMs:   time.Since(t0).Milliseconds(),
	}
}

var ErrNoKey = errors.New("MIMO_API_KEY not set")

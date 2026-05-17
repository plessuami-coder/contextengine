package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"contextengine/internal/audit"
	"contextengine/internal/index"
	"contextengine/internal/usage"
)

type Handler struct {
	pipeline *audit.Pipeline
	store    *index.Store
	tracker  *usage.Tracker
}

func New(p *audit.Pipeline, s *index.Store, t *usage.Tracker) *Handler {
	return &Handler{pipeline: p, store: s, tracker: t}
}

func (h *Handler) RegisterHTML(r *gin.Engine) {
	r.GET("/", h.PageLibrary)
	r.GET("/library", h.PageLibrary)
	r.GET("/audit", h.PageAudit)
	r.GET("/ask", h.PageAsk)
	r.GET("/usage", h.PageUsage)
}

func (h *Handler) RegisterAPI(rg *gin.RouterGroup) {
	rg.POST("/articles", h.IngestArticle)
	rg.POST("/articles/audit", h.AuditArticle)
	rg.POST("/articles/diff-audit", h.DiffAudit)
	rg.POST("/ask", h.AskQuestion)
	rg.GET("/usage", h.UsageSnapshot)
	rg.GET("/usage/timeline", h.UsageTimeline)
	rg.GET("/usage/recent", h.UsageRecent)
	rg.GET("/health", h.Health)
}

// JSON API handlers
func (h *Handler) IngestArticle(c *gin.Context) {
	var req struct {
		ID    string `json:"id" binding:"required"`
		Title string `json:"title" binding:"required"`
		Body  string `json:"body" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := h.pipeline.Ingest(c.Request.Context(), req.ID, req.Title, req.Body); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ingested": true, "id": req.ID, "indexed": h.store.Len()})
}

func (h *Handler) AuditArticle(c *gin.Context) {
	var req struct {
		ID    string `json:"id" binding:"required"`
		Title string `json:"title" binding:"required"`
		Body  string `json:"body" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	result := h.pipeline.Audit(c.Request.Context(), req.ID, req.Title, req.Body)
	c.JSON(http.StatusOK, result)
}

func (h *Handler) DiffAudit(c *gin.Context) {
	var req struct {
		ArticleIDs []string `json:"article_ids" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	results := make([]audit.AuditResult, 0, len(req.ArticleIDs))
	for _, id := range req.ArticleIDs {
		art, ok := h.store.Get(id)
		if !ok {
			continue
		}
		results = append(results, h.pipeline.Audit(c.Request.Context(), art.ID, art.Title, art.Body))
	}
	c.JSON(http.StatusOK, gin.H{"audited": len(results), "results": results})
}

func (h *Handler) AskQuestion(c *gin.Context) {
	var req struct {
		Question string `json:"question" binding:"required"`
		TopK     int    `json:"top_k"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.TopK == 0 {
		req.TopK = 5
	}
	answer, sources, tokens, err := h.pipeline.Ask(c.Request.Context(), req.Question, req.TopK)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"answer": answer, "sources": sources, "tokens": tokens})
}

func (h *Handler) UsageSnapshot(c *gin.Context) {
	c.JSON(http.StatusOK, h.tracker.Snapshot())
}

func (h *Handler) UsageTimeline(c *gin.Context) {
	days := 7
	if d, err := strconv.Atoi(c.Query("days")); err == nil && d > 0 && d <= 30 {
		days = d
	}
	c.JSON(http.StatusOK, gin.H{"timeline": h.tracker.Timeline(days)})
}

func (h *Handler) UsageRecent(c *gin.Context) {
	limit := 50
	if l, err := strconv.Atoi(c.Query("limit")); err == nil && l > 0 {
		limit = l
	}
	c.JSON(http.StatusOK, gin.H{"entries": h.tracker.Recent(limit)})
}

func (h *Handler) Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":  "healthy",
		"indexed": h.store.Len(),
		"uptime":  h.tracker.Snapshot().UptimeSeconds,
	})
}

// ==================== HTML page handlers (HTMX) ====================

func (h *Handler) PageLibrary(c *gin.Context) {
	articles := h.Store().All()
	snap := h.tracker.Snapshot()
	c.HTML(http.StatusOK, "layout.html", gin.H{
		"Page":     "library",
		"Articles": articles,
		"Usage":    snap,
		"Indexed":  h.store.Len(),
	})
}

func (h *Handler) PageAudit(c *gin.Context) {
	articles := h.Store().All()
	snap := h.tracker.Snapshot()
	c.HTML(http.StatusOK, "layout.html", gin.H{
		"Page":     "audit",
		"Articles": articles,
		"Usage":    snap,
		"Indexed":  h.store.Len(),
	})
}

func (h *Handler) PageAsk(c *gin.Context) {
	snap := h.tracker.Snapshot()
	c.HTML(http.StatusOK, "layout.html", gin.H{
		"Page":  "ask",
		"Usage": snap,
		"Indexed": h.store.Len(),
	})
}

func (h *Handler) PageUsage(c *gin.Context) {
	snap := h.tracker.Snapshot()
	tl := h.tracker.Timeline(7)
	recent := h.tracker.Recent(30)
	c.HTML(http.StatusOK, "layout.html", gin.H{
		"Page":     "usage",
		"Usage":    snap,
		"Timeline": tl,
		"Recent":   recent,
		"Indexed":  h.store.Len(),
	})
}

func (h *Handler) Store() *index.Store { return h.store }

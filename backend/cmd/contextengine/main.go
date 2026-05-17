package main

import (
	"fmt"
	"log"
	"os"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"

	"contextengine/internal/audit"
	"contextengine/internal/config"
	"contextengine/internal/handler"
	"contextengine/internal/index"
	"contextengine/internal/mimo"
	"contextengine/internal/usage"
)

func main() {
	cfg := config.Load()

	if cfg.GinMode == "release" {
		gin.SetMode(gin.ReleaseMode)
	}

	// Core dependencies
	store := index.New()
	tracker := usage.New(cfg.DailyTokenBudget)
	client := mimo.New(cfg)
	pipeline := audit.New(client, store, tracker, cfg.TopKNeighbours)
	h := handler.New(pipeline, store, tracker)

	// Gin server
	r := gin.Default()
	r.Use(cors.Default())

	// Load HTML templates with custom FuncMap
	r.SetFuncMap(map[string]interface{}{
		"mul": func(a, b int) int { return a * b },
		"pct": func(a, b int) int {
			if b == 0 { return 0 }
			return a * 100 / b
		},
	})
	r.LoadHTMLGlob("templates/*")

	// Register routes
	h.RegisterHTML(r)
	h.RegisterAPI(r.Group("/api"))

	// Root JSON (only for API clients)
	r.GET("/info", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"service":     "ContextEngine",
			"version":     "1.0.0",
			"runtime":     "Go + Gin",
			"model":       cfg.MimoModel,
			"embed_model": cfg.MimoEmbedModel,
			"endpoints": gin.H{
				"html": []string{"/library", "/audit", "/ask", "/usage"},
				"api": []string{
					"POST /api/articles", "POST /api/articles/audit",
					"POST /api/articles/diff-audit", "POST /api/ask",
					"GET /api/usage", "GET /api/usage/timeline",
				},
			},
		})
	})

	addr := fmt.Sprintf("127.0.0.1:%s", cfg.Port)
	log.Printf("🌳 ContextEngine listening on http://%s", addr)
	log.Printf("   model: %s  embed: %s", cfg.MimoModel, cfg.MimoEmbedModel)
	log.Printf("   daily budget: %d tokens", cfg.DailyTokenBudget)
	if err := r.Run(addr); err != nil {
		fmt.Fprintf(os.Stderr, "server error: %v\n", err)
		os.Exit(1)
	}
}

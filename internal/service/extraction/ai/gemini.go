package ai

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/jurgisjaska/binbogami/internal"
	"google.golang.org/genai"
	"google.golang.org/genai/interactions/models/interactions"
)

const ModelGemini35FlashLite interactions.Model = "gemini-3.5-flash-lite"

type (
	Gemini struct {
		model    interactions.Model
		client   *genai.Client
		auditlog *slog.Logger
	}
)

// Extract extracts text from raw receipt image or PDF bytes using Google Gemini.
func (g *Gemini) Extract(ctx context.Context, data []byte, mimeType string) (string, error) {
	if len(data) == 0 {
		return "", errors.New("receipt data is empty")
	}

	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}

	g.auditlog.Info("extracting text from receipt", "engine", "gemini", "mime_type", mimeType, "bytes", len(data))

	contents := []*genai.Content{
		genai.NewContentFromParts([]*genai.Part{
			genai.NewPartFromBytes(data, mimeType),
			genai.NewPartFromText("Extract all text from this receipt image accurately. Return only the extracted text without commentary."),
		}, genai.RoleUser),
	}

	resp, err := g.client.Models.GenerateContent(ctx, string(g.model), contents, nil)
	if err != nil {
		return "", err
	}

	if resp.UsageMetadata != nil {
		g.auditlog.Info("text extracted from receipt",
			"engine", "gemini",
			"mime_type", mimeType,
			"prompt_tokens", resp.UsageMetadata.PromptTokenCount,
			"candidate_tokens", resp.UsageMetadata.CandidatesTokenCount,
			"total_tokens", resp.UsageMetadata.TotalTokenCount,
		)
	}

	return resp.Text(), nil
}

// CreateGemini initializes a Gemini AI instance with the specified model, GenAI configuration, and audit logger.
func CreateGemini(model interactions.Model, c *internal.GenAI, auditlog *slog.Logger) (*Gemini, error) {
	cfg := &genai.ClientConfig{
		APIKey: c.APIKey,
	}

	if c.UseEnterprise {
		cfg.Backend = genai.BackendEnterprise
		cfg.Project = c.Project
		cfg.Location = c.Location
	}

	client, err := genai.NewClient(context.Background(), cfg)
	if err != nil {
		return nil, err
	}

	return &Gemini{model: model, client: client, auditlog: auditlog}, nil
}

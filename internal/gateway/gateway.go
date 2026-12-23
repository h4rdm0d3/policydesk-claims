// Package gateway is the lab's model gateway: an OpenAI-compatible API in
// front of the language and embedding models, metered by tokens. Client is
// a decide.Model and an ingest.Embedder.
package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// Client calls the gateway.
type Client struct {
	// BaseURL is the gateway's address, e.g. http://gateway:8080/v1.
	BaseURL string
	// Key is this lab's key: the gateway counts its tokens.
	Key string
	// ChatModel and EmbedModel are the models' names.
	ChatModel, EmbedModel string
	HTTP                  *http.Client
}

// Complete asks the chat model, at temperature 0.
func (c Client) Complete(ctx context.Context, system, user string) (string, error) {
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	err := c.post(ctx, "/chat/completions", map[string]any{
		"model":       c.ChatModel,
		"temperature": 0,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": user},
		},
	}, &out)
	if err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("the chat model gave no answer")
	}
	return out.Choices[0].Message.Content, nil
}

// Embed embeds texts, one vector each, in order.
func (c Client) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	var out struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := c.post(ctx, "/embeddings", map[string]any{"model": c.EmbedModel, "input": texts}, &out); err != nil {
		return nil, err
	}
	vecs := make([][]float32, len(texts))
	for _, d := range out.Data {
		if d.Index < 0 || d.Index >= len(vecs) {
			return nil, fmt.Errorf("the embedding model returned index %d for %d texts", d.Index, len(texts))
		}
		vecs[d.Index] = d.Embedding
	}
	return vecs, nil
}

func (c Client) post(ctx context.Context, path string, body, out any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Key)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("gateway %s: %s", path, res.Status)
	}
	return json.NewDecoder(res.Body).Decode(out)
}

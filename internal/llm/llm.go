// Package llm provides an abstraction layer over LLM providers (OpenAI,
// Anthropic) with support for cost tracking, truncation detection, and
// automatic retries.
package llm

import (
	"errors"
	"fmt"
	"time"
)

// Provider identifies an LLM backend.
type Provider string

const (
	ProviderOpenAI    Provider = "openai"
	ProviderAnthropic Provider = "anthropic"
)

// Role identifies the speaker in a chat message.
type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// Message represents a single turn in a chat conversation.
type Message struct {
	Role    Role   `json:"role"`
	Content string `json:"content"`
}

// CallConfig holds parameters for an LLM API call.
type CallConfig struct {
	Model       string
	MaxTokens   int
	Temperature float64
	System      string
	Messages    []Message
}

// Usage holds token counts for an LLM response.
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
}

// Response holds the LLM response data including generated text and metadata.
type Response struct {
	Text         string `json:"text"`
	FinishReason string `json:"finish_reason"`
	Usage        Usage  `json:"usage"`
	Model        string `json:"model"`
}

// ProviderInterface defines the contract that any LLM provider must satisfy.
type ProviderInterface interface {
	Chat(cfg CallConfig) (*Response, error)
	Name() string
}

// TruncationError indicates the LLM response was truncated because it hit
// the max_tokens limit.
type TruncationError struct {
	PromptTokens     int
	CompletionTokens int
	MaxTokens        int
}

func (e *TruncationError) Error() string {
	return fmt.Sprintf("response truncated: %d+%d tokens (max %d)",
		e.PromptTokens, e.CompletionTokens, e.MaxTokens)
}

// IsTruncation checks whether an error is a TruncationError.
func IsTruncation(err error) bool {
	var te *TruncationError
	return errors.As(err, &te)
}

// Client provides a unified interface for LLM interactions with retry logic
// and cost tracking.
type Client struct {
	provider     ProviderInterface
	Model        string
	CheapModel   string
	MaxRetries   int
	RetryDelay   time.Duration
	costTracker  CostTracker
}

// CostTracker is the interface for reserving and committing LLM call costs.
type CostTracker interface {
	Reserve(sessionID, model, phase, goroutine string, estimatedCost float64) (string, error)
	Commit(callID string, realCost float64, promptTokens, completionTokens int, durationMs int, success bool) error
}

// NewClient creates a new LLM client with the given provider and cost tracker.
func NewClient(provider ProviderInterface, model, cheapModel string, costTracker CostTracker) *Client {
	return &Client{
		provider:    provider,
		Model:       model,
		CheapModel:  cheapModel,
		MaxRetries:  3,
		RetryDelay:  2 * time.Second,
		costTracker: costTracker,
	}
}

// Ask sends a prompt to the LLM and checks for truncation in the response.
func (c *Client) Ask(prompt string, cfg CallConfig) (*Response, error) {
	resp, err := c.provider.Chat(cfg)
	if err != nil {
		return nil, err
	}

	if resp.FinishReason == "length" {
		return nil, &TruncationError{
			PromptTokens:     resp.Usage.PromptTokens,
			CompletionTokens: resp.Usage.CompletionTokens,
			MaxTokens:        cfg.MaxTokens,
		}
	}

	return resp, nil
}

// AskWithBudget reserves budget, makes the LLM call, and commits the actual cost.
func (c *Client) AskWithBudget(sessionID, phase, goroutine string, prompt string, cfg CallConfig) (*Response, error) {
	estimatedCost := estimateCost(cfg.Model, cfg.MaxTokens)
	reservationID, err := c.costTracker.Reserve(sessionID, cfg.Model, phase, goroutine, estimatedCost)
	if err != nil {
		return nil, fmt.Errorf("budget check failed: %w", err)
	}

	start := time.Now()
	resp, err := c.Ask(prompt, cfg)
	duration := time.Since(start)

	if err != nil {
		c.costTracker.Commit(reservationID, 0, 0, 0, int(duration.Milliseconds()), false)
		return nil, err
	}

	actualCost := calculateCost(cfg.Model, resp.Usage.PromptTokens, resp.Usage.CompletionTokens)
	c.costTracker.Commit(reservationID, actualCost, resp.Usage.PromptTokens, resp.Usage.CompletionTokens, int(duration.Milliseconds()), true)

	return resp, nil
}

// Generate sends a system+user prompt with truncation-aware retry logic.
func (c *Client) Generate(model string, system, prompt string) (*Response, error) {
	cfg := CallConfig{
		Model:       model,
		MaxTokens:   4096,
		Temperature: 0.3,
		System:      system,
		Messages: []Message{
			{Role: RoleUser, Content: prompt},
		},
	}

	for attempt := 0; attempt < c.MaxRetries; attempt++ {
		resp, err := c.Ask(prompt, cfg)
		if err == nil {
			return resp, nil
		}

		if IsTruncation(err) {
			cfg.MaxTokens *= 2
			continue
		}

		return nil, err
	}

	return nil, fmt.Errorf("generation failed after %d retries", c.MaxRetries)
}

// ProviderName returns the name of the underlying provider.
func (c *Client) ProviderName() string {
	return c.provider.Name()
}

// estimateCost provides a rough cost estimate based on model and max tokens.
func estimateCost(model string, maxTokens int) float64 {
	switch {
	case model == "gpt-4o":
		return float64(maxTokens) * 0.00001
	case model == "gpt-4o-mini":
		return float64(maxTokens) * 0.000002
	default:
		return float64(maxTokens) * 0.00001
	}
}

// calculateCost computes the actual cost based on token usage and model rates.
func calculateCost(model string, promptTokens, completionTokens int) float64 {
	var promptRate, completionRate float64
	switch {
	case model == "gpt-4o":
		promptRate = 0.0000025
		completionRate = 0.00001
	case model == "gpt-4o-mini":
		promptRate = 0.00000015
		completionRate = 0.0000006
	default:
		promptRate = 0.0000025
		completionRate = 0.00001
	}
	return float64(promptTokens)*promptRate + float64(completionTokens)*completionRate
}

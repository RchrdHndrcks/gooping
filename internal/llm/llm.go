package llm

import (
	"errors"
	"fmt"
	"time"
)

type Provider string

const (
	ProviderOpenAI    Provider = "openai"
	ProviderAnthropic Provider = "anthropic"
)

type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

type Message struct {
	Role    Role   `json:"role"`
	Content string `json:"content"`
}

type CallConfig struct {
	Model       string
	MaxTokens   int
	Temperature float64
	System      string
	Messages    []Message
}

type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
}

type Response struct {
	Text         string `json:"text"`
	FinishReason string `json:"finish_reason"`
	Usage        Usage  `json:"usage"`
	Model        string `json:"model"`
}

type ProviderInterface interface {
	Chat(cfg CallConfig) (*Response, error)
	Name() string
}

type TruncationError struct {
	PromptTokens     int
	CompletionTokens int
	MaxTokens        int
}

func (e *TruncationError) Error() string {
	return fmt.Sprintf("response truncated: %d+%d tokens (max %d)",
		e.PromptTokens, e.CompletionTokens, e.MaxTokens)
}

func IsTruncation(err error) bool {
	var te *TruncationError
	return errors.As(err, &te)
}

type Client struct {
	provider     ProviderInterface
	Model        string
	CheapModel   string
	MaxRetries   int
	RetryDelay   time.Duration
	costTracker  CostTracker
}

type CostTracker interface {
	Reserve(sessionID, model, phase, goroutine string, estimatedCost float64) (string, error)
	Commit(callID string, realCost float64, promptTokens, completionTokens int, durationMs int, success bool) error
}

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

func (c *Client) ProviderName() string {
	return c.provider.Name()
}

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

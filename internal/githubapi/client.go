// Package githubapi provides a client for the GitHub REST API, supporting PR
// management, CI status checks, comments, and issue listing with rate-limit
// awareness.
package githubapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/RchrdHndrcks/falopa/gooping/internal/spec"
)

// Client wraps the GitHub REST API with authentication, rate-limit tracking,
// and common operations.
type Client struct {
	token      string
	repoOwner  string
	repoName   string
	httpClient *http.Client
	rateLimit  int
	remaining  int
	resetAt    time.Time
}

// PullRequest represents a GitHub pull request as returned by the API.
type PullRequest struct {
	Number      int        `json:"number"`
	Title       string     `json:"title"`
	Body        string     `json:"body"`
	State       string     `json:"state"`
	Draft       bool       `json:"draft"`
	Merged      bool       `json:"merged"`
	Base        BaseRef    `json:"base"`
	Head        HeadRef    `json:"head"`
	Mergeable   *bool      `json:"mergeable"`
	CreatedAt   time.Time  `json:"created_at"`
	MergedAt    *time.Time `json:"merged_at,omitempty"`
	ClosedAt    *time.Time `json:"closed_at,omitempty"`
}

// BaseRef represents the base branch reference of a PR.
type BaseRef struct {
	Ref string `json:"ref"`
	SHA string `json:"sha"`
}

// HeadRef represents the head branch reference of a PR.
type HeadRef struct {
	Ref string `json:"ref"`
	SHA string `json:"sha"`
}

// CheckRun represents a single CI check run.
type CheckRun struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
}

// CheckSuite represents a suite of CI checks.
type CheckSuite struct {
	ID         int64  `json:"id"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
}

// Comment represents a comment on an issue or PR.
type Comment struct {
	ID   int64  `json:"id"`
	Body string `json:"body"`
	User struct {
		Login string `json:"login"`
	} `json:"user"`
}

// Issue represents a GitHub issue.
type Issue struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	State  string `json:"state"`
	Labels []struct {
		Name string `json:"name"`
	} `json:"labels"`
}

// NewClient creates a GitHub API client with the given token and repo identifiers.
func NewClient(token, repoOwner, repoName string) *Client {
	return &Client{
		token:     token,
		repoOwner: repoOwner,
		repoName:  repoName,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:    10,
				IdleConnTimeout: 30 * time.Second,
			},
		},
	}
}

func (c *Client) apiURL(path string) string {
	return "https://api.github.com" + path
}

func (c *Client) do(method, url string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/vnd.github.v3+json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("github api: %w", err)
	}

	c.rateLimit = parseIntHeader(resp.Header.Get("X-RateLimit-Limit"))
	c.remaining = parseIntHeader(resp.Header.Get("X-RateLimit-Remaining"))
	if resetStr := resp.Header.Get("X-RateLimit-Reset"); resetStr != "" {
		var reset int64
		fmt.Sscanf(resetStr, "%d", &reset)
		c.resetAt = time.Unix(reset, 0)
	}

	return resp, nil
}

func parseIntHeader(s string) int {
	var n int
	fmt.Sscanf(s, "%d", &n)
	return n
}

// RateLimitExceeded returns true if the API rate limit has been hit.
func (c *Client) RateLimitExceeded() bool {
	return c.remaining <= 0 && time.Now().Before(c.resetAt)
}

func (c *Client) repoPath() string {
	return fmt.Sprintf("/repos/%s/%s", c.repoOwner, c.repoName)
}

// GetPR fetches a single pull request by number.
func (c *Client) GetPR(number int) (*PullRequest, error) {
	url := c.apiURL(c.repoPath() + fmt.Sprintf("/pulls/%d", number))
	resp, err := c.do("GET", url, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("get PR %d: %s - %s", number, resp.Status, string(body))
	}

	var pr PullRequest
	if err := json.NewDecoder(resp.Body).Decode(&pr); err != nil {
		return nil, err
	}
	return &pr, nil
}

// CreatePR creates a new pull request with the given parameters.
func (c *Client) CreatePR(title, body, branch, baseBranch string, draft bool) (*PullRequest, error) {
	payload := map[string]interface{}{
		"title": title,
		"body":  body,
		"head":  branch,
		"base":  baseBranch,
		"draft": draft,
	}

	data, _ := json.Marshal(payload)
	url := c.apiURL(c.repoPath() + "/pulls")
	resp, err := c.do("POST", url, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("create PR: %s - %s", resp.Status, string(body))
	}

	var pr PullRequest
	if err := json.NewDecoder(resp.Body).Decode(&pr); err != nil {
		return nil, err
	}
	return &pr, nil
}

// UpdatePR updates an existing pull request with the given fields.
func (c *Client) UpdatePR(number int, updates map[string]interface{}) error {
	data, _ := json.Marshal(updates)
	url := c.apiURL(c.repoPath() + fmt.Sprintf("/pulls/%d", number))
	resp, err := c.do("PATCH", url, bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("update PR %d: %s - %s", number, resp.Status, string(body))
	}
	return nil
}

// MarkReadyForReview converts a draft PR to a regular PR.
func (c *Client) MarkReadyForReview(number int) error {
	return c.UpdatePR(number, map[string]interface{}{"draft": false})
}

// EnableAutoMerge enables auto-merge on a PR with the given merge method.
func (c *Client) EnableAutoMerge(number int, mergeMethod string) error {
	payload := map[string]interface{}{
		"merge_method": mergeMethod,
	}
	data, _ := json.Marshal(payload)
	url := c.apiURL(c.repoPath() + fmt.Sprintf("/pulls/%d/merge", number))
	resp, err := c.do("PUT", url, bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("enable auto-merge PR %d: %s - %s", number, resp.Status, string(body))
	}
	return nil
}

// ChangePRBase changes the base branch of a PR.
func (c *Client) ChangePRBase(number int, newBase string) error {
	return c.UpdatePR(number, map[string]interface{}{"base": newBase})
}

// FindPRByBranch looks up an open PR by head branch name.
func (c *Client) FindPRByBranch(branch string) (*PullRequest, error) {
	url := c.apiURL(c.repoPath() + fmt.Sprintf("/pulls?head=%s:%s&state=open", c.repoOwner, branch))
	resp, err := c.do("GET", url, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("find PR by branch: %s", resp.Status)
	}

	var prs []PullRequest
	if err := json.NewDecoder(resp.Body).Decode(&prs); err != nil {
		return nil, err
	}
	if len(prs) == 0 {
		return nil, nil
	}
	return &prs[0], nil
}

// GetCheckStatus returns the aggregate CI status for a PR.
func (c *Client) GetCheckStatus(number int) (spec.CIStatus, error) {
	url := c.apiURL(c.repoPath() + fmt.Sprintf("/pulls/%d/checks", number))
	resp, err := c.do("GET", url, nil)
	if err != nil {
		return spec.CIUnknown, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return spec.CIUnknown, nil
	}

	var result struct {
		CheckRuns []CheckRun `json:"check_runs"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return spec.CIUnknown, nil
	}

	hasPending := false
	for _, run := range result.CheckRuns {
		switch run.Conclusion {
		case "success":
			continue
		case "failure", "cancelled", "timed_out", "action_required":
			return spec.CIFailing, nil
		default:
			if run.Status == "in_progress" || run.Status == "queued" || run.Status == "pending" {
				hasPending = true
			}
		}
	}

	if hasPending {
		return spec.CIPending, nil
	}
	return spec.CIPassing, nil
}

// GetFailedLogs returns a string summary of all failed CI checks for a PR.
func (c *Client) GetFailedLogs(number int) (string, error) {
	url := c.apiURL(c.repoPath() + fmt.Sprintf("/pulls/%d/checks", number))
	resp, err := c.do("GET", url, nil)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", nil
	}

	var result struct {
		CheckRuns []struct {
			Name       string `json:"name"`
			Conclusion string `json:"conclusion"`
			DetailsURL string `json:"details_url"`
		} `json:"check_runs"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", nil
	}

	var logs string
	for _, run := range result.CheckRuns {
		if run.Conclusion == "failure" {
			logs += fmt.Sprintf("Check: %s\nFailed: %s\n\n", run.Name, run.DetailsURL)
		}
	}
	return logs, nil
}

// CreateComment posts a comment on an issue or PR.
func (c *Client) CreateComment(number int, body string) error {
	payload := map[string]string{"body": body}
	data, _ := json.Marshal(payload)
	url := c.apiURL(c.repoPath() + fmt.Sprintf("/issues/%d/comments", number))
	resp, err := c.do("POST", url, bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("create comment on #%d: %s - %s", number, resp.Status, string(bodyBytes))
	}
	return nil
}

// GetComments returns all comments on an issue or PR.
func (c *Client) GetComments(number int) ([]Comment, error) {
	url := c.apiURL(c.repoPath() + fmt.Sprintf("/issues/%d/comments", number))
	resp, err := c.do("GET", url, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("get comments #%d: %s", number, resp.Status)
	}

	var comments []Comment
	if err := json.NewDecoder(resp.Body).Decode(&comments); err != nil {
		return nil, err
	}
	return comments, nil
}

// ListOpenPRs returns all open PRs for the repository.
func (c *Client) ListOpenPRs() ([]PullRequest, error) {
	url := c.apiURL(c.repoPath() + "/pulls?state=open")
	resp, err := c.do("GET", url, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list PRs: %s", resp.Status)
	}

	var prs []PullRequest
	if err := json.NewDecoder(resp.Body).Decode(&prs); err != nil {
		return nil, err
	}
	return prs, nil
}

// GetIssues returns all open issues matching the given labels.
func (c *Client) GetIssues(labels []string) ([]Issue, error) {
	url := c.apiURL(c.repoPath() + "/issues?state=open")
	for _, label := range labels {
		url += "&labels=" + label
	}
	resp, err := c.do("GET", url, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list issues: %s", resp.Status)
	}

	var issues []Issue
	if err := json.NewDecoder(resp.Body).Decode(&issues); err != nil {
		return nil, err
	}
	return issues, nil
}

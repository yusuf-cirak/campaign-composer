package provider

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"smart-campaign-composer/internal/domain"
)

// Lookup implements delivery.Lookup. It returns everybody of the batch the provider knows, or an error:
// a part of the pages would make people look lost.
func (c *Client) Lookup(ctx context.Context, channel domain.Channel, batch domain.BatchID) ([]domain.Result, error) {
	const maxPages = 200
	var all []domain.Result
	next := ""
	for range maxPages {
		page, following, err := c.page(ctx, channel, batch, next)
		if err != nil {
			return nil, err
		}
		all = append(all, page...)
		if following == nil || *following == "" {
			return all, nil
		}
		next = *following
	}
	return nil, errors.New("provider: the answer has too many pages")
}

func (c *Client) page(ctx context.Context, channel domain.Channel, batch domain.BatchID, token string) ([]domain.Result, *string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	query := url.Values{"batch_id": {batch.String()}, "page_size": {"1000"}}
	if token != "" {
		query.Set("page_token", token)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url+"/v1/"+string(channel)+"/messages?"+query.Encode(), http.NoBody)
	if err != nil {
		return nil, nil, errors.New("provider: building query")
	}
	request.Header.Set("Authorization", "Bearer "+c.key)
	response, err := c.http.Do(request)
	if err != nil {
		return nil, nil, errors.New("provider: no answer to a query")
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("provider: query answered with status %d", response.StatusCode)
	}
	var answer struct {
		Messages   []statusItem `json:"messages"`
		Pagination *struct {
			Next *string `json:"next"`
		} `json:"pagination"`
	}
	err = json.UnmarshalRead(io.LimitReader(response.Body, maxResponse), &answer)
	if err != nil || answer.Messages == nil || answer.Pagination == nil {
		return nil, nil, errors.New("provider: query answer is not readable")
	}
	results := make([]domain.Result, len(answer.Messages))
	for i, m := range answer.Messages {
		if results[i], err = m.result(); err != nil {
			return nil, nil, err
		}
	}
	return results, answer.Pagination.Next, nil
}

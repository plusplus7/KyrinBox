package client

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

func (c *Client) metadataPage(ctx context.Context, path, cursor string) ([]byte, string, error) {
	r, e := http.NewRequestWithContext(ctx, "GET", c.Origin+path, nil)
	if e != nil {
		return nil, "", e
	}
	r.Header.Set("Authorization", "Bearer "+c.Credential)
	if cursor != "" {
		r.Header.Set("X-Kyrin-Cursor", cursor)
	}
	response, e := c.HTTP.Do(r)
	if e != nil {
		return nil, "", errors.New("metadata HTTPS request failed")
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return nil, "", errors.New("metadata request rejected")
	}
	raw, e := io.ReadAll(io.LimitReader(response.Body, (10<<20)+1))
	if e != nil || len(raw) > 10<<20 {
		return nil, "", errors.New("metadata response too large or incomplete")
	}
	next := response.Header.Get("X-Kyrin-Next-Cursor")
	if len(next) > 1024 {
		return nil, "", errors.New("invalid metadata cursor")
	}
	return raw, next, nil
}
func (c *Client) listEntries(ctx context.Context) ([]EntryMetadata, error) {
	out := []EntryMetadata{}
	cursor := ""
	seen := map[string]bool{}
	for page := 0; page < 10000; page++ {
		raw, next, e := c.metadataPage(ctx, "/api/v1/entries", cursor)
		if e != nil {
			return nil, e
		}
		var entries []EntryMetadata
		if e = json.Unmarshal(raw, &entries); e != nil {
			return nil, errors.New("invalid metadata page")
		}
		out = append(out, entries...)
		if next == "" {
			return out, nil
		}
		if seen[next] {
			return nil, errors.New("metadata pagination cycle")
		}
		seen[next] = true
		cursor = next
	}
	return nil, errors.New("metadata page limit exceeded")
}

// Package translate talks to DeepL for text that is not in the embedded lexicon.
package translate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type DeepL struct {
	Key     string
	BaseURL string
	Client  *http.Client
}

// NewDeepL picks the free or the paid host; free keys end in ":fx".
func NewDeepL(key string) *DeepL {
	base := "https://api.deepl.com"
	if strings.HasSuffix(key, ":fx") {
		base = "https://api-free.deepl.com"
	}
	return &DeepL{key, base, &http.Client{Timeout: 10 * time.Second}}
}

func (d *DeepL) Translate(ctx context.Context, text, from, to string) (string, error) {
	body, err := json.Marshal(map[string]any{
		"text":        []string{text},
		"source_lang": strings.ToUpper(from),
		"target_lang": strings.ToUpper(to),
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.BaseURL+"/v2/translate", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "DeepL-Auth-Key "+d.Key)
	req.Header.Set("Content-Type", "application/json")
	res, err := d.Client.Do(req)
	if err != nil {
		return "", fmt.Errorf("deepl: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("deepl: %s", res.Status)
	}
	var out struct {
		Translations []struct{ Text string }
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("deepl: %w", err)
	}
	if len(out.Translations) == 0 || out.Translations[0].Text == "" {
		return "", errors.New("deepl: empty translation")
	}
	return out.Translations[0].Text, nil
}

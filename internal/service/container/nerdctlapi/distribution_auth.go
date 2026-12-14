package nerdctlapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/moby/moby/api/types/registry"
)

func (c *registryClient) doManifest(ctx context.Context, manifestURL, token string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, manifestURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set(`Accept`, strings.Join([]string{
		`application/vnd.docker.distribution.manifest.v2+json`,
		`application/vnd.docker.distribution.manifest.list.v2+json`,
		`application/vnd.oci.image.manifest.v1+json`,
		`application/vnd.oci.image.index.v1+json`,
	}, `, `))
	switch {
	case strings.Compare(strings.TrimSpace(token), ``) != 0:
		req.Header.Set(`Authorization`, `Bearer `+token)
	case strings.Compare(strings.TrimSpace(c.auth.RegistryToken), ``) != 0:
		req.Header.Set(`Authorization`, `Bearer `+strings.TrimSpace(c.auth.RegistryToken))
	case strings.Compare(strings.TrimSpace(c.auth.Username), ``) != 0 || strings.Compare(strings.TrimSpace(c.auth.Password), ``) != 0:
		req.SetBasicAuth(c.auth.Username, c.auth.Password)
	}
	return c.http.Do(req)
}

func (c *registryClient) fetchToken(ctx context.Context, challenge string) (string, error) {
	params := parseBearerChallenge(challenge)
	realm := strings.TrimSpace(params[`realm`])
	if strings.Compare(realm, ``) == 0 {
		return ``, fmt.Errorf(`镜像仓库 Bearer challenge 缺少 realm`)
	}
	base, err := url.Parse(c.manifestURL())
	if err != nil {
		return ``, err
	}
	realmURL, err := url.Parse(realm)
	if err != nil {
		return ``, err
	}
	if !realmURL.IsAbs() {
		realmURL = base.ResolveReference(realmURL)
	}
	query := realmURL.Query()
	if service := strings.TrimSpace(params[`service`]); strings.Compare(service, ``) != 0 {
		query.Set(`service`, service)
	}
	scope := strings.TrimSpace(params[`scope`])
	if strings.Compare(scope, ``) == 0 {
		scope = `repository:` + c.ref.repository + `:pull`
	}
	query.Set(`scope`, scope)
	query.Set(`client_id`, `gopanel`)
	realmURL.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, realmURL.String(), nil)
	if err != nil {
		return ``, err
	}
	if strings.Compare(strings.TrimSpace(c.auth.Username), ``) != 0 || strings.Compare(strings.TrimSpace(c.auth.Password), ``) != 0 {
		req.SetBasicAuth(c.auth.Username, c.auth.Password)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return ``, fmt.Errorf(`请求镜像仓库 token 失败: %w`, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		text, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		return ``, fmt.Errorf(`镜像仓库 token 接口返回 HTTP %d: %s`, resp.StatusCode, strings.TrimSpace(string(text)))
	}
	var body struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return ``, fmt.Errorf(`解析镜像仓库 token 失败: %w`, err)
	}
	token := strings.TrimSpace(body.Token)
	if strings.Compare(token, ``) == 0 {
		token = strings.TrimSpace(body.AccessToken)
	}
	if strings.Compare(token, ``) == 0 {
		return ``, fmt.Errorf(`镜像仓库 token 为空`)
	}
	return token, nil
}

func parseBearerChallenge(challenge string) map[string]string {
	text := strings.TrimSpace(challenge)
	if idx := strings.Index(text, ` `); idx >= 0 {
		text = strings.TrimSpace(text[idx+1:])
	}
	params := map[string]string{}
	for _, item := range splitChallengeParams(text) {
		key, value, ok := strings.Cut(item, `=`)
		if !ok {
			continue
		}
		params[strings.ToLower(strings.TrimSpace(key))] = strings.Trim(strings.TrimSpace(value), `"`)
	}
	return params
}

func splitChallengeParams(text string) []string {
	parts := make([]string, 0, 8)
	var current strings.Builder
	inQuote := false
	for _, r := range text {
		switch r {
		case '"':
			inQuote = !inQuote
			current.WriteRune(r)
		case ',':
			if inQuote {
				current.WriteRune(r)
			} else {
				parts = append(parts, strings.TrimSpace(current.String()))
				current.Reset()
			}
		default:
			current.WriteRune(r)
		}
	}
	if current.Len() > 0 {
		parts = append(parts, strings.TrimSpace(current.String()))
	}
	return parts
}

func decodeRegistryAuth(encoded string) (registry.AuthConfig, error) {
	if strings.Compare(strings.TrimSpace(encoded), ``) == 0 {
		return registry.AuthConfig{}, nil
	}
	raw, err := base64.URLEncoding.DecodeString(encoded)
	if err != nil {
		raw, err = base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return registry.AuthConfig{}, fmt.Errorf(`解析 X-Registry-Auth 失败: %w`, err)
		}
	}
	var cfg registry.AuthConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return registry.AuthConfig{}, fmt.Errorf(`解析 X-Registry-Auth 失败: %w`, err)
	}
	if strings.Compare(strings.TrimSpace(cfg.Auth), ``) == 0 {
		return cfg, nil
	}
	authRaw, err := base64.StdEncoding.DecodeString(cfg.Auth)
	if err != nil {
		authRaw, err = base64.URLEncoding.DecodeString(cfg.Auth)
	}
	if err == nil {
		username, password, ok := strings.Cut(string(authRaw), `:`)
		if ok {
			if strings.Compare(cfg.Username, ``) == 0 {
				cfg.Username = username
			}
			if strings.Compare(cfg.Password, ``) == 0 {
				cfg.Password = password
			}
		}
	}
	return cfg, nil
}

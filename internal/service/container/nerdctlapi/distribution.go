package nerdctlapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/moby/moby/api/types/registry"
	"github.com/opencontainers/go-digest"
	v1 "github.com/opencontainers/image-spec/specs-go/v1"
)

const maxManifestBytes = int64(16 << 20)

var distributionHTTPClient = &http.Client{Timeout: 15 * time.Second}

// handleDistribution 对应 Docker GET /distribution/{name}/json。
// nerdctl 本身没有该接口；这里直接向镜像仓库查询 manifest，返回 Docker
// DistributionInspect 结构，供面板“检查镜像更新”使用。
func handleDistribution(w http.ResponseWriter, r *http.Request, rest string) {
	if strings.Compare(r.Method, http.MethodGet) != 0 {
		writeDockerError(w, http.StatusMethodNotAllowed, `只支持 GET /distribution/{name}/json`)
		return
	}
	if !strings.HasSuffix(rest, `/json`) {
		writeDockerError(w, http.StatusNotFound, `distribution 路径必须以 /json 结尾`)
		return
	}
	name, err := url.PathUnescape(strings.TrimSuffix(rest, `/json`))
	if err != nil || strings.Compare(strings.TrimSpace(name), ``) == 0 {
		writeDockerError(w, http.StatusBadRequest, `镜像引用不能为空`)
		return
	}
	inspect, err := distributionInspect(r.Context(), name, r.Header.Get(registry.AuthHeader), distributionHTTPClient)
	if err != nil {
		writeDockerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, inspect)
}

type imageReference struct {
	registry   string
	repository string
	reference  string
}

func parseImageReference(raw string) (imageReference, error) {
	ref := strings.TrimSpace(raw)
	if strings.Compare(ref, ``) == 0 {
		return imageReference{}, fmt.Errorf(`镜像引用不能为空`)
	}
	if strings.Contains(ref, `://`) {
		return imageReference{}, fmt.Errorf(`镜像引用不能包含协议: %s`, raw)
	}
	name, reference := ref, `latest`
	if at := strings.LastIndex(ref, `@`); at >= 0 {
		name, reference = ref[:at], ref[at+1:]
	} else {
		lastSlash := strings.LastIndex(ref, `/`)
		if colon := strings.LastIndex(ref, `:`); colon > lastSlash {
			name, reference = ref[:colon], ref[colon+1:]
		}
	}
	if strings.Compare(strings.TrimSpace(name), ``) == 0 || strings.Compare(strings.TrimSpace(reference), ``) == 0 {
		return imageReference{}, fmt.Errorf(`镜像引用非法: %s`, raw)
	}
	parts := strings.Split(name, `/`)
	registryHost, repository := `docker.io`, name
	if len(parts) > 1 && (strings.Contains(parts[0], `.`) || strings.Contains(parts[0], `:`) || strings.EqualFold(parts[0], `localhost`)) {
		registryHost = parts[0]
		repository = strings.Join(parts[1:], `/`)
	}
	repository = strings.TrimPrefix(repository, `/`)
	if strings.EqualFold(registryHost, `docker.io`) && !strings.Contains(repository, `/`) {
		repository = `library/` + repository
	}
	if strings.Compare(repository, ``) == 0 {
		return imageReference{}, fmt.Errorf(`镜像仓库名为空: %s`, raw)
	}
	return imageReference{registry: registryHost, repository: repository, reference: reference}, nil
}

func distributionInspect(ctx context.Context, rawRef, encodedAuth string, httpClient *http.Client) (registry.DistributionInspect, error) {
	ref, err := parseImageReference(rawRef)
	if err != nil {
		return registry.DistributionInspect{}, err
	}
	auth, err := decodeRegistryAuth(encodedAuth)
	if err != nil {
		return registry.DistributionInspect{}, err
	}
	client := &registryClient{http: httpClient, auth: auth, ref: ref}
	body, mediaType, digestHeader, err := client.getManifest(ctx)
	if err != nil {
		return registry.DistributionInspect{}, err
	}
	descriptorDigest := digest.Digest(strings.TrimSpace(digestHeader))
	if strings.Compare(string(descriptorDigest), ``) == 0 {
		descriptorDigest = digest.FromBytes(body)
	}
	platforms, parsedType, err := manifestPlatforms(body)
	if err != nil {
		return registry.DistributionInspect{}, err
	}
	if strings.Compare(mediaType, ``) == 0 {
		mediaType = parsedType
	}
	return registry.DistributionInspect{
		Descriptor: v1.Descriptor{
			MediaType: mediaType,
			Digest:    descriptorDigest,
			Size:      int64(len(body)),
		},
		Platforms: platforms,
	}, nil
}

type registryClient struct {
	http *http.Client
	auth registry.AuthConfig
	ref  imageReference
}

func (c *registryClient) getManifest(ctx context.Context) ([]byte, string, string, error) {
	manifestURL := c.manifestURL()
	resp, err := c.doManifest(ctx, manifestURL, ``)
	if err != nil {
		return nil, ``, ``, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusUnauthorized {
		challenge := resp.Header.Get(`WWW-Authenticate`)
		if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(challenge)), `bearer`) {
			return nil, ``, ``, fmt.Errorf(`镜像仓库要求认证，但未返回 Bearer challenge`)
		}
		token, err := c.fetchToken(ctx, challenge)
		if err != nil {
			return nil, ``, ``, err
		}
		_ = resp.Body.Close()
		resp, err = c.doManifest(ctx, manifestURL, token)
		if err != nil {
			return nil, ``, ``, err
		}
		defer func() { _ = resp.Body.Close() }()
	}
	if resp.StatusCode != http.StatusOK {
		text, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		return nil, ``, ``, fmt.Errorf(`查询镜像仓库失败（HTTP %d）: %s`, resp.StatusCode, strings.TrimSpace(string(text)))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxManifestBytes))
	if err != nil {
		return nil, ``, ``, fmt.Errorf(`读取镜像 manifest 失败: %w`, err)
	}
	mediaType := strings.TrimSpace(strings.Split(resp.Header.Get(`Content-Type`), `;`)[0])
	return body, mediaType, resp.Header.Get(`Docker-Content-Digest`), nil
}

func (c *registryClient) manifestURL() string {
	host := c.ref.registry
	if strings.EqualFold(host, `docker.io`) {
		host = `registry-1.docker.io`
	}
	scheme := `https`
	if strings.HasPrefix(strings.ToLower(host), `localhost`) || strings.HasPrefix(host, `127.0.0.1`) || strings.HasPrefix(host, `[::1]`) {
		scheme = `http`
	}
	return scheme + `://` + host + `/v2/` + c.ref.repository + `/manifests/` + url.PathEscape(c.ref.reference)
}

func manifestPlatforms(body []byte) ([]v1.Platform, string, error) {
	var manifest struct {
		MediaType string `json:"mediaType"`
		Manifests []struct {
			Digest   string       `json:"digest"`
			Platform *v1.Platform `json:"platform"`
		} `json:"manifests"`
	}
	if err := json.Unmarshal(body, &manifest); err != nil {
		return nil, ``, fmt.Errorf(`解析镜像 manifest 失败: %w`, err)
	}
	platforms := make([]v1.Platform, 0, len(manifest.Manifests))
	for _, item := range manifest.Manifests {
		if item.Platform != nil {
			platforms = append(platforms, *item.Platform)
		}
	}
	return platforms, manifest.MediaType, nil
}

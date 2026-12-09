package nerdctlapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/moby/moby/api/types/image"
)

func handleImageList(w http.ResponseWriter, r *http.Request) {
	out, err := run(r.Context(), `images`, `-q`)
	if err != nil {
		writeDockerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	ids := strings.Fields(string(out))
	if len(ids) == 0 {
		writeJSON(w, http.StatusOK, []image.Summary{})
		return
	}
	raw, err := run(r.Context(), append([]string{`image`, `inspect`}, ids...)...)
	if err != nil {
		writeDockerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var insp []image.InspectResponse
	if err := json.Unmarshal(raw, &insp); err != nil {
		writeDockerError(w, http.StatusInternalServerError, `解析镜像 inspect 失败: `+err.Error())
		return
	}
	items := make([]image.Summary, 0, len(insp))
	for i := range insp {
		items = append(items, imageSummaryOf(&insp[i]))
	}
	writeJSON(w, http.StatusOK, items)
}

func imageSummaryOf(img *image.InspectResponse) image.Summary {
	out := image.Summary{
		ID:          img.ID,
		RepoTags:    img.RepoTags,
		RepoDigests: img.RepoDigests,
		Size:        img.Size,
		SharedSize:  -1,
		Containers:  -1,
	}
	if t, err := time.Parse(time.RFC3339Nano, img.Created); err == nil {
		out.Created = t.Unix()
	}
	if img.Config != nil {
		out.Labels = img.Config.Labels
	}
	return out
}

func handleImageSub(w http.ResponseWriter, r *http.Request, rest string) {
	if strings.HasSuffix(rest, `/json`) && strings.Compare(r.Method, http.MethodGet) == 0 {
		ref := strings.TrimSuffix(rest, `/json`)
		handleImageInspect(w, ref)
		return
	}
	if strings.HasSuffix(rest, `/tag`) && strings.Compare(r.Method, http.MethodPost) == 0 {
		ref := strings.TrimSuffix(rest, `/tag`)
		repo := r.URL.Query().Get(`repo`)
		tag := r.URL.Query().Get(`tag`)
		if strings.Compare(repo, ``) == 0 {
			writeDockerError(w, http.StatusBadRequest, `缺少 repo`)
			return
		}
		args := []string{`tag`, ref}
		if strings.Compare(tag, ``) != 0 {
			args = append(args, repo+`:`+tag)
		} else {
			args = append(args, repo)
		}
		if _, err := run(r.Context(), args...); err != nil {
			writeDockerError(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.WriteHeader(http.StatusCreated)
		return
	}
	ref, _ := url.PathUnescape(rest)
	if strings.Compare(r.Method, http.MethodDelete) == 0 {
		args := []string{`rmi`}
		if strings.Compare(r.URL.Query().Get(`force`), `1`) == 0 {
			args = append(args, `-f`)
		}
		args = append(args, ref)
		if _, err := run(r.Context(), args...); err != nil {
			writeDockerError(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeDockerError(w, http.StatusNotImplemented, `nerdctl 适配桥不支持镜像接口: `+r.Method+` `+rest)
}

func handleImageInspect(w http.ResponseWriter, ref string) {
	out, err := run(context.Background(), `image`, `inspect`, ref)
	if err != nil {
		writeDockerError(w, http.StatusNotFound, err.Error())
		return
	}
	var list []json.RawMessage
	if err := json.Unmarshal(out, &list); err != nil || len(list) == 0 {
		writeDockerError(w, http.StatusNotFound, `镜像不存在: `+ref)
		return
	}
	w.Header().Set(`Content-Type`, `application/json`)
	_, _ = w.Write(list[0])
}

func handleImagePull(w http.ResponseWriter, r *http.Request) {
	repo := r.URL.Query().Get(`fromImage`)
	tag := r.URL.Query().Get(`tag`)
	if strings.Compare(repo, ``) == 0 {
		writeDockerError(w, http.StatusBadRequest, `缺少 fromImage`)
		return
	}
	ref := repo
	if strings.Compare(tag, ``) != 0 {
		ref += `:` + tag
	}
	w.Header().Set(`Content-Type`, `application/json`)
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	args := []string{`pull`, ref}
	// nerdctl pull 的输出是文本进度；翻译成 Docker 客户端识别的 status 行。
	cmdOut, err := runTimeout(r.Context(), 10*time.Minute, args...)
	if err != nil {
		_ = json.NewEncoder(w).Encode(map[string]string{`error`: err.Error()})
		return
	}
	for _, line := range strings.Split(strings.TrimSpace(string(cmdOut)), "\n") {
		line = strings.TrimSpace(line)
		if strings.Compare(line, ``) == 0 {
			continue
		}
		_ = json.NewEncoder(w).Encode(map[string]string{`status`: line})
		if flusher != nil {
			flusher.Flush()
		}
	}
}

func handleImageLoad(w http.ResponseWriter, r *http.Request) {
	w.Header().Set(`Content-Type`, `application/json`)
	w.WriteHeader(http.StatusOK)
	// nerdctl load 对 stdin 的支持因版本而异；落临时文件再 -i 最稳。
	tmp, err := os.CreateTemp(``, `gopanel-nerdctl-load-*.tar`)
	if err != nil {
		_ = json.NewEncoder(w).Encode(map[string]string{`error`: err.Error()})
		return
	}
	name := tmp.Name()
	defer func() { _ = os.Remove(name) }()
	if _, err := io.Copy(tmp, r.Body); err != nil {
		_ = tmp.Close()
		_ = json.NewEncoder(w).Encode(map[string]string{`error`: err.Error()})
		return
	}
	_ = tmp.Close()
	args := []string{`load`, `-i`, name}
	_, err = runTimeout(r.Context(), 10*time.Minute, args...)
	if err != nil {
		_ = json.NewEncoder(w).Encode(map[string]string{`error`: err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]string{`status`: `loaded`})
}

func handleImagePrune(w http.ResponseWriter, r *http.Request) {
	out, err := run(r.Context(), `image`, `prune`, `-f`)
	if err != nil {
		writeDockerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		`ImagesDeleted`:  []string{},
		`SpaceReclaimed`: 0,
		`Output`:         strings.TrimSpace(string(out)),
	})
}

func handleBuildPrune(w http.ResponseWriter, r *http.Request) {
	out, err := run(r.Context(), `builder`, `prune`, `-f`)
	if err != nil {
		writeDockerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{`CachesDeleted`: []string{}, `SpaceReclaimed`: 0, `Output`: string(out)})
}

func handleAuth(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username      string `json:"username"`
		Password      string `json:"password"`
		ServerAddress string `json:"serveraddress"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeDockerError(w, http.StatusBadRequest, err.Error())
		return
	}
	args := []string{`login`, `-u`, body.Username, `--password-stdin`}
	if strings.Compare(body.ServerAddress, ``) != 0 {
		args = append(args, body.ServerAddress)
	}
	cmd := command(r.Context(), args...)
	cmd.Stdin = strings.NewReader(body.Password)
	out, err := cmd.CombinedOutput()
	if err != nil {
		writeDockerError(w, http.StatusUnauthorized, strings.TrimSpace(string(out)))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{`Status`: `Login Succeeded`})
}

package nerdctlapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"

	"github.com/moby/moby/api/types/network"
)

// --- networks ---

func handleNetworkList(w http.ResponseWriter, r *http.Request) {
	raw, err := run(r.Context(), `network`, `ls`, `-q`)
	if err != nil {
		writeDockerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	names := strings.Fields(string(raw))
	if len(names) == 0 {
		writeJSON(w, http.StatusOK, []network.Summary{})
		return
	}
	out, err := run(r.Context(), append([]string{`network`, `inspect`}, names...)...)
	if err != nil {
		writeDockerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set(`Content-Type`, `application/json`)
	_, _ = w.Write(out)
}

func handleNetworkCreate(w http.ResponseWriter, r *http.Request) {
	var body network.CreateRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeDockerError(w, http.StatusBadRequest, err.Error())
		return
	}
	name := body.Name
	if strings.Compare(name, ``) == 0 {
		writeDockerError(w, http.StatusBadRequest, `缺少网络名称`)
		return
	}
	args := []string{`network`, `create`}
	if strings.Compare(body.Driver, ``) != 0 {
		args = append(args, `--driver`, body.Driver)
	}
	if body.Internal {
		args = append(args, `--internal`)
	}
	if body.EnableIPv6 != nil && *body.EnableIPv6 {
		args = append(args, `--ipv6`)
	}
	if body.IPAM != nil {
		for _, ipam := range body.IPAM.Config {
			if ipam.Subnet.IsValid() {
				args = append(args, `--subnet`, ipam.Subnet.String())
			}
			if ipam.Gateway.IsValid() {
				args = append(args, `--gateway`, ipam.Gateway.String())
			}
		}
	}
	for k, v := range body.Labels {
		args = append(args, `--label`, k+`=`+v)
	}
	args = append(args, name)
	if _, err := run(r.Context(), args...); err != nil {
		writeDockerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out, err := run(r.Context(), `network`, `inspect`, name)
	if err != nil {
		writeJSON(w, http.StatusCreated, map[string]string{`Id`: name})
		return
	}
	var list []map[string]any
	_ = json.Unmarshal(out, &list)
	if len(list) > 0 {
		writeJSON(w, http.StatusCreated, map[string]any{`Id`: list[0][`Id`], `Warning`: ``})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{`Id`: name})
}

func handleNetworkSub(w http.ResponseWriter, r *http.Request, rest string) {
	if strings.HasSuffix(rest, `/connect`) && strings.Compare(r.Method, http.MethodPost) == 0 {
		netName := strings.TrimSuffix(rest, `/connect`)
		var body struct {
			Container      string `json:"Container"`
			EndpointConfig struct {
				Aliases []string `json:"Aliases"`
			} `json:"EndpointConfig"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if strings.Compare(body.Container, ``) == 0 {
			writeDockerError(w, http.StatusBadRequest, `缺少容器`)
			return
		}
		args := []string{`network`, `connect`, netName, body.Container}
		for _, alias := range body.EndpointConfig.Aliases {
			args = append(args, `--alias`, alias)
		}
		if _, err := run(r.Context(), args...); err != nil {
			writeDockerError(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.WriteHeader(http.StatusOK)
		return
	}
	if strings.HasSuffix(rest, `/disconnect`) && strings.Compare(r.Method, http.MethodPost) == 0 {
		netName := strings.TrimSuffix(rest, `/disconnect`)
		var body struct {
			Container string `json:"Container"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if _, err := run(r.Context(), `network`, `disconnect`, netName, body.Container); err != nil {
			writeDockerError(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.WriteHeader(http.StatusOK)
		return
	}
	ref, _ := url.PathUnescape(rest)
	if strings.Compare(r.Method, http.MethodGet) == 0 {
		out, err := run(r.Context(), `network`, `inspect`, ref)
		if err != nil {
			writeDockerError(w, http.StatusNotFound, err.Error())
			return
		}
		var list []json.RawMessage
		if err := json.Unmarshal(out, &list); err != nil || len(list) == 0 {
			writeDockerError(w, http.StatusNotFound, `网络不存在`)
			return
		}
		w.Header().Set(`Content-Type`, `application/json`)
		_, _ = w.Write(list[0])
		return
	}
	if strings.Compare(r.Method, http.MethodDelete) == 0 {
		if _, err := run(r.Context(), `network`, `rm`, ref); err != nil {
			writeDockerError(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeDockerError(w, http.StatusNotImplemented, `nerdctl 适配桥不支持网络接口: `+r.Method+` `+rest)
}

// --- volumes ---

func handleVolumeList(w http.ResponseWriter, r *http.Request) {
	out, err := run(r.Context(), `volume`, `ls`, `-q`)
	if err != nil {
		writeDockerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	names := strings.Fields(string(out))
	if len(names) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{`Volumes`: []any{}, `Warnings`: []string{}})
		return
	}
	raw, err := run(r.Context(), append([]string{`volume`, `inspect`}, names...)...)
	if err != nil {
		writeDockerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var vols []json.RawMessage
	if err := json.Unmarshal(raw, &vols); err != nil {
		writeDockerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{`Volumes`: vols, `Warnings`: []string{}})
}

func handleVolumeCreate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name       string            `json:"Name"`
		Driver     string            `json:"Driver"`
		DriverOpts map[string]string `json:"DriverOpts"`
		Labels     map[string]string `json:"Labels"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeDockerError(w, http.StatusBadRequest, err.Error())
		return
	}
	args := []string{`volume`, `create`}
	if strings.Compare(body.Driver, ``) != 0 {
		args = append(args, `--driver`, body.Driver)
	}
	for k, v := range body.DriverOpts {
		args = append(args, `--opt`, k+`=`+v)
	}
	for k, v := range body.Labels {
		args = append(args, `--label`, k+`=`+v)
	}
	if strings.Compare(body.Name, ``) != 0 {
		args = append(args, body.Name)
	}
	if _, err := run(r.Context(), args...); err != nil {
		writeDockerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{`Name`: body.Name})
}

func handleVolumeSub(w http.ResponseWriter, r *http.Request, rest string) {
	ref, _ := url.PathUnescape(rest)
	if strings.Compare(r.Method, http.MethodGet) == 0 {
		out, err := run(r.Context(), `volume`, `inspect`, ref)
		if err != nil {
			writeDockerError(w, http.StatusNotFound, err.Error())
			return
		}
		var list []json.RawMessage
		if err := json.Unmarshal(out, &list); err != nil || len(list) == 0 {
			writeDockerError(w, http.StatusNotFound, `卷不存在`)
			return
		}
		w.Header().Set(`Content-Type`, `application/json`)
		_, _ = w.Write(list[0])
		return
	}
	if strings.Compare(r.Method, http.MethodDelete) == 0 {
		if _, err := run(r.Context(), `volume`, `rm`, ref); err != nil {
			writeDockerError(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeDockerError(w, http.StatusNotImplemented, `nerdctl 适配桥不支持卷接口: `+r.Method+` `+rest)
}

// command 返回一个 nerdctl 子命令（供需要 stdin 的场景使用）。
func command(ctx context.Context, args ...string) *exec.Cmd {
	full := make([]string, 0, len(args)+4)
	if ns := strings.TrimSpace(os.Getenv(`NERDCTL_NAMESPACE`)); strings.Compare(ns, ``) != 0 {
		full = append(full, `--namespace`, ns)
	}
	if addr := strings.TrimSpace(os.Getenv(`CONTAINERD_ADDRESS`)); strings.Compare(addr, ``) != 0 {
		full = append(full, `--address`, addr)
	}
	full = append(full, args...)
	// #nosec G204 G702 -- 固定 nerdctl 二进制，参数由适配层按 Docker API 组装，不经过 shell。
	return exec.CommandContext(ctx, `nerdctl`, full...)
}

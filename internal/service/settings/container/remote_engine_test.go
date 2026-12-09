// remote_engine_test.go 远程引擎纳管：输入校验、持久化与候选合并。
package container

import (
	"strings"
	"testing"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
)

// TestValidateRemoteEngine 只接受 tcp 端点与受支持类型。
func TestValidateRemoteEngine(t *testing.T) {
	for _, tc := range []struct {
		name    string
		input   settingsdata.RemoteEngine
		wantErr string
	}{
		{
			name:    `unix 端点拒绝`,
			input:   settingsdata.RemoteEngine{Label: `a`, Kind: `docker`, Endpoint: `unix:///var/run/docker.sock`},
			wantErr: `tcp`,
		},
		{
			name:    `类型不支持`,
			input:   settingsdata.RemoteEngine{Label: `a`, Kind: `unknown`, Endpoint: `tcp://10.0.0.2:2375`},
			wantErr: `不支持`,
		},
		{
			name:    `名称为空`,
			input:   settingsdata.RemoteEngine{Kind: `docker`, Endpoint: `tcp://10.0.0.2:2375`},
			wantErr: `名称`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ValidateRemoteEngine(tc.input)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("应拒绝并提示 %q，实际 %v", tc.wantErr, err)
			}
		})
	}
	got, err := ValidateRemoteEngine(settingsdata.RemoteEngine{
		Label: `机房 Docker`, Kind: `docker`, Endpoint: `tcp://10.0.0.2:2375`,
	})
	if err != nil || strings.Compare(got.Endpoint, `tcp://10.0.0.2:2375`) != 0 {
		t.Fatalf("合法远程引擎应通过: %+v err=%v", got, err)
	}
}

// TestSaveAndRemoveRemoteEngine KV 持久化、按端点去重覆盖与移除。
func TestSaveAndRemoveRemoteEngine(t *testing.T) {
	newSettingsTestEnv(t)
	ResetRemoteEnginesForTest()
	t.Cleanup(ResetRemoteEnginesForTest)
	first := settingsdata.RemoteEngine{Label: `机房`, Kind: `docker`, Endpoint: `tcp://10.0.0.2:2375`}
	if err := SaveRemoteEngine(first); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	updated := settingsdata.RemoteEngine{Label: `新机房`, Kind: `podman`, Endpoint: first.Endpoint}
	if err := SaveRemoteEngine(updated); err != nil {
		t.Fatalf("覆盖失败: %v", err)
	}
	list := RemoteEnginesGet()
	if len(list.Engines) != 1 || strings.Compare(list.Engines[0].Label, `新机房`) != 0 {
		t.Fatalf("去重覆盖失败: %+v", list)
	}
	ResetRemoteEnginesForTest()
	t.Cleanup(ResetRemoteEnginesForTest)
	if got := RemoteEnginesGet(); len(got.Engines) != 1 || strings.Compare(got.Engines[0].Kind, `podman`) != 0 {
		t.Fatalf("KV 重载失败: %+v", got)
	}
	if err := RemoteEngineRemove(first.Endpoint); err != nil {
		t.Fatalf("移除失败: %v", err)
	}
	if got := RemoteEnginesGet(); len(got.Engines) != 0 {
		t.Fatalf("移除后仍有条目: %+v", got)
	}
}

// TestDetectEnginesIncludesRemote 纳管远程引擎后进入设置页候选列表。
func TestDetectEnginesIncludesRemote(t *testing.T) {
	newSettingsTestEnv(t)
	ResetRemoteEnginesForTest()
	t.Cleanup(ResetRemoteEnginesForTest)
	restore := fakeExists()
	defer restore()
	remote := settingsdata.RemoteEngine{Label: `机房 Kiri`, Kind: `kiri`, Endpoint: `tcp://10.0.0.9:2375`}
	if err := SaveRemoteEngine(remote); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	found := false
	for _, candidate := range DetectEngines() {
		if strings.Compare(candidate.Endpoint, remote.Endpoint) == 0 {
			found = true
			if strings.Compare(candidate.Label, remote.Label) != 0 || !candidate.Exists || !candidate.Accessible {
				t.Fatalf("远程候选字段错误: %+v", candidate)
			}
			if strings.Compare(candidate.Owner, `10.0.0.9:2375`) != 0 {
				t.Fatalf("远程归属错误: %+v", candidate)
			}
		}
	}
	if !found {
		t.Fatal("DetectEngines 未包含纳管的远程引擎")
	}
}

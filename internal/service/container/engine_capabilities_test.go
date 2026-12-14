// engine_capabilities_test.go 能力矩阵静态规则。
package container

import (
	"testing"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
)

func TestEngineFeaturesDocker(t *testing.T) {
	features := engineFeatures(settingsdata.KindDocker)
	for _, key := range []string{
		containerdata.CapContainerUpdate, containerdata.CapContainerPause,
		containerdata.CapContainerKill, containerdata.CapImageBuild,
		containerdata.CapDaemonConfig, containerdata.CapNetworkCRUD,
		containerdata.CapCompose,
	} {
		if !features[key].Enabled {
			t.Errorf("Docker 能力 %s 应为可用，实际 %+v", key, features[key])
		}
	}
	if features[containerdata.CapContainerSnapshot].Enabled {
		t.Errorf("Docker 不应开放 LXC 快照能力")
	}
}

func TestEngineFeaturesNerdctl(t *testing.T) {
	features := engineFeatures(settingsdata.KindNerdctl)
	for _, key := range []string{
		containerdata.CapContainerUpdate, containerdata.CapContainerPause,
		containerdata.CapContainerKill, containerdata.CapContainerHealth,
		containerdata.CapContainerEvents, containerdata.CapContainerFiles,
		containerdata.CapImageBuild, containerdata.CapImageImportExport,
		containerdata.CapImageSync, containerdata.CapCompose,
		containerdata.CapNetworkCRUD, containerdata.CapVolumeCRUD,
	} {
		if !features[key].Enabled {
			t.Errorf("nerdctl 能力 %s 应为可用，实际 %+v", key, features[key])
		}
	}
	for _, key := range []string{
		containerdata.CapDaemonConfig, containerdata.CapDaemonRestart,
		containerdata.CapMirrorConfig,
	} {
		if features[key].Enabled {
			t.Errorf("nerdctl 能力 %s 应降级，实际 %+v", key, features[key])
		}
		if features[key].Reason == `` {
			t.Errorf("nerdctl 能力 %s 缺少降级原因", key)
		}
	}
}

func TestEngineFeaturesLXC(t *testing.T) {
	features := engineFeatures(settingsdata.KindLXC)
	for _, key := range []string{
		containerdata.CapContainerSnapshot, containerdata.CapContainerDisk,
		containerdata.CapContainerStartup, containerdata.CapContainerBind,
		containerdata.CapContainerArchive, containerdata.CapContainerPause,
	} {
		if !features[key].Enabled {
			t.Errorf("LXC 能力 %s 应为可用，实际 %+v", key, features[key])
		}
	}
	for _, key := range []string{
		containerdata.CapContainerUpdate, containerdata.CapImageBuild,
		containerdata.CapCompose, containerdata.CapNetworkCRUD,
		containerdata.CapVolumeCRUD,
	} {
		if features[key].Enabled {
			t.Errorf("LXC 能力 %s 应不可用，实际 %+v", key, features[key])
		}
	}
}

package systemcheck

import "testing"

func TestCollectCountsAndHealthy(t *testing.T) {
	mounts := []mountEntry{
		{Device: `/dev/vda1`, Source: `/dev/vda1`, Path: `/`, FSType: `ext4`},
	}
	p := fixedStatfs(fakeProbe(mounts), &fsStat{
		BlockSize: 1024, Blocks: 20 * 1024 * 1024, BlocksFree: 10 * 1024 * 1024, BlocksAvail: 10 * 1024 * 1024,
		Files: 1000, FilesFree: 900,
	})
	p = withFstab(p, `UUID=root / ext4 defaults 0 1
`)
	// fstab 缺失 /data 的判定在下面单独覆盖，这里只验「一切正常」的组合
	report := collect(p, &FirewallStatus{Backend: `firewalld`, Available: true, Enabled: true, Running: true, Supported: true})
	if report.Error != 0 || report.Warning != 0 || !report.Healthy {
		t.Fatalf(`全部正常时应 healthy，实际 error=%d warning=%d items=%+v`, report.Error, report.Warning, report.Items)
	}
	if report.CollectedAt == 0 {
		t.Fatal(`采集时间未填充`)
	}
}

func TestCollectUnhealthyOnMissingFstabEntry(t *testing.T) {
	mounts := []mountEntry{
		{Device: `/dev/vda1`, Source: `/dev/vda1`, Path: `/`, FSType: `ext4`},
		{Device: `/dev/vdb1`, Source: `/dev/vdb1`, Path: `/data`, FSType: `xfs`},
	}
	p := fixedStatfs(fakeProbe(mounts), &fsStat{
		BlockSize: 1024, Blocks: 20 * 1024 * 1024, BlocksFree: 10 * 1024 * 1024, BlocksAvail: 10 * 1024 * 1024,
		Files: 1000, FilesFree: 900,
	})
	p = withFstab(p, `UUID=root / ext4 defaults 0 1
`)
	report := collect(p, &FirewallStatus{Backend: `ufw`, Available: true, Enabled: false})
	if report.Healthy {
		t.Fatal(`挂了数据盘却漏配 fstab、防火墙又没开，不应判定通过`)
	}
	if report.Warning < 2 {
		t.Fatalf(`期望至少 2 条 warning（防火墙 + /data），实际 %d`, report.Warning)
	}
	// error 级别的项必须排在最前
	for i := 1; i < len(report.Items); i++ {
		if levelWeight[report.Items[i-1].Level] > levelWeight[report.Items[i].Level] {
			t.Fatalf(`体检项未按级别排序: %+v`, report.Items)
		}
	}
}

func TestCollectUnsupportedPlatform(t *testing.T) {
	p := fakeProbe(nil)
	p.IsLinux = func() bool { return false }
	report := collect(p, nil)
	if !report.Unsupported {
		t.Fatal(`非 Linux 平台应标记 unsupported`)
	}
	if report.Healthy {
		t.Fatal(`降级报告不应判定为通过（无法确认状态）`)
	}
}

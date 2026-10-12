package assetpack

import (
	"encoding/json"
	"path/filepath"
	"testing"

	assetpackmodel "cnb.cool/liumou_site/Panel/GoPanel/internal/model/assetpack"
	certmodel "cnb.cool/liumou_site/Panel/GoPanel/internal/model/certificate"
	proxymodel "cnb.cool/liumou_site/Panel/GoPanel/internal/model/proxy"
	upstreammodel "cnb.cool/liumou_site/Panel/GoPanel/internal/model/upstream"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/config"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/store"
)

// newPackEnv 打开内存 SQLite 并完成全量迁移。
func newPackEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "pack.db")})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	store.SetDefault(db)
	if err := store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
}

// TestExportImportRoundTrip 验证导出→导入幂等与引用校验。
func TestExportImportRoundTrip(t *testing.T) {
	newPackEnv(t)
	db, _ := store.GetDB()
	svc := New()
	// 造一个证书 + 上游 + 引用证书的站点
	cert := &certmodel.Certificate{Name: "cert-a", Domains: "a.example.com"}
	if err := db.Create(cert).Error; err != nil {
		t.Fatalf("建证书失败: %v", err)
	}
	node := &upstreammodel.Node{Name: "node-1", Address: "127.0.0.1", Port: 8080}
	if err := db.Create(node).Error; err != nil {
		t.Fatalf("建节点失败: %v", err)
	}
	up := &upstreammodel.Upstream{Name: "up-1"}
	if err := db.Create(up).Error; err != nil {
		t.Fatalf("建上游失败: %v", err)
	}
	site := &proxymodel.ReverseProxy{Name: "site-1", Domain: "a.example.com", SslCertUuid: cert.Uuid}
	if err := db.Create(site).Error; err != nil {
		t.Fatalf("建站失败: %v", err)
	}

	pkg, err := svc.Export()
	if err != nil {
		t.Fatalf("导出失败: %v", err)
	}
	// 校验应通过
	report, err := svc.Validate(pkg)
	if err != nil || !report.Ok {
		t.Fatalf("校验异常: %v ok=%v", err, report)
	}
	// 再导入（不覆盖）：全部已存在 → 跳过，无新增
	rep2, err := svc.Import(pkg, nil)
	if err != nil || !rep2.Ok {
		t.Fatalf("幂等导入失败: %v", err)
	}
	if s := findStat(rep2, "reverse_proxy"); s == nil || s.Created != 0 || s.Skipped != 1 {
		t.Fatalf("重复导入应跳过站点，得到 %+v", s)
	}
	// 覆盖导入：站点应被更新
	rep3, err := svc.Import(pkg, &assetpackmodel.ImportOptions{Overwrite: true})
	if err != nil {
		t.Fatalf("覆盖导入失败: %v", err)
	}
	if s := findStat(rep3, "reverse_proxy"); s == nil || s.Updated != 1 {
		t.Fatalf("覆盖导入应更新站点，得到 %+v", s)
	}
}

// TestMissingReference 引用缺失时校验失败。
func TestMissingReference(t *testing.T) {
	newPackEnv(t)
	svc := New()
	raw := `{"kind":"gopanel-asset-package","version":1,"assets":{
		"reverse_proxy":[{"name":"x","domain":"x.com","ssl_cert_uuid":"0192a3b4-c5d6-7000-8000-000000000000"}]}}`
	pkg := &assetpackmodel.Package{}
	if err := json.Unmarshal([]byte(raw), pkg); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	report, err := svc.Validate(pkg)
	if err != nil {
		t.Fatalf("校验执行失败: %v", err)
	}
	if report.Ok || len(report.Issues) != 1 {
		t.Fatalf("应报告 1 个引用缺失，得到 %+v", report)
	}
}

// store_installed_db_detect_test.go 存量安装记录（databases 列为空）按
// ident 兜底识别面板建库记录的单测：登记清单优先、归一化匹配、描述 /
// 删除标记过滤、实例名与账号名补齐。
package service

import (
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/model/database"
	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// seedStoreDBDetectFixture 植入实例 / 账号 / 库记录（含不应命中的诱饵）。
func seedStoreDBDetectFixture(t *testing.T) {
	t.Helper()
	dbx, err := store.GetDB()
	if err != nil {
		t.Fatalf("获取数据库句柄失败: %v", err)
	}
	instances := []*database.Database{
		{Uuid: `inst-pg-1`, Name: `本机 PostgreSQL (dns-go)`, Type: `postgresql`, From: `host`},
		{Uuid: `inst-my-1`, Name: `本机 MySQL`, Type: `mysql`, From: `host`},
	}
	for _, inst := range instances {
		if err := dbx.Create(inst).Error; err != nil {
			t.Fatalf("植入实例失败: %v", err)
		}
	}
	users := []*database.DatabaseUser{
		{Uuid: `user-pg-1`, Type: `postgresql`, InstanceUuid: `inst-pg-1`, Username: `dnsgo_test`, Host: `localhost`},
		{Uuid: `user-my-1`, Type: `mysql`, InstanceUuid: `inst-my-1`, Username: `ftpgo_test`, Host: `%`},
	}
	for _, u := range users {
		if err := dbx.Create(u).Error; err != nil {
			t.Fatalf("植入账号失败: %v", err)
		}
	}
	pgs := []*database.DatabasePostgresql{
		// 命中：dns-go 的面板建库（与 ident 归一化后一致）
		{Uuid: `db-dns`, Name: `dns_go`, InstanceUuid: `inst-pg-1`, UserUuid: `user-pg-1`, Description: storeDBCreatedDesc},
		// 诱饵：描述相同但库名不同
		{Uuid: `db-other`, Name: `other_app`, InstanceUuid: `inst-pg-1`, UserUuid: `user-pg-1`, Description: storeDBCreatedDesc},
		// 诱饵：库名相近但非面板建库
		{Uuid: `db-manual`, Name: `dns_manual`, InstanceUuid: `inst-pg-1`, UserUuid: `user-pg-1`, Description: `手工创建`},
		// 诱饵：已软删
		{Uuid: `db-deleted`, Name: `dns_old`, InstanceUuid: `inst-pg-1`, UserUuid: `user-pg-1`, Description: storeDBCreatedDesc, IsDelete: true},
	}
	for _, row := range pgs {
		if err := dbx.Create(row).Error; err != nil {
			t.Fatalf("植入 PG 库记录失败: %v", err)
		}
	}
	mys := []*database.DatabaseMysql{
		// 命中：ftpgo ↔ ftp-go（跨 - / _ 归一化）
		{Uuid: `db-ftp`, Name: `ftpgo`, InstanceUuid: `inst-my-1`, UserUuid: `user-my-1`, Description: storeDBCreatedDesc},
	}
	for _, row := range mys {
		if err := dbx.Create(row).Error; err != nil {
			t.Fatalf("植入 MySQL 库记录失败: %v", err)
		}
	}
}

// TestResolveStoreInstalledDBLinks 登记清单优先；空清单按 ident 兜底识别。
func TestResolveStoreInstalledDBLinks(t *testing.T) {
	newStoreTestEnv(t)
	seedStoreDBDetectFixture(t)

	t.Run(`登记清单优先`, func(t *testing.T) {
		installed := &storedata.Installed{
			Ident: `dns-go`,
			Databases: storedata.MarshalInstalledDBLinks([]*storedata.InstalledDBLink{
				{Name: `custom_db`, InstanceUuid: `inst-x`, DBUuid: `db-x`, UserUuid: `user-x`},
			}),
		}
		links := resolveStoreInstalledDBLinks(installed)
		if len(links) != 1 || strings.Compare(links[0].Name, `custom_db`) != 0 {
			t.Fatalf("应原样返回登记清单: %+v", links)
		}
	})

	t.Run(`空清单兜底识别`, func(t *testing.T) {
		links := resolveStoreInstalledDBLinks(&storedata.Installed{Ident: `dns-go`})
		if len(links) != 1 {
			t.Fatalf("应只命中 dns_go 一个库（诱饵须排除）: %+v", links)
		}
		link := links[0]
		if strings.Compare(link.Name, `dns_go`) != 0 || strings.Compare(link.DBUuid, `db-dns`) != 0 || strings.Compare(link.UserUuid, `user-pg-1`) != 0 {
			t.Fatalf("库记录识别有误: %+v", link)
		}
		if strings.Compare(link.InstanceUuid, `inst-pg-1`) != 0 || strings.Compare(link.InstanceName, `本机 PostgreSQL (dns-go)`) != 0 || strings.Compare(link.Type, `postgresql`) != 0 {
			t.Fatalf("实例信息补齐有误: %+v", link)
		}
		if strings.Compare(link.Username, `dnsgo_test`) != 0 {
			t.Fatalf("专属账号名补齐有误: %+v", link)
		}
	})

	t.Run(`ident 归一化匹配`, func(t *testing.T) {
		links := resolveStoreInstalledDBLinks(&storedata.Installed{Ident: `ftp-go`})
		if len(links) != 1 || strings.Compare(links[0].Name, `ftpgo`) != 0 || strings.Compare(links[0].InstanceName, `本机 MySQL`) != 0 {
			t.Fatalf("应按归一化命中 ftpgo 库: %+v", links)
		}
	})

	t.Run(`无匹配返回空`, func(t *testing.T) {
		if links := resolveStoreInstalledDBLinks(&storedata.Installed{Ident: `no-such-app`}); links != nil {
			t.Fatalf("不应命中任何库: %+v", links)
		}
	})

	t.Run(`空标识与空记录返回空`, func(t *testing.T) {
		if links := resolveStoreInstalledDBLinks(&storedata.Installed{}); links != nil {
			t.Fatalf("空标识不应探测: %+v", links)
		}
		if links := resolveStoreInstalledDBLinks(nil); links != nil {
			t.Fatalf("空记录不应探测: %+v", links)
		}
	})
}

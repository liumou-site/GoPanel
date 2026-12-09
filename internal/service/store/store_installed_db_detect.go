// store_installed_db_detect.go 卸载预览 / 清理时的应用关联数据库识别。
//
// 首选安装时登记的 store_installed.databases 清单（2026-11-12 起的安装
// 链路会写入）；存量记录（更早安装、或由未带登记逻辑的旧二进制执行的
// 安装）该列为空，会把关联库判成“无”并禁用“同步删除关联数据库”勾选。
// 此时按 ident 兜底识别：只匹配面板建库时写入统一描述「商店应用关联创建」
// 且未删除的库记录（库名与 ident 归一化后一致，dns-go ↔ dns_go），
// 识别结果仅供预览展示与按 UUID 精准删除，不回写安装记录。
package service

import (
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/model/database"
	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// storeDBCreatedDesc 商店应用建库时写入的统一描述
// （与 internal/service/database 建库记录处的字面量保持一致）。
const storeDBCreatedDesc = `商店应用关联创建`

// normalizeStoreDBIdent 库名 / 标识归一化：小写并去掉 - 与 _
// （dns-go ↔ dns_go、password-reset-monitor ↔ passwordreset_monitor）。
func normalizeStoreDBIdent(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.NewReplacer(`-`, ``, `_`, ``).Replace(s)
}

// resolveStoreInstalledDBLinks 卸载用的关联库清单：登记清单优先；
// 清单为空且记录存在时按 ident 兜底探测面板建库记录（纯只读）。
func resolveStoreInstalledDBLinks(installed *storedata.Installed) []*storedata.InstalledDBLink {
	if installed == nil {
		return nil
	}
	links := storedata.ParseInstalledDBLinks(installed.Databases)
	if len(links) > 0 || strings.Compare(strings.TrimSpace(installed.Ident), ``) == 0 {
		return links
	}
	return detectStoreInstalledDBLinks(installed.Ident)
}

// detectStoreInstalledDBLinks 按 ident 探测面板为应用创建的库记录。
// 只查 MySQL / MariaDB 与 PostgreSQL 两张库表（Redis 等只确认连通不建库；
// MongoDB 商店链路不建库），逐条补齐实例名与专属账号名。
func detectStoreInstalledDBLinks(ident string) []*storedata.InstalledDBLink {
	want := normalizeStoreDBIdent(ident)
	if strings.Compare(want, ``) == 0 {
		return nil
	}
	dbx, err := store.GetDB()
	if err != nil {
		return nil
	}
	type dbRow struct {
		Uuid         string
		Name         string
		InstanceUuid string
		UserUuid     string
	}
	var rows []dbRow
	var pgs []database.DatabasePostgresql
	if err := dbx.Where(`is_delete = ? AND description = ?`, false, storeDBCreatedDesc).Find(&pgs).Error; err == nil {
		for _, r := range pgs {
			rows = append(rows, dbRow{Uuid: r.Uuid, Name: r.Name, InstanceUuid: r.InstanceUuid, UserUuid: r.UserUuid})
		}
	}
	var mys []database.DatabaseMysql
	if err := dbx.Where(`is_delete = ? AND description = ?`, false, storeDBCreatedDesc).Find(&mys).Error; err == nil {
		for _, r := range mys {
			rows = append(rows, dbRow{Uuid: r.Uuid, Name: r.Name, InstanceUuid: r.InstanceUuid, UserUuid: r.UserUuid})
		}
	}
	var links []*storedata.InstalledDBLink
	seen := make(map[string]bool, len(rows))
	for _, row := range rows {
		if strings.Compare(row.Uuid, ``) == 0 || seen[row.Uuid] || strings.Compare(normalizeStoreDBIdent(row.Name), want) != 0 {
			continue
		}
		seen[row.Uuid] = true
		link := &storedata.InstalledDBLink{
			Name:         row.Name,
			InstanceUuid: row.InstanceUuid,
			DBUuid:       row.Uuid,
			UserUuid:     row.UserUuid,
		}
		var inst database.Database
		if err := dbx.First(&inst, `uuid = ?`, row.InstanceUuid).Error; err == nil {
			link.InstanceName = inst.Name
			link.Type = inst.Type
		}
		if strings.Compare(row.UserUuid, ``) != 0 {
			var user database.DatabaseUser
			if err := dbx.First(&user, `uuid = ?`, row.UserUuid).Error; err == nil {
				link.Username = user.Username
			}
		}
		links = append(links, link)
	}
	return links
}

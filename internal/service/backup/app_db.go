// app_db.go 应用关联库发现：从 .env（或安装 Vars）解析 DB_* 连接变量，
// 按（端口, 类型）匹配「数据库管理」实例记录。
//
// 仅识别默认绑定名（DB_HOST / DB_PORT / DB_NAME）——这是单组 [database]
// 声明的主流形态；多组自定义绑定名无法在无应用描述上下文时可靠还原，
// 未匹配到实例时跳过该库并在记录 message 标注告警，不阻断整体备份。
package backup

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	databasemodel "cnb.cool/liumou178/GoPanel/internal/model/database"
	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	dbrepo "cnb.cool/liumou178/GoPanel/internal/repository/database"
)

// parseAppEnv 解析 .env / Vars 文本为键值表。
func parseAppEnv(content string) map[string]string {
	vars := make(map[string]string, 16)
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if strings.Compare(line, ``) == 0 || strings.HasPrefix(line, `#`) {
			continue
		}
		key, value, ok := strings.Cut(line, `=`)
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if strings.Compare(key, ``) != 0 {
			vars[key] = value
		}
	}
	return vars
}

// readAppEnvVars 读取应用的连接变量：优先 .env 文件，回退安装记录 Vars。
func readAppEnvVars(m *storedata.Installed) map[string]string {
	if strings.Compare(m.EnvFile, ``) != 0 {
		if data, err := os.ReadFile(m.EnvFile); err == nil { // #nosec G304 -- 安装记录内登记的 env 路径
			return parseAppEnv(string(data))
		}
	}
	if data, err := os.ReadFile(filepath.Join(m.WorkDir, `.env`)); err == nil { // #nosec G304 -- 工作目录固定文件
		return parseAppEnv(string(data))
	}
	return parseAppEnv(m.Vars)
}

// detectAppDatabases 发现应用关联的可备份库（SQL 类 + Redis；MongoDB 未关联支持）。
// 未识别 / 未匹配到实例返回空切片（调用方在 message 标注）。
func (s *Service) detectAppDatabases(m *storedata.Installed) ([]*databasemodel.Database, string, error) {
	vars := readAppEnvVars(m)
	port, _ := strconv.Atoi(strings.TrimSpace(vars[`DB_PORT`]))
	name := strings.TrimSpace(vars[`DB_NAME`])
	host := strings.TrimSpace(vars[`DB_HOST`])
	if port <= 0 || strings.Compare(name, ``) == 0 {
		return nil, ``, nil
	}
	if isRemoteDBHost(host) {
		return nil, ``, nil
	}
	instances, err := dbrepo.New().ListAll(``)
	if err != nil {
		return nil, ``, err
	}
	matched := make([]*databasemodel.Database, 0, 1)
	for _, item := range instances {
		if int(item.Port) != port || !dumpSupported(item.Type) {
			continue
		}
		matched = append(matched, item)
	}
	return matched, name, nil
}

// isRemoteDBHost 判断 DB_HOST 是否指向外部数据库（非本机注入形态）：
// 本机关联注入的是 127.0.0.1 / localhost / host.docker.internal，其余视为远程。
func isRemoteDBHost(host string) bool {
	switch host {
	case ``, `127.0.0.1`, `localhost`, `host.docker.internal`, `::1`:
		return false
	}
	return true
}

// dumpSupported 实例类型是否有 dump 引擎（与 database.DumpToFile 支持面一致）。
func dumpSupported(typ string) bool {
	switch databasemodel.NormalizeType(typ) {
	case databasemodel.TypeMySQL, databasemodel.TypePostgresql, databasemodel.TypeRedis, databasemodel.TypeMongodb:
		return true
	}
	return false
}

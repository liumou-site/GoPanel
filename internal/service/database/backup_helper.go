// backup_helper.go 数据库备份的通用辅助：Mongo 临时配置文件生成、
// 备份文件压缩与落盘、容器内路径清理。
package database

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func mongoConfigData(username, password, host string, port uint) []byte {
	endpoint := net.JoinHostPort(host, strconv.Itoa(int(port)))
	uri := `mongodb://` + endpoint
	if strings.Compare(username, ``) != 0 {
		uri = `mongodb://` + url.UserPassword(username, password).String() + `@` + endpoint
	}
	raw, err := json.Marshal(map[string]string{`uri`: uri})
	if err != nil {
		return []byte(`{}`)
	}
	return raw
}

// writeMongoConfigFile 把连接配置写到宿主机临时文件（0600），返回路径。
func writeMongoConfigFile(username, password, host string, port uint) (string, error) {
	f, err := os.CreateTemp(``, `gopanel-mongo-*.json`)
	if err != nil {
		return ``, err
	}
	if _, err := f.Write(mongoConfigData(username, password, host, port)); err != nil {
		_ = f.Close()
		_ = os.Remove(f.Name())
		return ``, err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(f.Name())
		return ``, err
	}
	return f.Name(), nil
}

// removeInContainer 删除容器内临时文件（尽力而为，失败仅影响残留清理）。
func removeInContainer(container, endpoint, path string) {
	_, _, _ = execInContainer(context.Background(), &execParams{Container: container, Endpoint: endpoint, Cmd: []string{`rm`, `-f`, path}})
}

// gzipBytes 进程内 gzip 压缩（本地容器 dump 输出使用）。
// 写入/关闭失败必须上抛：静默截断会产生无法解压的损坏备份文件。
func gzipBytes(raw []byte) ([]byte, error) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(raw); err != nil {
		_ = gz.Close()
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// writeBackupFile 写备份文件。
func writeBackupFile(path string, data []byte) (string, error) {
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return ``, err
	}
	return filepath.Base(path), nil
}

// List 列出实例备份文件。

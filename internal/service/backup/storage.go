// storage.go 备份产物存储抽象：本地磁盘与 S3 兼容对象存储统一接口。
//
// key 为相对备份账号根路径的「/」分隔路径（如 app/redis/redis_20260101.tar.gz），
// 各实现自行拼接前缀（本地为 RootPath 目录、S3 为 RootPath key 前缀）。
package backup

import (
	"context"
	"path"
	"strings"

	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"
	"cnb.cool/liumou178/GoPanel/internal/secret"
)

// Storage 备份产物存储接口。
type Storage interface {
	// Put 上传本地文件到 key
	Put(ctx context.Context, localPath, key string) error
	// Get 下载 key 到本地文件
	Get(ctx context.Context, key, localPath string) error
	// Delete 删除 key
	Delete(ctx context.Context, key string) error
	// Exists 判断 key 是否存在
	Exists(ctx context.Context, key string) (bool, error)
	// Size 查询 key 的大小（字节）
	Size(ctx context.Context, key string) (int64, error)
}

// Prober 连通性探测（账号「测试连通性」用，可选实现）。
type Prober interface {
	Probe(ctx context.Context) error
}

// objectKey 备份对象在账号内的相对 key。
func objectKey(targetType, targetName, fileName string) string {
	return path.Join(targetType, safeDirName(targetName), fileName)
}

// NewStorage 按账号构建存储客户端（凭据解密在此收口，密钥不落日志）。
func NewStorage(acc *backupdata.BackupAccount) (Storage, error) {
	if acc.IsLocal() {
		return &localStorage{root: localAccountRoot(acc.RootPath)}, nil
	}
	access, err := secret.Decrypt(acc.AccessKey, secret.ContextBackupCredential)
	if err != nil {
		return nil, err
	}
	secretK, err := secret.Decrypt(acc.SecretKey, secret.ContextBackupCredential)
	if err != nil {
		return nil, err
	}
	return newS3Storage(s3StorageParams{
		Endpoint: acc.Endpoint, Region: acc.Region, Bucket: acc.Bucket,
		RootPath: acc.RootPath, AccessKey: access, SecretKey: secretK, PathStyle: acc.PathStyle,
	})
}

// localAccountRoot 本地账号的落盘根目录（未配置时回退默认备份根）。
func localAccountRoot(rootPath string) string {
	if p := trimSlash(rootPath); strings.Compare(p, ``) != 0 {
		return p
	}
	return backupRoot()
}

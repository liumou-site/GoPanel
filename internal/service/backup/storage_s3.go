// storage_s3.go S3 兼容对象存储实现（minio-go，覆盖 S3 / MinIO / COS / OSS）。
//
// Endpoint 支持带 scheme（http:// / https://）或不带（默认 https，:80 视为 http）。
// MinIO / 自建网关通常需 path-style 寻址，由账号配置项控制。
package backup

import (
	"context"
	"errors"
	"path"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// s3Storage S3 兼容存储。
type s3Storage struct {
	client *minio.Client
	bucket string
	prefix string // RootPath 前缀（空 = 根）
}

// s3StorageParams S3 客户端构建参数（聚合以满足 ≤4 参数规范）。
type s3StorageParams struct {
	Endpoint  string
	Region    string
	Bucket    string
	RootPath  string
	AccessKey string
	SecretKey string
	PathStyle bool
}

// newS3Storage 构建 S3 客户端。
func newS3Storage(p s3StorageParams) (*s3Storage, error) {
	ep, secure := splitEndpoint(p.Endpoint)
	client, err := minio.New(ep, &minio.Options{
		Creds:        credentials.NewStaticV4(p.AccessKey, p.SecretKey, ``),
		Secure:       secure,
		Region:       p.Region,
		BucketLookup: bucketLookup(p.PathStyle),
	})
	if err != nil {
		return nil, err
	}
	return &s3Storage{client: client, bucket: p.Bucket, prefix: trimSlash(p.RootPath)}, nil
}

// bucketLookup 寻址方式：path-style 或自动（云厂商虚拟主机式）。
func bucketLookup(pathStyle bool) minio.BucketLookupType {
	if pathStyle {
		return minio.BucketLookupPath
	}
	return minio.BucketLookupAuto
}

// splitEndpoint 拆出主机端口与是否 https。
func splitEndpoint(endpoint string) (string, bool) {
	ep := strings.TrimSpace(endpoint)
	switch {
	case strings.HasPrefix(ep, `https://`):
		return strings.TrimSuffix(strings.TrimPrefix(ep, `https://`), `/`), true
	case strings.HasPrefix(ep, `http://`):
		return strings.TrimSuffix(strings.TrimPrefix(ep, `http://`), `/`), false
	case strings.HasSuffix(ep, `:80`):
		return ep, false
	default:
		return strings.TrimSuffix(ep, `/`), true
	}
}

// object key → 完整对象名（拼接账号根前缀）。
func (s *s3Storage) object(key string) string {
	return path.Join(s.prefix, key)
}

// Put 上传本地文件。
func (s *s3Storage) Put(ctx context.Context, localPath, key string) error {
	_, err := s.client.FPutObject(ctx, s.bucket, s.object(key), localPath,
		minio.PutObjectOptions{ContentType: `application/octet-stream`})
	return err
}

// Get 下载对象到本地文件。
func (s *s3Storage) Get(ctx context.Context, key, localPath string) error {
	return s.client.FGetObject(ctx, s.bucket, s.object(key), localPath, minio.GetObjectOptions{})
}

// Delete 删除对象（对象不存在不报错）。
func (s *s3Storage) Delete(ctx context.Context, key string) error {
	err := s.client.RemoveObject(ctx, s.bucket, s.object(key), minio.RemoveObjectOptions{})
	if s3IsNotExist(err) {
		return nil
	}
	return err
}

// Exists 判断对象是否存在。
func (s *s3Storage) Exists(ctx context.Context, key string) (bool, error) {
	_, err := s.client.StatObject(ctx, s.bucket, s.object(key), minio.StatObjectOptions{})
	if err == nil {
		return true, nil
	}
	if s3IsNotExist(err) {
		return false, nil
	}
	return false, err
}

// Size 查询对象大小。
func (s *s3Storage) Size(ctx context.Context, key string) (int64, error) {
	info, err := s.client.StatObject(ctx, s.bucket, s.object(key), minio.StatObjectOptions{})
	if err != nil {
		return 0, err
	}
	return info.Size, nil
}

// Probe 连通性：Bucket 可访问。
func (s *s3Storage) Probe(ctx context.Context) error {
	exists, err := s.client.BucketExists(ctx, s.bucket)
	if err != nil {
		return err
	}
	if !exists {
		return errors.New(`bucket 不存在或无访问权限`)
	}
	return nil
}

// s3IsNotExist 判断是否为对象不存在类错误。
func s3IsNotExist(err error) bool {
	if err == nil {
		return false
	}
	resp := minio.ToErrorResponse(err)
	return strings.Compare(resp.Code, `NoSuchKey`) == 0 || strings.Compare(resp.Code, `NoSuchBucket`) == 0 || resp.StatusCode == 404
}

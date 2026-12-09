// store_offline_archive.go 离线安装主应用包的归档有效性校验：
//   - docker：解析 `docker save` 导出的镜像归档（manifest.json + repositories），
//     返回归档内已打标签的镜像引用清单（凭此在安装加载后核对 compose 引用）；
//   - binary：列出 .tar.gz 压缩包条目，拒绝路径穿越，并核对声明的 binary_path
//     确实在包内（校验通过才会进入安装向导）。
package service

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

// storeOfflineManifestItem manifest.json 的单条镜像记录（RepoTags 可能为空，
// 之后再按 RepoDigests 兜底；本结构只取校验需要的最小字段）
type storeOfflineManifestItem struct {
	RepoTags    []string `json:"RepoTags"`
	RepoDigests []string `json:"RepoDigests"`
}

// storeOfflineInspectDockerArchive 校验 docker 镜像归档并返回镜像引用清单。
// 校验点：归档可读、包含 manifest.json 与 repositories（docker save 的成对
// 产物，缺 repositories 作警告不阻断）、镜像清单可解析且非空。
// archiveName 为上传时的原始文件名：归档暂存阶段临时文件不带扩展名，压缩格式
// 只能按原始文件名判断（gzip 压缩的归档需先解压再读 tar 流）。
// 返回值：images 为归档内镜像引用（RepoTags 优先，缺失按 RepoDigests 兜底，
// 去重保留声明顺序）；warning 为可忽略的提示（如缺少 repositories、全部镜像
// 未打标签）。
func storeOfflineInspectDockerArchive(archivePath, archiveName, ident string) ([]string, string, error) {
	f, err := os.Open(archivePath) // #nosec G304 -- archivePath 为上传归档在面板暂存目录的服务端文件名
	if err != nil {
		return nil, ``, fmt.Errorf(`读取镜像归档失败: %v`, err)
	}
	defer func() { _ = f.Close() }()

	var reader io.Reader = f
	if isStoreOfflineGzipName(archiveName) {
		gz, gzErr := gzip.NewReader(f)
		if gzErr != nil {
			return nil, ``, fmt.Errorf(`解压镜像归档失败: %v`, gzErr)
		}
		defer func() { _ = gz.Close() }()
		reader = gz
	}
	tr := tar.NewReader(reader)
	var manifestData []byte
	hasRepositories := false
	for {
		hdr, nextErr := tr.Next()
		if nextErr == io.EOF {
			break
		}
		if nextErr != nil {
			return nil, ``, fmt.Errorf(`读取归档内容失败: %v`, nextErr)
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		name := strings.TrimPrefix(strings.TrimSuffix(strings.ReplaceAll(hdr.Name, `\`, `/`), `/`), `./`)
		switch name {
		case `manifest.json`:
			if manifestData == nil {
				data, readErr := io.ReadAll(io.LimitReader(tr, 16<<20))
				if readErr != nil {
					return nil, ``, fmt.Errorf(`读取 manifest.json 失败: %v`, readErr)
				}
				manifestData = data
			}
		case `repositories`:
			hasRepositories = true
		}
	}
	if manifestData == nil {
		return nil, ``, fmt.Errorf(`不是有效的 Docker 镜像归档（缺少 manifest.json）。请用 docker save -o <归档> <镜像> 导出一份完整镜像归档后重新上传`)
	}
	var items []storeOfflineManifestItem
	if err := json.Unmarshal(manifestData, &items); err != nil {
		return nil, ``, fmt.Errorf(`manifest.json 解析失败: %v`, err)
	}
	images := make([]string, 0, len(items))
	seen := map[string]bool{}
	for _, item := range items {
		refs := item.RepoTags
		if len(refs) == 0 {
			refs = item.RepoDigests
		}
		for _, ref := range refs {
			ref = strings.TrimSpace(ref)
			if strings.Compare(ref, ``) == 0 || seen[ref] {
				continue
			}
			seen[ref] = true
			images = append(images, ref)
		}
	}
	if len(images) == 0 {
		return nil, ``, fmt.Errorf(`镜像归档未包含任何已打标签的镜像（manifest.json 为空）。请重新导出：docker save -o <归档> <镜像名:标签>`)
	}
	warning := ``
	if !hasRepositories {
		warning = `镜像归档缺少 repositories 文件（可能来自 docker save 之外的工具），若安装时加载失败请用 docker save 重新导出`
	}
	_ = ident // 标识仅用于将来报错信息，当前不再需要的占位说明
	return images, warning, nil
}

// storeOfflineListBinaryArchive 列出二进制压缩包的安全条目清单（拒绝路径穿越）。
// 复用解压前的目录安全口径：任何含 ../ 或以 / 开头的条目直接判定为危险归档。
func storeOfflineListBinaryArchive(archivePath string) ([]string, error) {
	f, err := os.Open(archivePath) // #nosec G304 -- archivePath 为上传归档在面板暂存目录的服务端文件名
	if err != nil {
		return nil, fmt.Errorf(`读取压缩包失败: %v`, err)
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf(`不是有效的 gzip 压缩包: %v`, err)
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	entries := make([]string, 0, 32)
	for {
		hdr, nextErr := tr.Next()
		if nextErr == io.EOF {
			break
		}
		if nextErr != nil {
			return nil, fmt.Errorf(`读取压缩包内容失败: %v`, nextErr)
		}
		raw := strings.TrimSpace(hdr.Name)
		if strings.Compare(raw, ``) == 0 {
			continue
		}
		clean := strings.TrimSuffix(strings.TrimPrefix(strings.ReplaceAll(raw, `\`, `/`), `./`), `/`)
		if strings.Compare(clean, ``) == 0 || strings.HasPrefix(clean, `/`) || strings.Contains(clean, `../`) {
			return nil, fmt.Errorf(`压缩包包含危险路径条目（%s），已拒绝。请使用正规发布产物重新打包`, raw)
		}
		entries = append(entries, clean)
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf(`压缩包为空或不是有效的 tar.gz 归档`)
	}
	return entries, nil
}

// storeOfflineEntryExists 判断声明的可执行文件路径是否命中归档条目。
// 兼容带 ./ 前缀与目录尾斜杠的写法；目录条目命中（binary_path 指向目录）
// 视为未命中，由安装步骤的存在性校验兜底报错。
func storeOfflineEntryExists(entries []string, binaryPath string) bool {
	target := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(binaryPath), `./`), `/`)
	if strings.Compare(target, ``) == 0 {
		return false
	}
	for _, entry := range entries {
		if strings.Compare(entry, target) == 0 {
			return true
		}
	}
	return false
}

// image_ref.go 镜像引用解析：把 `docker pull` 的省略写法拆成主机 / 路径 /
// 标签，再按镜像站拼出加速引用。拉取流程本身见 image_pull.go。
//
// 判定规则与 `docker pull` 对 Docker Hub 的省略写法保持一致：
// 首个路径段含 `.` / `:`（或就是 localhost）才是主机，其余都算命名空间。
package container

import "strings"

// dockerHubHost Docker Hub 的官方主机名（显式写出来时按 Hub 处理）
const dockerHubHost = `docker.io`

// dockerHubLibraryNamespace Hub 官方镜像的隐含命名空间（library/nginx）
const dockerHubLibraryNamespace = `library`

// imageRef 拆解后的镜像引用。
type imageRef struct {
	host      string // 仓库主机（空 = Docker Hub 的省略写法）
	path      string // 命名空间与仓库名（`library/nginx`）
	tagDigest string // 标签或摘要的原文（含 `:` / `@` 前缀，空表示缺省 latest）
}

// mirrorImageRef 把镜像引用改写成「经镜像站」的形式；该镜像不走 Docker Hub
// （或引用本身已带镜像站）时返回 false。
//
// 规则与 `docker pull` 对 Hub 的省略写法一致：
//   - `nginx`            → `<镜像站>/library/nginx`（缺省 tag 交给 pull 补 latest）
//   - `nginx:1.27`       → `<镜像站>/library/nginx:1.27`
//   - `library/nginx`    → `<镜像站>/library/nginx`
//   - `nginx@sha256:...` → `<镜像站>/library/nginx@sha256:...`
//   - `docker.io/nginx`  → `<镜像站>/library/nginx`（显式主机名换成镜像站）
//   - `harbor.example.com/app/api` → 不适用（镜像站不为其代理）
func mirrorImageRef(mirror, image string) (string, bool) {
	image = strings.TrimSpace(image)
	mirror = strings.TrimSpace(mirror)
	if strings.Compare(image, ``) == 0 || strings.Compare(mirror, ``) == 0 {
		return ``, false
	}
	// 镜像站以完整 URL 形态存储（https://docker.1panel.live）时，协议头不能
	// 拼进镜像引用 —— `https://host/library/alpine:3.20` 不是合法引用，引擎只会
	// 回一句 invalid reference format。引用里只保留 host[:port]。
	mirror = mirrorRefHost(mirror)
	if strings.Compare(mirror, ``) == 0 {
		return ``, false
	}
	ref, ok := parseImageRef(image)
	if !ok {
		return ``, false
	}
	if strings.Compare(ref.host, ``) != 0 && !isDockerHubHost(ref.host) {
		// 私有仓库 / 其它公共仓库：镜像站不为其代理，直连
		return ``, false
	}
	if !hasNamespace(ref.path) {
		ref.path = dockerHubLibraryNamespace + `/` + ref.path
	}
	return mirror + `/` + ref.path + ref.tagDigest, true
}

// mirrorRefHost 把镜像站地址压成镜像引用里的主机段：
// `https://docker.1panel.live/` → `docker.1panel.live`，裸主机原样返回。
// 全是斜杠等异常形态时返回空串（调用方按「不拼接」处理，宁可直连也不拼出
// 一条引擎看不懂的引用）。
func mirrorRefHost(mirror string) string {
	host := strings.TrimSpace(mirror)
	if idx := strings.Index(host, `://`); idx >= 0 {
		host = host[idx+3:]
	}
	host = strings.TrimRight(host, `/`)
	if cut := strings.IndexAny(host, `/?`); cut >= 0 {
		host = host[:cut]
	}
	if cut := strings.Index(host, `@`); cut >= 0 { // 去掉可能存在的 user[:pass]@
		host = host[cut+1:]
	}
	if strings.Compare(host, ``) == 0 || strings.ContainsAny(host, " \t") || strings.Contains(host, `/`) {
		return ``
	}
	return host
}

// parseImageRef 把镜像引用拆成「主机 / 路径 / 标签或摘要」。
//
// 判定依据是 Docker 的「第一个路径段是否含 . 或 :（或就是 localhost）」规则：
// `registry:5000/a/b` 的第一段是主机，而 `library/nginx` 的第一段只是命名空间。
// 摘要与标签都不参与路径分隔判断 —— `a/b@sha256:...` 里的冒号属于摘要，
// 不写摘要时 `a/b:1.0` 的冒号属于标签，两者都得先切出去再看路径。
func parseImageRef(image string) (imageRef, bool) {
	head, tagDigest := splitImageTagDigest(image)
	segments := strings.Split(head, `/`)
	for _, seg := range segments {
		if strings.Compare(seg, ``) == 0 {
			return imageRef{}, false
		}
	}
	first := segments[0]
	if len(segments) == 1 || !isImageHostSegment(first) {
		return imageRef{path: head, tagDigest: tagDigest}, true
	}
	return imageRef{host: first, path: strings.Join(segments[1:], `/`), tagDigest: tagDigest}, true
}

// splitImageTagDigest 切出标签 / 摘要原文（含前缀符号），并从引用中移除。
func splitImageTagDigest(image string) (head, tagDigest string) {
	if idx := strings.LastIndex(image, `@`); idx > 0 {
		return image[:idx], image[idx:]
	}
	// 冒号只在最后一个路径段里才算标签：`registry:5000/nginx` 的冒号是主机端口
	slash := strings.LastIndex(image, `/`)
	if idx := strings.LastIndex(image, `:`); idx > slash+1 {
		return image[:idx], image[idx:]
	}
	return image, ``
}

// isImageHostSegment 首个路径段是否为主机名（Docker 的判定规则：含 . 或 :，
// 或为大写保留的 localhost）。
func isImageHostSegment(seg string) bool {
	if strings.EqualFold(seg, `localhost`) {
		return true
	}
	return strings.ContainsAny(seg, `.:`)
}

// isDockerHubHost 是否 Docker Hub 的官方主机名（含带端口 / 旧域名的写法）。
func isDockerHubHost(host string) bool {
	if idx := strings.Index(host, `:`); idx >= 0 {
		host = host[:idx]
	}
	switch strings.ToLower(host) {
	case dockerHubHost, `index.docker.io`, `registry-1.docker.io`, `registry.docker.io`:
		return true
	default:
		return false
	}
}

// hasNamespace 引用是否已带命名空间（`library/nginx` 中的 library）。
func hasNamespace(rest string) bool {
	return strings.Contains(rest, `/`)
}

// 业务错误码：给「用户看得懂、前端能分支处理」的错误一个稳定编号。
//
// 与 errors.go 的哨兵错误互补，不是替代：
//   - 哨兵（ErrNotFound 等）用于**同进程内**判定「这是哪一类问题」，
//     handler 靠 errors.Is 映射 HTTP 状态码；
//   - 错误码用于**跨进程**（接口返回给前端、日志检索、用户报障），
//     让「创建网络失败」这句话背后有一个可检索、可写进文档的编号。
//
// 编号规则：`<域>.<场景>.<原因>`，全大写下划线分段，域内按需扩展。
// 只为「用户能自救」的错误发码 —— 引擎内部异常统一归到 `.INTERNAL`，
// 不必给每种底层报错编一个号。
package errors

import "strings"

// ErrorCode 业务错误码（字符串形式，前端按前缀分支）。
type ErrorCode string

const (
	// ── 通用 ────────────────────────────────────────────────
	// CodeInternal 未归类的内部错误（引擎报错、IO 失败等兜底）。
	CodeInternal ErrorCode = `GOPANEL.INTERNAL`
	// CodeInvalidInput 入参不合法（面板侧校验已拦下）。
	CodeInvalidInput ErrorCode = `GOPANEL.INVALID_INPUT`

	// ── Docker 网络 ─────────────────────────────────────────
	// CodeDockerIPv6Disabled daemon 未开启 IPv6，建 IPv6 网络无从谈起。
	CodeDockerIPv6Disabled ErrorCode = `DOCKER.NETWORK.IPV6_DISABLED`
	// CodeDockerIPv6PoolExhausted 默认 IPv6 地址池已无可用、互不重叠的网段。
	CodeDockerIPv6PoolExhausted ErrorCode = `DOCKER.NETWORK.IPV6_POOL_EXHAUSTED`
	// CodeDockerSubnetOverlap 子网与已有网络重叠。
	CodeDockerSubnetOverlap ErrorCode = `DOCKER.NETWORK.SUBNET_OVERLAP`
	// CodeDockerSubnetInvalid 子网 / 网关不合法。
	CodeDockerSubnetInvalid ErrorCode = `DOCKER.NETWORK.SUBNET_INVALID`
	// CodeDockerNetworkNameConflict 网络名已存在。
	CodeDockerNetworkNameConflict ErrorCode = `DOCKER.NETWORK.NAME_CONFLICT`
	// CodeDockerNetworkInUse 网络正被容器使用，需先断开。
	CodeDockerNetworkInUse ErrorCode = `DOCKER.NETWORK.IN_USE`
	// CodeDockerNetworkNotFound 网络不存在。
	CodeDockerNetworkNotFound ErrorCode = `DOCKER.NETWORK.NOT_FOUND`
	// CodeDockerNetworkRecreateFailed 网络已删除但重建失败（更新路径专用）。
	CodeDockerNetworkRecreateFailed ErrorCode = `DOCKER.NETWORK.RECREATE_FAILED`
	// CodeDockerDaemonUnavailable Docker 引擎不可用（未运行 / socket 连不上）。
	CodeDockerDaemonUnavailable ErrorCode = `DOCKER.DAEMON.UNAVAILABLE`

	// ── Docker 卷 ───────────────────────────────────────────
	// CodeDockerVolumeNameConflict 卷名已存在。
	CodeDockerVolumeNameConflict ErrorCode = `DOCKER.VOLUME.NAME_CONFLICT`
	// CodeDockerVolumeInUse 卷正被容器引用，需先停止 / 删除容器。
	CodeDockerVolumeInUse ErrorCode = `DOCKER.VOLUME.IN_USE`
	// CodeDockerVolumeNotFound 卷不存在。
	CodeDockerVolumeNotFound ErrorCode = `DOCKER.VOLUME.NOT_FOUND`
	// CodeDockerVolumeDriverUnavailable 卷驱动插件不可用。
	CodeDockerVolumeDriverUnavailable ErrorCode = `DOCKER.VOLUME.DRIVER_UNAVAILABLE`

	// ── Docker 守护进程配置（daemon.json）───────────────────
	// CodeDockerDaemonConfigConflict 配置项互斥：如默认地址池与 bip 同时配置。
	CodeDockerDaemonConfigConflict ErrorCode = `DOCKER.DAEMON_CONFIG.CONFLICT`
	// CodeDockerDaemonConfigInvalid daemon.json 配置值不合法（写错会让 dockerd 起不来）。
	CodeDockerDaemonConfigInvalid ErrorCode = `DOCKER.DAEMON_CONFIG.INVALID`

	// ── Docker 容器 ─────────────────────────────────────────
	// CodeDockerContainerNameConflict 容器名已存在。
	CodeDockerContainerNameConflict ErrorCode = `DOCKER.CONTAINER.NAME_CONFLICT`
	// CodeDockerImageNotFound 镜像本地与仓库都取不到。
	CodeDockerImageNotFound ErrorCode = `DOCKER.IMAGE.NOT_FOUND`

	// ── 站点（反向代理 / 静态网站 / 子网站 / 四层代理）──────
	// CodeSiteTargetMissing 未指定落盘目标，且本机没有可用的 Web 服务。
	CodeSiteTargetMissing ErrorCode = `SITE.TARGET.MISSING`
	// CodeSiteTargetNotInstalled 指定的落盘目标服务未安装。
	CodeSiteTargetNotInstalled ErrorCode = `SITE.TARGET.NOT_INSTALLED`
	// CodeSiteTargetNotRunning 落盘目标服务未运行（写完无处生效）。
	CodeSiteTargetNotRunning ErrorCode = `SITE.TARGET.NOT_RUNNING`
	// CodeSiteTargetNotWritable 落盘目标配置目录不可写。
	CodeSiteTargetNotWritable ErrorCode = `SITE.TARGET.NOT_WRITABLE`
	// CodeSiteRootMissing 静态站点根目录不存在或不是目录。
	CodeSiteRootMissing ErrorCode = `SITE.ROOT.MISSING`
	// CodeSiteRootNotMounted 静态站点根目录未被目标容器挂载，容器无法读取。
	CodeSiteRootNotMounted ErrorCode = `SITE.ROOT.NOT_MOUNTED`
	// CodeSiteCertNotMounted 引用证书的文件目录未被目标容器挂载，容器无法读取证书。
	CodeSiteCertNotMounted ErrorCode = `SITE.CERT.NOT_MOUNTED`
	// CodeSiteUpstreamRequired 反向代理类站点必须绑定一个上游组；上游组承载负载均衡与节点。
	CodeSiteUpstreamRequired ErrorCode = `SITE.UPSTREAM.REQUIRED`
	// CodeSiteUpstreamNoNodes 绑定的上游组没有可用的后端节点（节点绑定为空）。
	CodeSiteUpstreamNoNodes ErrorCode = `SITE.UPSTREAM.NO_NODES`
	// CodeSiteUpstreamUnreachable 容器网关为非 host 网络时，上游节点指向回环地址，容器内不可达。
	CodeSiteUpstreamUnreachable ErrorCode = `SITE.UPSTREAM.UNREACHABLE`
	// CodeSiteSslAutoUnsupported 自动签发（ACME）仅支持 Caddy 目标，nginx/openresty 无法自动申请证书。
	CodeSiteSslAutoUnsupported ErrorCode = `SITE.SSL.AUTO_UNSUPPORTED`
	// CodeSiteSslAutoNoDomain 自动签发需要站点域名（ACME 按域名申请证书），仅监听端口无法签发。
	CodeSiteSslAutoNoDomain ErrorCode = `SITE.SSL.AUTO_NO_DOMAIN`
	// CodeSiteL4Unsupported 目标 Web 服务不具备四层代理能力（缺 stream 上下文 / layer4 模块）。
	CodeSiteL4Unsupported ErrorCode = `SITE.L4.UNSUPPORTED`
	// CodeSiteApplyFailed 站点配置生成、写盘、检查或重载失败。
	CodeSiteApplyFailed ErrorCode = `SITE.APPLY.FAILED`
	// CodeSiteAdvancedInvalid 结构化高级配置不合法（未知能力 / 参数越界 / 引擎不支持 / 语义冲突）。
	CodeSiteAdvancedInvalid ErrorCode = `SITE.ADVANCED.INVALID`
	// CodeSiteSslCertRequired 启用 HTTPS 且未开启自动签发时必须引用面板托管证书。
	CodeSiteSslCertRequired ErrorCode = `SITE.SSL.CERT_REQUIRED`

	// ── 数据库实例 ──────────────────────────────────────────
	// CodeDatabaseContainerNotFound 本机容器实例指向的容器不存在。
	CodeDatabaseContainerNotFound ErrorCode = `DATABASE.CONTAINER.NOT_FOUND`
	// CodeDatabaseContainerNotRunning 本机容器实例指向的容器未运行。
	CodeDatabaseContainerNotRunning ErrorCode = `DATABASE.CONTAINER.NOT_RUNNING`
	// CodeDatabaseUnreachable 连接测试不通过（地址 / 端口 / 凭据有问题）。
	CodeDatabaseUnreachable ErrorCode = `DATABASE.CONN.UNREACHABLE`

	// ── 证书（ACME 自动签发）────────────────────────────────
	// CodeCertDNSAccountRequired 未选择用于 DNS-01 验证的云平台 DNS 账号。
	CodeCertDNSAccountRequired ErrorCode = `CERT.DNS_ACCOUNT.REQUIRED`
	// CodeCertDNSAccountNotFound 选中的 DNS 账号不存在或已被删除。
	CodeCertDNSAccountNotFound ErrorCode = `CERT.DNS_ACCOUNT.NOT_FOUND`
	// CodeCertDNSAccountDisabled 选中的 DNS 账号已停用。
	CodeCertDNSAccountDisabled ErrorCode = `CERT.DNS_ACCOUNT.DISABLED`

	// ── 病毒扫描 ────────────────────────────────────────────
	// CodeVirusEngineUnavailable 未探测到 ClamAV，或 clamd 不应答。
	CodeVirusEngineUnavailable ErrorCode = `VIRUS.ENGINE.UNAVAILABLE`
	// CodeVirusUploadInfected 上传文件被判定为恶意（已拒绝并隔离）。
	CodeVirusUploadInfected ErrorCode = `VIRUS.UPLOAD.INFECTED`
	// CodeVirusUploadOversize 上传文件超过单文件扫描上限（策略为拒绝时）。
	CodeVirusUploadOversize ErrorCode = `VIRUS.UPLOAD.OVERSIZE`
)

// codeDescriptions 错误码的默认中文描述（用户可见的兜底文案）。
//
// 有它才能在「service 没给出更具体的话」时仍然返回一句人话，
// 而不是把错误码裸奔给用户看。
var codeDescriptions = map[ErrorCode]string{
	CodeInternal:                    `服务内部错误，请查看日志或联系管理员`,
	CodeInvalidInput:                `参数不合法`,
	CodeDockerIPv6Disabled:          `Docker 未启用 IPv6，请先在 Docker 配置中开启并重启 Docker`,
	CodeDockerIPv6PoolExhausted:     `Docker 的默认 IPv6 地址池已无可用网段，请显式指定 IPv6 子网，或在 Docker 配置中设置 IPv6 地址池`,
	CodeDockerSubnetOverlap:         `子网与已有网络重叠，请换一个网段`,
	CodeDockerSubnetInvalid:         `子网或网关不合法`,
	CodeDockerNetworkNameConflict:   `网络名已存在`,
	CodeDockerNetworkInUse:          `网络正在被容器使用，请先断开网络内所有容器`,
	CodeDockerNetworkNotFound:       `网络不存在，请刷新后重试`,
	CodeDockerNetworkRecreateFailed: `网络已删除但重建失败，请按原配置重新创建`,
	CodeDockerDaemonUnavailable:     `Docker 引擎不可用，请确认 Docker 已启动且 socket 可访问`,

	CodeDockerVolumeNameConflict:      `卷名已存在，请换一个名称或先删除同名卷`,
	CodeDockerVolumeInUse:             `卷正被容器使用，请先停止或删除引用它的容器`,
	CodeDockerVolumeNotFound:          `卷不存在，请刷新后重试`,
	CodeDockerVolumeDriverUnavailable: `卷驱动插件不可用，请确认插件已安装并启动`,

	CodeDockerDaemonConfigConflict: `配置项互斥，请只保留其中一项后再保存`,
	CodeDockerDaemonConfigInvalid:  `Docker 配置不合法，请按提示修正后再保存`,

	CodeDockerContainerNameConflict: `容器名已存在，请换一个名称或先删除同名容器`,
	CodeDockerImageNotFound:         `镜像不存在且拉取失败，请检查镜像名与网络`,

	CodeSiteTargetMissing:       `本机没有可用的 Web 服务，请先安装 nginx / openresty / caddy 或启动其容器`,
	CodeSiteTargetNotInstalled:  `所选 Web 服务未安装，请先在应用商店安装或改选其它目标`,
	CodeSiteTargetNotRunning:    `所选 Web 服务未运行，请先启动服务再创建站点`,
	CodeSiteTargetNotWritable:   `所选 Web 服务的配置目录不可写，请检查目录权限`,
	CodeSiteRootMissing:         `静态站点根目录不存在或不是目录，请先创建目录后重试`,
	CodeSiteRootNotMounted:      `静态站点根目录未被目标容器挂载，请把目录挂载进容器或改选其它目标`,
	CodeSiteCertNotMounted:      `引用证书的文件目录未被目标容器挂载，请把证书目录挂载进容器或改选其它目标`,
	CodeSiteUpstreamUnreachable: `目标容器为非 host 网络，上游节点的回环地址在容器内不可达，请改用容器可达地址或 host 网络`,
	CodeSiteUpstreamRequired:    `反向代理必须绑定一个上游组，由上游组统一管理后端节点与负载均衡策略`,
	CodeSiteUpstreamNoNodes:     `绑定的上游组还没有后端节点，请先到「上游管理」添加至少一个启用节点`,
	CodeSiteSslAutoUnsupported:  `Caddy 自动签发仅支持 Caddy 部署目标，nginx / openresty 请引用面板托管证书`,
	CodeSiteSslAutoNoDomain:     `Caddy 自动签发需要填写站点域名（按域名申请公网证书），仅监听端口无法签发`,
	CodeSiteL4Unsupported:       `当前部署目标不支持四层代理（TCP/UDP），请改用 HTTP 类站点或更换支持 L4 的网关`,
	CodeSiteApplyFailed:         `站点配置写盘或重载失败，请按 request_id 查看服务端日志`,
	CodeSiteAdvancedInvalid:     `高级配置不合法，请按提示修正后再保存`,
	CodeSiteSslCertRequired:     `启用 HTTPS 需要选择面板托管证书；Caddy 可开启自动签发（ACME）代替`,

	CodeDatabaseContainerNotFound:   `本机容器不存在，请检查容器名或改选其它实例来源`,
	CodeDatabaseContainerNotRunning: `本机容器未运行，请先启动容器`,
	CodeDatabaseUnreachable:         `数据库连接失败，请检查地址、端口与账号密码`,

	CodeCertDNSAccountRequired: `请先选择用于 DNS-01 验证的云平台 DNS 账号`,
	CodeCertDNSAccountNotFound: `所选 DNS 账号不存在，请刷新后重新选择`,
	CodeCertDNSAccountDisabled: `所选 DNS 账号已停用，请启用后再签发`,

	CodeVirusEngineUnavailable: `未探测到可用的 ClamAV 引擎，请先在应用商店安装 ClamAV 并启动`,
	CodeVirusUploadInfected:    `文件被判定为恶意，已拒绝上传并隔离`,
	CodeVirusUploadOversize:    `文件超过扫描上限，已按策略拒绝上传`,
}

// Describe 返回错误码的默认中文描述；未登记的错误码回退到码本身，
// 便于「新加了码却忘了写描述」在界面上立刻暴露出来。
func (code ErrorCode) Describe() string {
	if desc, ok := codeDescriptions[code]; ok {
		return desc
	}
	return string(code)
}

// CodeOf 取错误链上最近的业务错误码；未归类时返回 CodeInternal。
func CodeOf(err error) ErrorCode {
	if err == nil {
		return ``
	}
	var coded *Error
	if asCoded(err, &coded) && coded != nil && strings.Compare(string(coded.Code), ``) != 0 {
		return coded.Code
	}
	return CodeInternal
}

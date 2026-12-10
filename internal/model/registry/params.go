// params.go 镜像仓库仓储层写入参数。
package registry

// UpdateCheckStatusParams 按主键写入访问 / 登录两路检测结果的参数。
type UpdateCheckStatusParams struct {
	Id             uint        // 仓库主键
	NetworkStatus  CheckStatus // 网络访问状态
	NetworkMessage string      // 网络访问说明
	AuthStatus     CheckStatus // 登录状态
	AuthMessage    string      // 登录认证说明
}

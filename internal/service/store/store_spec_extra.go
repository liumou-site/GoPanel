package service

// applyStoreExtraSpec 解析权限与容器引擎镜像加速等可选字段。
// 独立成函数是为了让 ParseStoreApp 的语句数保持在 lint 阈值内。
func applyStoreExtraSpec(raw *appFileRaw, spec *StoreAppSpec) error {
	spec.Permissions = normalizeStorePermissions(raw.Permissions)
	mirror, err := normalizeStoreEngineMirror(raw.EngineMirror)
	if err != nil {
		return err
	}
	spec.EngineMirror = mirror
	return nil
}

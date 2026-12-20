package apikey

// snapshot 返回独立副本（仅供测试/导出隔离验证，鉴权热路径使用 currentSnapshot）。
func snapshot() *state {
	return currentSnapshot().clone()
}

// clone 复制一份快照（含每个 Key 的白名单切片），仅供测试辅助使用。
func (s *state) clone() *state {
	if s == nil {
		return &state{Keys: []Key{}}
	}
	out := &state{Enabled: s.Enabled, Keys: make([]Key, len(s.Keys))}
	for i, k := range s.Keys {
		k.Whitelist = append([]string(nil), k.Whitelist...)
		k.Permissions = clonePermissions(k.Permissions)
		out.Keys[i] = k
	}
	return out
}

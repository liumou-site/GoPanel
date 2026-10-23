// registry.go 主节点侧隧道注册表：管理「节点 UUID → 活跃隧道连接」的映射。
//
// 一条隧道建立成功即代表该节点在线。网关、探测、采样与配置推送都先查注册表：
// 有隧道走隧道，没有则回退「主节点主动拨号子节点」的旧链路（历史部署兼容）。
package nodetunnel

import "sync"

// Registry 隧道注册表。
type Registry struct {
	mu    sync.RWMutex
	conns map[string]*Conn
}

// NewRegistry 创建注册表。
func NewRegistry() *Registry {
	return &Registry{conns: map[string]*Conn{}}
}

// Advertise 登记一条隧道；同节点已有旧连接时先关闭旧连接（并返回 replaced=true）。
// conn 的 CloseHandler 会统一接到注册表，连接关闭时自动移除。
func (r *Registry) Advertise(uuid string, conn *Conn) (replaced bool) {
	conn.Uuid = uuid
	conn.SetCloseHandler(func(string) { r.connClosed(conn) })
	// 先完成映射替换，再在锁外关闭旧连接：Close 会同步回调 connClosed 重新
	// 进入注册表，持锁时关闭会死锁。
	r.mu.Lock()
	old, ok := r.conns[uuid]
	r.conns[uuid] = conn
	r.mu.Unlock()
	if ok {
		replaced = true
		// 新连接踢掉旧连接：同一节点同时只保留一条活跃隧道
		old.Close()
	}
	return replaced
}

// connClosed 连接关闭回调：仅当当前注册表仍指向该连接时才移除，
// 避免“新连接已顶上、旧连接收尾”时误删新连接。
func (r *Registry) connClosed(conn *Conn) {
	if conn == nil {
		return
	}
	r.mu.Lock()
	if r.conns[conn.Uuid] == conn {
		delete(r.conns, conn.Uuid)
	}
	r.mu.Unlock()
}

// Remove 按 UUID 移除隧道（幂等；主动断连用）。
func (r *Registry) Remove(uuid string) {
	r.mu.Lock()
	conn, ok := r.conns[uuid]
	if ok {
		delete(r.conns, uuid)
	}
	r.mu.Unlock()
	if ok {
		// 锁外关闭，避免 Close → connClosed 重入持锁
		conn.Close()
	}
}

// Conn 返回指定节点的活跃隧道；无隧道返回 nil。
func (r *Registry) Conn(uuid string) *Conn {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.conns[uuid]
}

// Connected 指定节点是否存在活跃隧道（可用于探测时的在线判定）。
func (r *Registry) Connected(uuid string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.conns[uuid]
	return ok
}

// UUIDs 返回当前全部在线节点 UUID（快照；用于批量操作与巡检）。
func (r *Registry) UUIDs() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.conns))
	for uuid := range r.conns {
		out = append(out, uuid)
	}
	return out
}

// Shutdown 关闭全部隧道（进程退出 / 管理端主动断开时调用）。
func (r *Registry) Shutdown() {
	r.mu.Lock()
	conns := make([]*Conn, 0, len(r.conns))
	for uuid, conn := range r.conns {
		delete(r.conns, uuid)
		conns = append(conns, conn)
	}
	r.mu.Unlock()
	for _, conn := range conns {
		conn.Close()
	}
}

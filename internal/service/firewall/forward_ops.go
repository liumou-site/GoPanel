// forward_ops.go 端口转发的状态、列表、增删与启停（DB 存档驱动）。
//
// 与旧版的区别：旧版所有读写都对着内核 nat 规则集（List 解析 -S 输出、
// Remove 拿原始文本比对删除）；socat 方案下规则的真是 DB，运行时状态
// （进程/unit 是否在跑）由轻量探测合成，删除按 uuid 精确执行。
package firewall

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// ensureWritable 端口转发的写操作前置检查。
//
// socat 方案下权限面比 nat 小得多：>=1024 端口 + 面板托管模式不需要
// root；只有「监听特权端口（<1024）」或「写 systemd unit」才要求 root。
// 权限不足时直接拒绝，不让用户看到半吊子状态。
func (s *ForwardService) ensureWritable(m *firewalldata.PortForwardRecord) error {
	needRoot := strings.Compare(m.PersistMode, firewalldata.PersistSystemd) == 0
	if port, err := strconv.Atoi(strings.TrimSpace(m.SrcPort)); err == nil && port > 0 && port < 1024 {
		needRoot = true
	}
	if !needRoot {
		return nil
	}
	if os.Geteuid() != 0 {
		return fmt.Errorf(`%w: 监听 1~1023 端口或写入 systemd unit 需要 root 权限`, ErrPermission)
	}
	return nil
}

// Status 返回端口转发引擎状态（socat 可用性 / 恢复方式）。
func (s *ForwardService) Status() (*firewalldata.ForwardStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := &firewalldata.ForwardStatus{
		Engine:         EngineSocat,
		PersistMode:    s.preferPersistMode(),
		SystemdPresent: s.systemdPresent(),
	}
	if _, err := s.socatPath(); err != nil {
		st.Message = `未检测到 socat，无法使用端口转发（Debian/Ubuntu: apt install socat；RHEL/CentOS: yum install socat）`
		return st, nil
	}
	st.Available = true
	st.Supported = true
	st.Message = `端口转发已就绪`
	return st, nil
}

// List 分页查询转发规则列表（DB 记录 + 轻量运行态探测合成）。
//
// 先全量合成再切片：toView 会逐条探测 systemd unit / socat 进程的运行态，
// 「异常规则告警」依赖完整结果；规则数量级为几十条，全量探测开销可接受。
// page.Size < 0 表示不分页（跨节点综合视图聚合用）。
func (s *ForwardService) List(page *firewalldata.ForwardPageQuery) ([]*firewalldata.PortForward, int, error) {
	query := &firewalldata.ForwardPageQuery{}
	if page != nil {
		*query = *page
	}
	query.Normalize()

	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.repoLocked().List()
	if err != nil {
		return nil, 0, err
	}
	// 源端口状态由后台循环维护；首次请求（或新加规则）时这里补测一次
	s.ensurePortStatesLocked(rows)
	list := make([]*firewalldata.PortForward, 0, len(rows))
	for _, m := range rows {
		list = append(list, s.toView(m))
	}
	total := len(list)
	start, end := pageBounds(query.Page, query.Size, total)
	return list[start:end], total, nil
}

// toView 把 DB 记录合成为响应视图（status 由运行态探测实时得出）。
func (s *ForwardService) toView(m *firewalldata.PortForwardRecord) *firewalldata.PortForward {
	dstIP := strings.TrimSpace(m.DstIP)
	if strings.Compare(dstIP, ``) == 0 {
		dstIP = `127.0.0.1`
	}
	view := &firewalldata.PortForward{
		ID:          m.Uuid,
		Protocol:    m.Protocol,
		SrcPort:     m.SrcPort,
		DstIP:       dstIP,
		DstPort:     m.DstPort,
		InIface:     m.InIface,
		Remark:      m.Remark,
		Local:       dstIsLocal(m.DstIP),
		Enabled:     m.Enabled,
		PersistMode: m.PersistMode,
		LastError:   m.LastError,
		PID:         m.PID,
		Raw:         socatCommandLine(socatBin, specOfRecord(m)),
	}
	switch {
	case !m.Enabled:
		view.Status = firewalldata.ForwardStopped
	case s.ruleRunning(m):
		view.Status = firewalldata.ForwardRunning
	case strings.Compare(strings.TrimSpace(m.LastError), ``) != 0:
		view.Status = firewalldata.ForwardError
	default:
		view.Status = firewalldata.ForwardStopped
	}
	// 源端口状态取后台定时检测的缓存（尚未测过则留空，前端显示「检测中」）
	if state, ok := s.portStates.get(m.Uuid); ok {
		view.PortStatus = state.Status
		view.PortOccupant = state.Occupant
		view.PortCheckedAt = state.CheckedAt
	}
	return view
}

// Add 新增端口转发：预检 → 落库 → 拉起运行态。
//
// 预检（重复规则 / 自环 / 源端口占用）在落库前完成——把「配上之后才发现」
// 变成「配置时就告知」；启动失败时规则保留为 error 状态，用户能看到原因
// 并重试，而不是库里多一条永不生效的幽灵记录。
func (s *ForwardService) Add(opt *firewalldata.PortForwardOption) error {
	trimForwardOption(opt)
	if err := validateForwardOption(opt); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureSocatReady(); err != nil {
		return err
	}
	record := &firewalldata.PortForwardRecord{
		Protocol:    strings.ToLower(strings.TrimSpace(opt.Protocol)),
		SrcPort:     strings.TrimSpace(opt.SrcPort),
		DstIP:       strings.TrimSpace(opt.DstIP),
		DstPort:     strings.TrimSpace(opt.DstPort),
		InIface:     strings.TrimSpace(opt.InIface),
		Remark:      strings.TrimSpace(opt.Remark),
		PersistMode: s.preferPersistMode(),
		Enabled:     true,
	}
	if err := s.precheckForward(record); err != nil {
		return err
	}
	if err := s.ensureWritable(record); err != nil {
		return err
	}
	if err := s.repoLocked().Create(record); err != nil {
		return err
	}
	// uuid 由 Create 回调生成，systemd 模式的 unit 名此时才能确定
	if strings.Compare(record.PersistMode, firewalldata.PersistSystemd) == 0 {
		record.UnitName = systemdUnitName(record.Uuid)
		if err := s.repoLocked().Update(record); err != nil {
			return err
		}
	}
	if err := s.startRule(record); err != nil {
		// 启动失败也要测一次：端口可能正被其他进程占着，列表要能看出原因
		s.probePortStatesLocked([]*firewalldata.PortForwardRecord{record}, true)
		return err
	}
	s.probePortStatesLocked([]*firewalldata.PortForwardRecord{record}, true)
	return nil
}

// ensureSocatReady socat 是否可用（新增的前置门槛）。
func (s *ForwardService) ensureSocatReady() error {
	if _, err := s.socatPath(); err != nil {
		return err
	}
	return nil
}

// Remove 删除端口转发：先停运行态，再删存档。
func (s *ForwardService) Remove(uuid string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.repoLocked().GetByUuid(uuid)
	if err != nil {
		return err
	}
	if err := s.stopRule(m); err != nil {
		// 停止失败（unit 卡死等）不阻断删除存档：运行态可随后清理，
		// 但规则必须从面板消失，否则用户看到删不掉的鬼影
		logger.Warn(`停止转发规则失败，仍继续删除存档`,
			zap.String(`uuid`, m.Uuid), zap.Error(err))
	}
	if err := s.repoLocked().Delete(uuid); err != nil {
		return err
	}
	// 源端口检测缓存同步清理，避免已删规则的状态一直留在内存里
	s.portStates.drop(uuid)
	return nil
}

// Operate 启停一条端口转发规则。
func (s *ForwardService) Operate(uuid, action string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.repoLocked().GetByUuid(uuid)
	if err != nil {
		return err
	}
	if err := s.ensureWritable(m); err != nil {
		return err
	}
	switch strings.ToLower(strings.TrimSpace(action)) {
	case ForwardActionStart:
		// startRule 内部已回写运行态（成功清错误 / 失败留原因）
		if err := s.startRule(m); err != nil {
			return err
		}
	case ForwardActionStop:
		if err := s.stopRule(m); err != nil {
			return err
		}
		if err := s.repoLocked().UpdateRuntime(&firewalldata.RuntimeUpdate{
			Uuid: m.Uuid, Enabled: false, PID: 0, LastError: ``,
			UnitName: m.UnitName, PersistMode: m.PersistMode,
		}); err != nil {
			return err
		}
	default:
		return ErrInvalidAction
	}
	// 启停后立即重测这条规则的源端口状态：列表马上就刷新，不必等后台周期
	s.probePortStatesLocked([]*firewalldata.PortForwardRecord{m}, true)
	return nil
}

// trimForwardOption 去除入参各字段首尾空白。
func trimForwardOption(opt *firewalldata.PortForwardOption) {
	opt.Protocol = strings.TrimSpace(opt.Protocol)
	opt.SrcPort = strings.TrimSpace(opt.SrcPort)
	opt.DstIP = strings.TrimSpace(opt.DstIP)
	opt.DstPort = strings.TrimSpace(opt.DstPort)
	opt.InIface = strings.TrimSpace(opt.InIface)
	opt.Remark = strings.TrimSpace(opt.Remark)
}

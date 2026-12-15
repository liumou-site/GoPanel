// host.go 宿主机数据库服务纳管：发现、一键纳管与服务操作。
//
// 探测数据来自 servicemgr 服务清单（mysql/mariadb/postgresql/redis/valkey/mongodb），
// 同时覆盖两种安装形态：
//   - native：宿主机 systemd 直接安装 → 纳管为 From=host 实例，
//     经 127.0.0.1:端口 连接，绑定 systemd unit 支持启停重载；
//   - docker：服务以容器运行 → 纳管为 From=local 实例（Address=容器名，
//     命令走容器内 exec），与商店安装的数据库实例形态一致。
package database

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
	servicemgrsvc "cnb.cool/liumou178/GoPanel/internal/service/servicemgr"
)

// dbServiceTypes 服务清单名 → 建议的数据库类型（valkey 与 Redis 协议兼容，归入 redis）。
var dbServiceTypes = map[string]string{
	`mysql`:      database.TypeMySQL,
	`mariadb`:    database.TypeMariaDB,
	`postgresql`: database.TypePostgresql,
	`redis`:      database.TypeRedis,
	`valkey`:     database.TypeRedis,
	`mongodb`:    database.TypeMongodb,
}

// HostServices 探测宿主机数据库服务与纳管状态（native + docker 两种形态）。
//
// 同一实例可能被多个清单条目命中（Debian 系 MariaDB 与 MySQL 共用一套
// mysqld/mariadbd，且 mysql.service 是 mariadb.service 的软链），
// 这类条目由 OwnerEntry 判定归属后跳过，避免一个实例在面板上出现两行。
func (s *Service) HostServices() ([]*database.HostServiceView, error) {
	existing, _, err := s.repo.List(&database.QueryRequest{Size: -1})
	if err != nil {
		return nil, err
	}
	out := make([]*database.HostServiceView, 0, len(servicemgrsvc.DatabaseEntries()))
	for _, name := range servicemgrsvc.DatabaseEntries() {
		// 状态只探测一次：归属判定与视图组装共用，避免重复 systemctl / 列容器
		st := servicemgrsvc.Svc.StatusWithSelection(name, ``)
		// 宿主机未安装（native 无二进制/unit，docker 无容器）的不纳入纳管列表，
		// 避免给用户在面板里看到一堆不可纳管的空条目
		if st == nil || !st.Installed {
			continue
		}
		if owner := servicemgrsvc.Svc.OwnerEntry(name, st); strings.Compare(owner, ``) != 0 && strings.Compare(owner, name) != 0 {
			continue
		}
		out = append(out, s.hostServiceView(name, st, existing))
	}
	return out, nil
}

// hostServiceView 组装单个服务的探测结果（st 为已探测状态，可为 nil）。
func (s *Service) hostServiceView(name string, st *servicemgrdata.Status, existing []*database.Database) *database.HostServiceView {
	view := &database.HostServiceView{
		Service: name,
		DBType:  dbServiceTypes[name],
	}
	for _, entry := range servicemgrsvc.Catalog() {
		if strings.Compare(entry.Name, name) == 0 && len(entry.Ports) > 0 {
			view.Port = entry.Ports[0]
		}
	}
	if st != nil {
		view.Installed = st.Installed
		view.Running = st.Running
		view.RunMode = st.RunMode
		view.Unit = st.Unit
		view.Version = st.Version
		if st.Container != nil && strings.Compare(st.Container.Name, ``) != 0 {
			view.Unit = st.Container.Name
		}
	}
	// 端口监听探测（native 形态下最能说明服务可用）。
	// 只在服务确实安装时才算：端口可能被别的服务占用（容器里的 Valkey 就占着
	// Redis 的 6379），未安装的条目跟着显示「监听」会让同一个实例出现两行。
	if serviceListening(view.Installed, view.Port, portListening) {
		view.Listening = true
	}
	// 已纳管判定：native 看 From=host；docker 看 From=local 且 Address=容器名
	for _, item := range existing {
		if strings.Compare(database.NormalizeType(item.Type), database.NormalizeType(view.DBType)) != 0 {
			continue
		}
		switch {
		case view.RunMode == servicemgrdata.ModeNative && strings.Compare(item.From, database.FromHost) == 0:
			view.Adopted, view.InstanceUuid = true, item.Uuid
		case view.RunMode == servicemgrdata.ModeDocker && strings.Compare(item.From, database.FromLocal) == 0 &&
			strings.Compare(item.Address, view.Unit) == 0:
			view.Adopted, view.InstanceUuid = true, item.Uuid
		}
		if view.Adopted {
			break
		}
	}
	return view
}

// AdoptHostService 一键纳管宿主机数据库服务（native → host 实例；docker → local 实例）。
func (s *Service) AdoptHostService(req *database.HostAdopt) (*database.DatabaseView, error) {
	service := strings.TrimSpace(req.Service)
	dbType := dbServiceTypes[service]
	if strings.Compare(dbType, ``) == 0 {
		return nil, fmt.Errorf(`%w: 未知的服务 %s`, ErrInvalidInput, service)
	}
	st := servicemgrsvc.Svc.StatusWithSelection(service, ``)
	if st == nil || !st.Installed {
		return nil, fmt.Errorf(`%w: 本机未检测到 %s 安装`, ErrInvalidInput, service)
	}

	create := &database.DatabaseCreate{
		Name:        strings.TrimSpace(req.Name),
		Type:        dbType,
		Version:     st.Version,
		Port:        req.Port,
		Username:    strings.TrimSpace(req.Username),
		Password:    req.Password,
		InitialDB:   strings.TrimSpace(req.InitialDB),
		Description: strings.TrimSpace(req.Description),
	}
	if strings.Compare(create.Name, ``) == 0 {
		create.Name = service
	}
	switch st.RunMode {
	case servicemgrdata.ModeDocker:
		if st.Container == nil || strings.Compare(st.Container.Name, ``) == 0 {
			return nil, errors.New(`容器信息缺失，无法纳管`)
		}
		create.From = database.FromLocal
		create.Address = st.Container.Name
		// 容器探测结果（含端口与从环境变量/启动参数/1Panel .env 解析的管理凭据）
		probe := s.containerServiceProbe(dbType, st.Container.ID, st.Container.Name)
		if probe != nil {
			create.Engine = probe.Engine
			create.EngineOwner = probe.EngineOwner
			create.EngineEndpoint = probe.EngineEndpoint
			if create.Port == 0 {
				create.Port = probe.Port
			}
			if strings.Compare(create.Username, ``) == 0 {
				create.Username = probe.Username
			}
			if strings.Compare(create.Password, ``) == 0 {
				create.Password = probe.Password
			}
			if strings.Compare(create.InitialDB, ``) == 0 {
				create.InitialDB = probe.InitialDB
			}
		}
		if create.Port == 0 {
			create.Port = DefaultPort(dbType)
		}
	default:
		create.From = database.FromHost
		create.ServiceUnit = st.Unit
		if strings.Compare(create.ServiceUnit, ``) == 0 {
			create.ServiceUnit = defaultUnitOf(service)
		}
		if create.Port == 0 {
			create.Port = DefaultPort(dbType)
		}
	}
	// 免密服务补齐约定账号名（仅用于展示/驱动兼容，不参与免密连接）
	if strings.Compare(create.Username, ``) == 0 {
		create.Username = defaultAdminUser(dbType)
	}
	// 宿主机安装：按候选地址逐个尝试（免密走本机 socket 优先，有密码 TCP 优先），
	// 首个连通者落库；全部失败返回最后一个错误。
	return s.adoptHostNative(create, DetectMySQLSocket())
}

// InstanceServiceAction 对实例绑定的宿主机服务执行 systemd 操作（host 来源）。
func (s *Service) InstanceServiceAction(uuid, action string) (*database.HostServiceActionView, error) {
	item, err := s.repo.GetBy(&database.QueryRequest{Uuid: uuid})
	if err != nil {
		return nil, ErrNotFound
	}
	if strings.Compare(item.From, database.FromHost) != 0 || strings.Compare(item.ServiceUnit, ``) == 0 {
		return nil, errors.New(`仅宿主机安装（host）且绑定了 systemd 服务的实例支持该操作`)
	}
	if err := servicemgrsvc.Svc.ActionByUnit(item.ServiceUnit, action); err != nil {
		return nil, err
	}
	return &database.HostServiceActionView{Unit: item.ServiceUnit, Action: action}, nil
}

// containerServiceProbe 探测指定数据库容器（含端口与解析出的管理凭据），
// 匹配不到返回 nil。优先按容器 ID 匹配，跨引擎同名时不会拿错容器。
func (s *Service) containerServiceProbe(dbType, containerID, containerName string) *ContainerProbe {
	probes, err := listDatabaseContainers(dbType)
	if err != nil {
		return nil
	}
	for i := range probes {
		if strings.Compare(containerID, ``) != 0 && strings.Compare(probes[i].ContainerID, containerID) == 0 {
			return &probes[i]
		}
	}
	for i := range probes {
		if strings.Compare(probes[i].ContainerName, containerName) == 0 {
			return &probes[i]
		}
	}
	return nil
}

// serviceListening 端口监听是否可作为该服务「可用」的依据。
//
// 未安装的服务一律不算：端口开着只说明「有人监听这个端口」，
// 可能是同端口的另一个服务（Docker 里的 Valkey 监听 6379，Redis 条目本身
// 并未安装），据此显示可用会把一个实例说成两个数据库。
func serviceListening(installed bool, port int, probe func(int) bool) bool {
	return installed && port > 0 && probe(port)
}

// portListening 探测本机端口是否有进程监听（短超时 TCP 拨号）。
func portListening(port int) bool {
	conn, err := net.DialTimeout(`tcp`, fmt.Sprintf(`127.0.0.1:%d`, port), 800*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// defaultAdminUser 各类型默认管理账号（纳管表单缺省值）。
func defaultAdminUser(dbType string) string {
	switch database.NormalizeType(dbType) {
	case database.TypePostgresql:
		return `postgres`
	case database.TypeRedis:
		return `default` // Redis 6+ ACL 默认账号；免密场景仅用于展示
	default:
		return `root`
	}
}

// defaultUnitOf 服务清单名的首个候选 unit（状态探测未取到时的兜底）。
func defaultUnitOf(service string) string {
	for _, entry := range servicemgrsvc.Catalog() {
		if strings.Compare(entry.Name, service) == 0 && len(entry.Units) > 0 {
			return entry.Units[0]
		}
	}
	return ``
}

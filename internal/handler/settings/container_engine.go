// container_engine.go 系统设置「容器引擎」组的读写路由（/manager/settings/container_engine）。
//
// 支持 Docker / Kiri / Podman / nerdctl（nerdctl 经面板内置 Docker API 适配桥接入）；
// 检测到多个引擎且用户未显式选择时，要求先选择默认引擎。
// 保存后立刻让 Docker 服务侧的概览与 daemon 状态缓存失效，
// 下一次读取会按新端点重采，无需重启面板或改环境变量。
package settings

import (
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
	"cnb.cool/liuyi178/library/response"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	containersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
)

// containerEngineOverview 设置页「容器引擎」总览：已保存设置 + 本机探测结果。
type containerEngineOverview struct {
	settingsdata.RuntimeSettings
	// Engines 本机已知引擎候选及 socket 存在性（docker / kiri / podman / nerdctl）。
	Engines []settingsdata.EngineCandidate `json:"engines"`
	// RequiresChoice 检测到多个引擎且用户尚未显式选择默认引擎；
	// 为 true 时容器接口会拒绝服务，直到用户保存选择。
	RequiresChoice bool `json:"requires_choice"`
	// UserEngines 显式纳管的用户级（非 root）Kiri / Podman 引擎。
	UserEngines []settingsdata.UserEngine `json:"user_engines"`
	// RemoteEngines 显式纳管的远程（tcp）引擎。
	RemoteEngines []settingsdata.RemoteEngine `json:"remote_engines"`
}

// ContainerEngineGet 读取容器引擎设置。
//
// @Summary 容器引擎设置查询
// @Description 返回面板纳管容器时使用的 Docker Engine API 兼容端点、引擎类型、本机引擎候选列表与是否需要显式选择
// @Tags settings
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/settings/container_engine [get]
func (h *Handler) ContainerEngineGet(c *gin.Context) {
	cfg := containersettings.RuntimeGet()
	response.Success(c, "操作成功", containerEngineOverview{
		RuntimeSettings: cfg,
		Engines:         containersettings.DetectEngines(),
		RequiresChoice:  containersettings.RequiresEngineChoice(),
		UserEngines:     containersettings.UserEnginesGet().Engines,
		RemoteEngines:   containersettings.RemoteEnginesGet().Engines,
	})
}

// ContainerEngineSave 保存容器引擎设置。
//
// @Summary 保存容器引擎设置
// @Description 保存后新端点立即生效；留空恢复默认 Docker 端点。端点仅限 unix:///绝对路径 或 tcp://主机:端口
// @Tags settings
// @Produce json
// @Param body body settingsdata.SaveRuntimeRequest true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "端点或引擎类型不合法"
// @Router /manager/settings/container_engine [post]
func (h *Handler) ContainerEngineSave(c *gin.Context) {
	req := &settingsdata.SaveRuntimeRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	// 先按「引擎类型 + 端点」收敛：用户切换类型但端点仍是旧引擎 socket 时，
	// 自动换成该类型的默认 socket，避免出现「连 Docker 却标成 LXC」的错配。
	endpoint, kind, nerr := containersettings.NormalizeEndpointAndKind(req.Endpoint, req.Kind)
	if nerr != nil {
		response.BadRequest(c, nerr.Error())
		return
	}
	req.Endpoint, req.Kind = endpoint, kind
	probeEndpoint := strings.TrimSpace(req.Endpoint)
	if strings.Compare(probeEndpoint, ``) != 0 {
		probe := containersvc.Probe(probeEndpoint)
		if !probe.Reachable {
			response.BadRequest(c, `引擎不可达：`+probe.Message)
			return
		}
		// 远程 tcp 端点可能是对端适配桥，探测到的类型未必等于管理员标记的类型，
		// 只要可达就按标记纳管；本机端点仍做严格匹配，避免归属串台。
		if !containersettings.IsRemoteEndpoint(probeEndpoint) &&
			strings.Compare(probe.Kind, ``) != 0 && strings.Compare(req.Kind, ``) != 0 && !strings.EqualFold(probe.Kind, req.Kind) {
			response.BadRequest(c, `引擎类型与端点不匹配：选择的是 `+req.Kind+`，端点实际是 `+probe.Kind)
			return
		}
	}
	cfg, err := containersettings.RuntimeSave(*req)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	// 引擎切换后先失效端点解析缓存（否则同步预热会命中旧端点的缓存结果），
	// 再清旧引擎的概览、daemon 状态与容器归属缓存避免串台，并同步采一轮
	// 新引擎的基础快照，保证返回时概览已是新引擎数据。
	containersvc.ResetEndpointResolutionCache()
	containersvc.Svc.RefreshAfterEngineSwitch()
	containersvc.ResetContainerRouting()
	containersettings.ResetEndpointAccessibilityCache()
	response.Success(c, "操作成功", cfg)
}

// ContainerEngineUsers 列出可选的系统用户（已有用户；面板不创建用户）。
//
// @Summary 可选系统用户列表
// @Description 读取宿主机 /etc/passwd 中可登录用户，供「添加用户级引擎」下拉选择
// @Tags settings
// @Produce json
// @Success 200 {object} response.Response "操作成功（data 为用户名数组）"
// @Router /manager/settings/container_engine/users [get]
func (h *Handler) ContainerEngineUsers(c *gin.Context) {
	response.Success(c, "操作成功", containersettings.ListLoginUsers())
}

// ContainerEngineUserAdd 添加用户级（非 root）Kiri / Podman 引擎。
//
// @Summary 添加用户级引擎
// @Description 选择已有系统用户并按约定推导端点（Kiri：<home>/.kiri/run/docker.sock；Podman：/run/user/<uid>/podman/podman.sock）；添加前探测连通性，未运行时以该用户自动初始化用户级服务（Kiri：kiri.service；Podman：linger + podman.socket）后重新探测再纳管
// @Tags settings
// @Accept json
// @Produce json
// @Param body body object true "引擎类型（kiri / podman）与系统用户名"
// @Success 200 {object} response.Response "操作成功（data 为纳管条目，initialized 标记本次是否自动初始化）"
// @Failure 400 {object} response.Response "用户不存在 / 类型不支持 / 引擎未运行"
// @Router /manager/settings/container_engine/user_engines [post]
func (h *Handler) ContainerEngineUserAdd(c *gin.Context) {
	in := &struct {
		Kind     string `json:"kind"`
		Username string `json:"username"`
	}{}
	if err := c.ShouldBindJSON(in); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误`)
		return
	}
	engine, err := containersettings.BuildUserEngine(in.Kind, in.Username)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	probe := containersvc.Probe(engine.Endpoint)
	initialized := false
	if !probe.Reachable {
		// 端点不存在（该用户从未启动过引擎）：面板以其身份落地用户级服务并启动。
		if err := containersettings.InitializeUserEngine(engine.Kind, engine.Owner); err != nil {
			response.BadRequest(c, fmt.Sprintf(`引擎未运行：%s；自动初始化失败：%v`, engine.Endpoint, err))
			return
		}
		probe = containersvc.Probe(engine.Endpoint)
		if !probe.Reachable {
			response.BadRequest(c, fmt.Sprintf(`已按用户 %s 初始化 %s，但端点 %s 仍不可连；请查看该用户服务状态（runuser -u %s -- systemctl --user status %s）`,
				engine.Owner, engine.Kind, engine.Endpoint, engine.Owner, containersettings.UserEngineUnitName(engine.Kind)))
			return
		}
		initialized = true
	}
	if strings.Compare(probe.Kind, ``) != 0 && !strings.EqualFold(probe.Kind, engine.Kind) {
		response.BadRequest(c, fmt.Sprintf(`端点实际是 %s，与所选类型 %s 不匹配`, probe.Kind, engine.Kind))
		return
	}
	if err := containersettings.SaveUserEngine(engine); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", struct {
		settingsdata.UserEngine
		Initialized bool `json:"initialized"`
	}{UserEngine: engine, Initialized: initialized})
}

// ContainerEngineUserRemove 移除用户级引擎纳管。
//
// @Summary 移除用户级引擎
// @Description 按端点移除纳管条目；仅解除纳管，不停止引擎、不删除 socket
// @Tags settings
// @Accept json
// @Produce json
// @Param body body object true "引擎端点"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "端点未纳管"
// @Router /manager/settings/container_engine/user_engines [delete]
func (h *Handler) ContainerEngineUserRemove(c *gin.Context) {
	in := &struct {
		Endpoint string `json:"endpoint"`
	}{}
	if err := c.ShouldBindJSON(in); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误`)
		return
	}
	if err := containersettings.UserEngineRemove(in.Endpoint); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// ContainerEngineProbe 测试容器引擎连通性（不修改当前设置）。
//
// @Summary 测试容器引擎连接
// @Description 对指定端点做一次 Ping/版本探测；留空表示测试当前生效端点
// @Tags settings
// @Produce json
// @Param body body settingsdata.SaveRuntimeRequest false "待测试端点（可为空）"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/settings/container_engine/probe [post]
func (h *Handler) ContainerEngineProbe(c *gin.Context) {
	req := &settingsdata.SaveRuntimeRequest{}
	_ = c.ShouldBindJSON(req) // 允许空 body：测试当前端点
	response.Success(c, "操作成功", containersvc.ProbeWithTLS(req.Endpoint, req.TLS))
}

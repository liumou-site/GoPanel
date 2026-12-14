// more.go 概览 / 编排 / daemon 配置 handler。
package container

import (
	"strings"

	"github.com/gin-gonic/gin"

	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	"cnb.cool/liuyi178/library/response"
)

// Composes 编排列表。
//
// @Summary 编排项目列表
// @Description 返回所有 Compose 编排项目（按 com.docker.compose.project label 分组），
// @Description 聚合本机全部可连引擎；engine 非空时按引擎类型（docker/kiri/podman/nerdctl）过滤
// @Tags container
// @Produce json
// @Param engine query string false "引擎类型过滤（留空=全部引擎）"
// @Success 200 {object} response.Response
// @Router /manager/container/compose [get]
func (h *Handler) Composes(c *gin.Context) {
	rows, err := h.svc.ListComposeProjectsFiltered(c.Query(`engine`))
	if err != nil {
		response.ServerError(c, "查询编排项目失败: "+err.Error())
		return
	}
	response.Success(c, "操作成功", rows)
}

// ComposeAction 编排操作（start / stop / down）。
//
// @Summary 编排操作
// @Description 对编排项目执行 start/stop/down
// @Tags container
// @Produce json
// @Param name query string true "项目名"
// @Param action query string true "操作: start/stop/down"
// @Param endpoint query string false "项目所属引擎端点（多引擎聚合时必填，留空=默认引擎）"
// @Success 200 {object} response.Response
// @Router /manager/container/compose_action [post]
func (h *Handler) ComposeAction(c *gin.Context) {
	name, action := c.Query("name"), c.Query("action")
	if strings.Compare(name, ``) == 0 || strings.Compare(action, ``) == 0 {
		response.BadRequest(c, "name 与 action 参数不能为空")
		return
	}
	if err := h.svc.ComposeActionAt(name, action, c.Query(`endpoint`)); err != nil {
		response.ServerError(c, "编排操作失败: "+err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// ComposeContainers 编排项目下的容器列表。
//
// @Summary 编排项目容器
// @Description 返回指定编排项目下的所有容器
// @Tags container
// @Produce json
// @Param name query string true "项目名"
// @Param endpoint query string false "项目所属引擎端点（留空=默认引擎）"
// @Success 200 {object} response.Response
// @Router /manager/container/compose_containers [get]
func (h *Handler) ComposeContainers(c *gin.Context) {
	name := c.Query("name")
	if strings.Compare(name, ``) == 0 {
		response.BadRequest(c, "name 参数不能为空")
		return
	}
	rows, err := h.svc.GetComposeContainersAt(name, c.Query(`endpoint`))
	if err != nil {
		response.ServerError(c, "查询编排容器失败: "+err.Error())
		return
	}
	response.Success(c, "操作成功", rows)
}

// ComposeFile 读取编排项目的 YAML 文件内容。
//
// @Summary 编排 YAML 文件
// @Description 读取指定编排项目的 compose YAML 文件内容
// @Tags container
// @Produce json
// @Param name query string true "项目名"
// @Param endpoint query string false "项目所属引擎端点（留空=默认引擎）"
// @Success 200 {object} response.Response
// @Router /manager/container/compose_file [get]
func (h *Handler) ComposeFile(c *gin.Context) {
	name := c.Query("name")
	if strings.Compare(name, ``) == 0 {
		response.BadRequest(c, "name 参数不能为空")
		return
	}
	view, err := h.svc.GetComposeFileAt(name, c.Query(`endpoint`))
	if err != nil {
		response.ServerError(c, "读取编排文件失败: "+err.Error())
		return
	}
	response.Success(c, "操作成功", view)
}

// DaemonConfigGet 读取 Docker 守护进程配置。
//
// @Summary Docker 守护进程配置
// @Description 读取 /etc/docker/daemon.json（镜像加速、cgroup driver 等）
// @Tags container
// @Produce json
// @Success 200 {object} response.Response
// @Router /manager/container/daemon_config [get]
func (h *Handler) DaemonConfigGet(c *gin.Context) {
	if !requireDockerOnlyRead(c) {
		return
	}
	cfg, err := h.svc.GetDaemonConfig()
	if err != nil {
		response.ServerError(c, "读取 Docker 配置失败: "+err.Error())
		return
	}
	response.Success(c, "操作成功", cfg)
}

// DaemonStatusGet 查询 Docker 守护进程配置的实际生效状态。
//
// @Summary Docker 守护进程配置生效状态
// @Description 比对 daemon.json（配置值）与引擎 /info（实际生效值），逐项返回 label / status / configured / runtime；status 取值 active 已生效、pending_restart 待重启、unknown 状态未知。同时返回引擎版本 engine_version / version_supported / version_note，以及每项的 applicable / deprecated / min_version（版本不适用或已废弃时给出说明）
// @Tags container
// @Produce json
// @Success 200 {object} response.Response
// @Router /manager/container/daemon_status [get]
func (h *Handler) DaemonStatusGet(c *gin.Context) {
	if !requireDockerOnlyRead(c) {
		return
	}
	response.Success(c, "操作成功", h.svc.GetDaemonStatus())
}

// DaemonConfigUpdate 更新 Docker 守护进程配置。
//
// 校验不通过时**拦截写入**并返回 400：互斥项（地址池 vs bip）、非法取值
// （存储驱动 / ulimit / 网段）都是「改完会让 dockerd 起不来」的问题，
// 不该写进 daemon.json 再给一句警告，更不该当成 500 服务错误。
//
// @Summary 更新 Docker 守护进程配置
// @Description 合并写入 /etc/docker/daemon.json，更新后需重启 Docker 生效；配置项互斥或取值不合法时拦截保存并返回 400（DOCKER.DAEMON_CONFIG.CONFLICT / DOCKER.DAEMON_CONFIG.INVALID）
// @Tags container
// @Produce json
// @Param body body containersvc.DaemonConfig true "配置"
// @Success 200 {object} response.Response
// @Failure 400 {object} response.Response "配置项互斥或取值不合法"
// @Router /manager/container/daemon_config [put]
func (h *Handler) DaemonConfigUpdate(c *gin.Context) {
	if !requireDockerOnly(c) {
		return
	}
	var cfg containersvc.DaemonConfig
	if err := c.ShouldBindJSON(&cfg); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if err := h.svc.UpdateDaemonConfig(&cfg); err != nil {
		// 带业务错误码（互斥 / 非法取值）→ 400 并给出可执行提示；
		// 落盘失败等其余情况才走 500。
		if codedError(c, err) {
			return
		}
		response.ServerError(c, "更新 Docker 配置失败: "+err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

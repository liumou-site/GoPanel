// Package assetpack 导入导出 gin 路由：导出资产 / 全量数据、校验、导入。
//
// 导出与导入都经任务中心异步执行：全量档处理整个 SQLite 库（上限 1GB），
// 同步请求必然撞前端 15 秒超时。这里只负责创建任务与产出下载。
package assetpack

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/middleware"
	"cnb.cool/liumou178/GoPanel/internal/model/assetpack"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	rbacrepo "cnb.cool/liumou178/GoPanel/internal/repository/rbac"
	assetpacksvc "cnb.cool/liumou178/GoPanel/internal/service/assetpack"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	taskartifact "cnb.cool/liumou178/GoPanel/internal/service/taskartifact"
	"cnb.cool/liuyi178/library/response"
)

// maxPackageSize 上传包大小上限（1GB），与导入服务侧保持一致。
const maxPackageSize = 1 << 30

// Handler 导入导出路由处理器。
type Handler struct {
	svc *assetpacksvc.Service
}

// New 创建导入导出处理器。
func New(svc *assetpacksvc.Service) *Handler {
	return &Handler{svc: svc}
}

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.POST(`export`, h.Export)
	g.GET(`download`, h.Download)
	g.POST(`validate`, h.Validate)
	g.POST(`import`, h.Import)
}

// isAdmin 当前请求是否命中内置管理员角色；全量导出/导入包含整库快照与密钥材料，
// 仅管理员可操作，普通 RBAC 用户即使拥有 assetpack 权限也不得触达。
func isAdmin(c *gin.Context) bool {
	for _, role := range c.GetStringSlice(middleware.CtxUserRoles) {
		if strings.Compare(role, rbacrepo.AdminRoleName) == 0 {
			return true
		}
	}
	return false
}

// Export 创建导出后台任务。
//
// @Summary 创建导出任务
// @Description scope=assets 导出资产 JSON；scope=full 导出全量 ZIP（资产 + 数据库快照 + 配置）
// @Tags assetpack
// @Produce json
// @Param scope query string false "导出范围：assets / full"
// @Success 200 {object} response.Response "操作成功（返回 task_id）"
// @Failure 409 {object} response.Response "已有导出任务进行中"
// @Router /assetpack/export [post]
func (h *Handler) Export(c *gin.Context) {
	scope := assetpacksvc.NormalizeScope(c.Query(`scope`))
	if strings.Compare(scope, assetpack.ScopeFull) == 0 && !isAdmin(c) {
		response.ErrorResponse(c, 403, "全量数据导出仅管理员可操作")
		return
	}
	taskID, err := assetpacksvc.ExportTask(scope, isAdmin(c))
	switch {
	case err == nil:
		response.Success(c, "操作成功", taskdata.TaskScopeStartResponse{TaskID: taskID, Scope: scope})
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.Conflict(c, "已有导出任务进行中，请等待其完成")
	default:
		httperr.Internal(c, err)
	}
}

// Download 下载导出产物（任务成功后调用）。
//
// @Summary 下载导出产物
// @Description 凭导出任务 ID 下载 JSON（仅资产）或 ZIP（全量）；产物保留 24 小时
// @Tags assetpack
// @Produce octet-stream
// @Param task_id query string true "导出任务 ID"
// @Success 200 {object} string "文件下载"
// @Failure 404 {object} response.Response "任务不存在 / 产物已过期"
// @Router /assetpack/download [get]
func (h *Handler) Download(c *gin.Context) {
	taskID := c.Query(`task_id`)
	if strings.Compare(taskID, ``) == 0 {
		response.BadRequest(c, "task_id 不能为空")
		return
	}
	m, err := tasksvc.Svc.Get(taskID)
	if err != nil {
		response.NotFound(c, "任务不存在")
		return
	}
	if strings.Compare(m.Operate, taskdata.OperateExport) != 0 || strings.Compare(m.Status, taskdata.StatusSuccess) != 0 {
		response.BadRequest(c, "该任务尚未成功完成，无法下载")
		return
	}
	// 后缀取决于导出范围：按存在性判断（任务行没记范围，产物名已区分两档）
	ext := assetpacksvc.ExtJSON
	if !taskartifact.Exists(m.Id, taskdata.TypeData, ext) {
		ext = assetpacksvc.ExtZip
	}
	if !taskartifact.Exists(m.Id, taskdata.TypeData, ext) {
		response.NotFound(c, "导出产物已过期或不存在（产物保留 24 小时）")
		return
	}
	if strings.Compare(ext, assetpacksvc.ExtZip) == 0 && !isAdmin(c) {
		response.ErrorResponse(c, 403, "全量数据导出包仅管理员可下载")
		return
	}
	name := fmt.Sprintf(`gopanel-assets-%s.%s`, time.Now().Format(`20060102-150405`), ext)
	c.Header(`Content-Disposition`,
		`attachment; filename="`+name+`"; filename*=UTF-8''`+url.PathEscape(name))
	c.File(taskartifact.Path(m.Id, taskdata.TypeData, ext)) // 大包交给 net/http 流式发送
}

// Validate 校验导入包的引用完整性（不落库）。
//
// @Summary 校验导入包
// @Description 校验被引用 uuid 是否在包内或库内，不写入任何数据
// @Tags assetpack
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "JSON 资产包或全量 ZIP"
// @Success 200 {object} assetpack.Report "操作成功"
// @Router /assetpack/validate [post]
func (h *Handler) Validate(c *gin.Context) {
	pkg, cleanup, err := h.readPackage(c)
	defer cleanup()
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	if pkg.Database != nil && !isAdmin(c) {
		response.ErrorResponse(c, 403, "全量数据包仅管理员可校验")
		return
	}
	report, err := h.svc.Validate(pkg)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", report)
}

// Import 校验并导入（后台任务）。
//
// @Summary 导入数据
// @Description 上传 JSON 资产包或全量 ZIP，创建后台导入任务并返回 task_id；
// @Description 全量包会覆盖数据库，完成后需重启面板生效
// @Tags assetpack
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "JSON 资产包或全量 ZIP"
// @Success 200 {object} response.Response "操作成功（返回 task_id）"
// @Failure 409 {object} response.Response "已有导入任务进行中"
// @Router /assetpack/import [post]
func (h *Handler) Import(c *gin.Context) {
	fh, err := c.FormFile(`file`)
	if err != nil {
		response.BadRequest(c, "请选择要导入的文件")
		return
	}
	if fh.Size > maxPackageSize {
		response.BadRequest(c, fmt.Sprintf("导入包过大（上限 %d 字节）", maxPackageSize))
		return
	}
	src, err := fh.Open()
	if err != nil {
		response.ServerError(c, "读取上传文件失败")
		return
	}
	defer func() { _ = src.Close() }()
	// 先落后台任务能自己读的临时文件：整个包不能读进内存
	tmp, err := os.CreateTemp(``, `gopanel-import-*`)
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	tmpPath := tmp.Name()
	if _, err := io.Copy(tmp, io.LimitReader(src, maxPackageSize)); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		httperr.Internal(c, err)
		return
	}
	_ = tmp.Close()
	// 临时文件所有权交给任务：这里不能 defer 删，否则后台任务还没读到包就没了
	taskID, err := assetpacksvc.ImportTask(tmpPath, isAdmin(c))
	switch {
	case err == nil:
		response.Success(c, "操作成功", taskdata.TaskMessageStartResponse{TaskID: taskID, Message: "导入任务已创建"})
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.Conflict(c, "已有导入任务进行中，请等待其完成")
	default:
		httperr.Internal(c, err)
	}
}

// readPackage 把上传内容落到临时文件并解析成包；返回清理函数。
func (h *Handler) readPackage(c *gin.Context) (*assetpack.Package, func(), error) {
	fh, err := c.FormFile(`file`)
	if err != nil {
		return nil, func() {}, fmt.Errorf(`请选择导入包文件`)
	}
	if fh.Size > maxPackageSize {
		return nil, func() {}, fmt.Errorf(`导入包过大（上限 %d 字节）`, maxPackageSize)
	}
	src, err := fh.Open()
	if err != nil {
		return nil, func() {}, fmt.Errorf(`读取上传文件失败`)
	}
	defer func() { _ = src.Close() }()
	tmp, err := os.CreateTemp(``, `gopanel-validate-*`)
	if err != nil {
		return nil, func() {}, fmt.Errorf(`创建临时文件失败: %v`, err)
	}
	path := tmp.Name()
	cleanup := func() { _ = os.Remove(path) }
	if _, err := io.Copy(tmp, io.LimitReader(src, maxPackageSize)); err != nil {
		_ = tmp.Close()
		cleanup()
		return nil, func() {}, fmt.Errorf(`保存上传文件失败: %v`, err)
	}
	_ = tmp.Close()
	pkg, drop, err := assetpacksvc.LoadPackage(path, os.TempDir())
	if err != nil {
		cleanup()
		return nil, func() {}, err
	}
	return pkg, func() { drop(); cleanup() }, nil
}

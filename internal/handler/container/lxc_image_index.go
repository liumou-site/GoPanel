package container

// lxc_image_index.go LXC 镜像索引接口：本地同步 + 本地查询。
//
// 镜像站索引有数万行，全量落到宿主本地 JSON；页面上的搜索、筛选、翻页都只
// 读本地文件，只有点“同步索引”时才访问镜像站。

import (
	"context"
	"strconv"
	"strings"
	"time"

	containermodel "cnb.cool/liumou178/GoPanel/internal/model/container"

	lxcapi "cnb.cool/liumou178/GoPanel/internal/service/container/lxcapi"
	containersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
	"cnb.cool/liuyi178/library/response"
	"github.com/gin-gonic/gin"
)

// lxcIndexResponse 索引查询响应：分页结果 + 筛选维度。
type lxcIndexResponse struct {
	Page   lxcapi.IndexPage   `json:"page"`
	Facets lxcapi.IndexFacets `json:"facets"`
}

// LxcImageIndex 查询本地 LXC 镜像索引。
//
// @Summary 查询 LXC 镜像索引
// @Description 在本地索引上按关键字 / 发行版 / 架构 / 变体过滤并分页
// @Tags container
// @Produce json
// @Param q query string false "关键字（发行版/版本/架构/变体）"
// @Param dist query string false "发行版精确过滤"
// @Param arch query string false "架构精确过滤"
// @Param variant query string false "变体精确过滤"
// @Param page query int false "页码，默认 1"
// @Param page_size query int false "每页条数，默认 20，最大 200"
// @Success 200 {object} response.Response "索引分页结果"
// @Router /manager/container/lxc_image_index [get]
func (h *Handler) LxcImageIndex(c *gin.Context) {
	if !requireLXCImages(c) {
		return
	}
	query := lxcapi.IndexQuery{
		Q:        c.Query(`q`),
		Dist:     c.Query(`dist`),
		Arch:     c.Query(`arch`),
		Variant:  c.Query(`variant`),
		Page:     atoiDefault(c.Query(`page`), 1),
		PageSize: atoiDefault(c.Query(`page_size`), 20),
	}
	page, err := lxcapi.SearchIndex(query)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	facets, err := lxcapi.LoadFacets()
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", lxcIndexResponse{Page: page, Facets: facets})
}

// lxcIndexSyncRequest 同步索引请求体。
type lxcIndexSyncRequest struct {
	Mirror string `json:"mirror"`
}

// LxcImageIndexSync 从镜像站同步全量 LXC 镜像索引到本地。
//
// @Summary 同步 LXC 镜像索引
// @Description 拉取镜像站 index-system 全量清单并覆盖本地索引文件
// @Tags container
// @Accept json
// @Produce json
// @Param body body lxcIndexSyncRequest false "镜像站（留空用当前设置）"
// @Success 200 {object} response.Response "同步结果"
// @Router /manager/container/lxc_image_index_sync [post]
func (h *Handler) LxcImageIndexSync(c *gin.Context) {
	if !requireLXCImages(c) {
		return
	}
	var req lxcIndexSyncRequest
	_ = c.ShouldBindJSON(&req)
	mirror := strings.TrimSpace(req.Mirror)
	if strings.Compare(mirror, ``) == 0 {
		mirror = containersettings.LXCMirrorGet().Mirror
	}
	// 镜像站索引在网络差时可能很慢；给足 5 分钟，超时由 ctx 结束请求。
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Minute)
	defer cancel()
	snap, err := lxcapi.SyncIndex(ctx, mirror)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", containermodel.LXCIndexSyncResponse{Mirror: snap.Mirror, FetchedAt: snap.FetchedAt, Count: snap.Count})
}

// atoiDefault 解析整型查询参数，非法值用默认值兜底。
func atoiDefault(raw string, def int) int {
	if strings.Compare(raw, ``) == 0 {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	return n
}

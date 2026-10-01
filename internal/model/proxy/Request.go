// Request.go 反向代理域的写操作请求体（入参）。
//
// 新增/编辑直接以 ReverseProxy 实体接收请求体（绑定项经 UpstreamBind 维护），
// 本域暂无独立请求类型；BindItem 定义在 Responses.go（详情视图复用）。
package proxy

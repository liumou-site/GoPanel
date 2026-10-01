// model.go 配置路径域的领域说明。
//
// 面板需要知道 nginx / caddy 的配置目录与站点目录真实位置，
// 解析结果携带来源（custom / auto / default）与候选清单，便于前端展示与排错。
package configpath

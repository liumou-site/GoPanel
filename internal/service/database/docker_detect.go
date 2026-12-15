// docker_detect.go 本机数据库容器探测（多引擎聚合）。
//
// 容器管理域支持 Docker / Podman / Kiri / LXC 等多引擎，数据库实例绑定的是
// 容器名而不是「当前默认引擎」。探测必须遍历全部可连引擎，并在每条结果上
// 标注引擎类型与所属用户，前端才能在同一份列表里区分同名容器。
package database

import (
	"context"
	"errors"
	"strings"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"

	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// listDatabaseContainers 探测全部可连引擎中运行中的数据库容器。
func listDatabaseContainers(dbType string) ([]ContainerProbe, error) {
	targets, err := containersvc.ListRuntimeTargets()
	if err != nil {
		return nil, err
	}
	if len(targets) == 0 {
		return nil, errors.New(`本机没有可用的容器引擎端点`)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	probes := make([]ContainerProbe, 0, 16)
	success := 0
	var firstErr error
	for _, target := range targets {
		// 单个引擎不可达不能拖垮整张列表：每个端点单独限时，失败后继续下一个。
		itemCtx, itemCancel := context.WithTimeout(ctx, 10*time.Second)
		items, perr := probeContainersAt(itemCtx, target, dbType)
		itemCancel()
		if perr != nil {
			if firstErr == nil {
				firstErr = perr
			}
			logger.Warn(`数据库容器探测时引擎不可用`,
				zap.String(`engine`, target.Kind), zap.String(`endpoint`, target.Endpoint),
				zap.Error(perr))
			continue
		}
		success++
		probes = append(probes, items...)
	}
	if success == 0 && firstErr != nil {
		return nil, errors.New(`容器列表获取失败: ` + firstErr.Error())
	}
	return probes, nil
}

// probeContainersAt 探测单个引擎端点上的数据库容器。
func probeContainersAt(ctx context.Context, target containersvc.RuntimeTarget, dbType string) ([]ContainerProbe, error) {
	cli, err := containersvc.NewClientAt(target.Endpoint)
	if err != nil {
		return nil, err
	}
	defer func() { _ = cli.Close() }()
	containers, err := cli.ContainerList(ctx, client.ContainerListOptions{All: false})
	if err != nil {
		return nil, err
	}
	// Valkey 与 Redis 协议兼容：镜像识别与凭据解析统一按 redis 口径，
	// 否则以 valkey 类型探测时匹配不到容器、也解析不出 requirepass。
	credType := dbType
	if strings.EqualFold(credType, `valkey`) {
		credType = `redis`
	}
	probes := make([]ContainerProbe, 0, len(containers.Items))
	for _, c := range containers.Items {
		if !databaseImageMatch(credType, c.Image) {
			continue
		}
		names := ``
		if len(c.Names) > 0 {
			names = strings.TrimPrefix(c.Names[0], `/`)
		}
		port := uint(0)
		for _, p := range c.Ports {
			if p.PublicPort > 0 {
				port = uint(p.PublicPort)
				break
			}
		}
		probe := ContainerProbe{
			ContainerID: c.ID, ContainerName: names,
			Engine: target.Kind, EngineOwner: target.Owner, EngineEndpoint: target.Endpoint,
			Image: c.Image, Port: port, State: string(c.State),
		}
		// 从容器详情解析管理凭据（inspect 失败仅记录，不影响列表）
		if info, ierr := cli.ContainerInspect(ctx, c.ID, client.ContainerInspectOptions{}); ierr == nil {
			cred := credentialsFromContainer(credType, info.Container)
			probe.Username, probe.Password, probe.InitialDB = cred.Username, cred.Password, cred.InitialDB
		} else {
			logger.Debug(`容器详情读取失败，跳过凭据填充`,
				zap.String(`container`, names), zap.String(`engine`, target.Kind),
				zap.Error(ierr))
		}
		probes = append(probes, probe)
	}
	return probes, nil
}

// databaseImageMatch 按镜像名识别数据库类型（与历史口径一致）。
func databaseImageMatch(credType, image string) bool {
	image = strings.ToLower(image)
	switch credType {
	case `mysql`, `mariadb`:
		return strings.Contains(image, `mysql`) || strings.Contains(image, `mariadb`)
	case `postgresql`:
		return strings.Contains(image, `postgres`)
	case `redis`:
		return strings.Contains(image, `redis`) || strings.Contains(image, `valkey`)
	case `mongodb`:
		return strings.Contains(image, `mongo`)
	default:
		return false
	}
}

// container_events.go Docker Engine 最近事件读取。
//
// 只读取当前（或指定）引擎的短时间窗口事件，用于页面展示 die / oom /
// health_status 等运行态变化；不把事件流常驻到数据库，避免无界增长。
package container

import (
	"context"
	"sort"
	"time"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"

	"github.com/moby/moby/client"
)

// ListContainerEvents 读取指定引擎最近一小时的事件，按时间倒序返回。
func (s *Service) ListContainerEvents(kind, endpoint string, limit int) ([]containerdata.ContainerEvent, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	target, err := resolveCapabilityTarget(kind, endpoint)
	if err != nil {
		return nil, err
	}
	caps, err := s.EngineCapabilities(target.Kind, target.Endpoint)
	if err != nil {
		return nil, err
	}
	if feature, ok := caps.Features[containerdata.CapContainerEvents]; !ok || !feature.Enabled {
		return nil, &containerdata.FeatureDisabledError{Feature: containerdata.CapContainerEvents, Reason: feature.Reason}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	cli, err := target.client()
	if err != nil {
		return nil, err
	}
	defer func() { _ = cli.Close() }()
	stream := cli.Events(ctx, client.EventsListOptions{
		Since: time.Now().Add(-time.Hour).Format(time.RFC3339),
	})
	items := make([]containerdata.ContainerEvent, 0, limit)
	for len(items) < limit {
		select {
		case <-ctx.Done():
			// 事件流是长连接：窗口到期没有新事件不是错误，已收集到的照常返回。
			sort.Slice(items, func(i, j int) bool { return items[i].TimeNano > items[j].TimeNano })
			return items, nil
		case err := <-stream.Err:
			if err != nil && len(items) == 0 {
				return nil, err
			}
			sort.Slice(items, func(i, j int) bool { return items[i].TimeNano > items[j].TimeNano })
			return items, nil
		case msg := <-stream.Messages:
			items = append(items, containerdata.ContainerEvent{
				Time: msg.Time, TimeNano: msg.TimeNano,
				Type: string(msg.Type), Action: string(msg.Action),
				ActorID: msg.Actor.ID, ActorName: msg.Actor.Attributes[`name`],
				Attributes: msg.Actor.Attributes, Engine: target.Kind,
			})
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].TimeNano > items[j].TimeNano })
	return items, nil
}

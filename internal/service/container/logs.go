// logs.go 容器 / 编排日志流式机制：目标解析、多容器合流与逐行输出。
//
// REST 一次性拉取与参数校验见 logs_query.go；WS 流入口见 logstream.go。
// Docker 多路复用流统一用 stdcopy.StdCopy 拆帧（TTY 容器为原始流，无需拆帧）；
// 编排项目多容器合流时每行带 [容器名] 前缀，follow 模式下并发合流。
package container

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/client"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
)

// logTarget 单个日志流目标（容器 ID / 名称 + 展示名）。
type logTarget struct {
	ID   string
	Name string
}

// streamParams 日志流拉取参数（streamSequential / streamConcurrent / streamOne 共用传参）。
type streamParams struct {
	// cli Docker 客户端（调用方构建）
	cli *client.Client
	// targets 日志流目标列表
	targets []logTarget
	// query 查询参数（已归一化）
	query containerdata.LogQuery
	// prefix 多容器时每行加 [容器名] 前缀
	prefix bool
	// sink 逐行回调
	sink func(containerdata.LogLine)
}

// scanParams 行扫描参数（scanLogLines 传参）。
type scanParams struct {
	// container 来源容器名
	container string
	// prefix 每行加 [容器名] 前缀
	prefix bool
	// sink 逐行回调
	sink func(containerdata.LogLine)
}

// logTargets 解析查询目标：单容器，或编排项目下的容器列表（按名称排序）。
func (s *Service) logTargets(ctx context.Context, cli *client.Client, q containerdata.LogQuery) ([]logTarget, error) {
	if strings.Compare(q.Type, `container`) == 0 {
		return []logTarget{{ID: q.Container, Name: q.Container}}, nil
	}
	list, err := cli.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return nil, err
	}
	targets := make([]logTarget, 0, len(list.Items))
	for _, c := range list.Items {
		if strings.Compare(c.Labels[composeLabelProject], q.Compose) != 0 {
			continue
		}
		name := q.Compose
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], `/`)
		}
		targets = append(targets, logTarget{ID: c.ID, Name: name})
	}
	if len(targets) == 0 {
		return nil, fmt.Errorf(`编排项目 %s 下没有容器`, q.Compose)
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i].Name < targets[j].Name })
	return targets, nil
}

// composeLogClient 编排日志的目标引擎客户端：显式 endpoint 优先，留空为默认引擎。
func (s *Service) composeLogClient(q containerdata.LogQuery) (*client.Client, error) {
	if strings.Compare(strings.TrimSpace(q.Endpoint), ``) == 0 {
		return s.Client()
	}
	target, err := composeTarget(q.Endpoint)
	if err != nil {
		return nil, err
	}
	return target.client()
}

// StreamLogs 按查询持续推送日志到 sink（WS 流与 REST 拉取的统一入口）。
// 多容器 + follow 时并发合流；单容器或多容器非 follow 时顺序读取。
func (s *Service) StreamLogs(ctx context.Context, q containerdata.LogQuery, sink func(containerdata.LogLine)) error {
	if err := NormalizeLogQuery(&q); err != nil {
		return err
	}
	var cli *client.Client
	var err error
	if strings.Compare(q.Type, `container`) == 0 {
		cli, err = s.clientForRef(q.Container)
	} else {
		cli, err = s.composeLogClient(q)
	}
	if err != nil {
		return err
	}
	defer func() { _ = cli.Close() }()
	targets, err := s.logTargets(ctx, cli, q)
	if err != nil {
		return err
	}
	p := streamParams{cli: cli, targets: targets, query: q, prefix: len(targets) > 1, sink: sink}
	if len(targets) == 1 || !q.Follow {
		return s.streamSequential(ctx, p)
	}
	return s.streamConcurrent(ctx, p)
}

// streamSequential 顺序读取目标日志（非 follow 或单容器）。
// 编排多容器时单个容器失败写入错误行继续，单容器失败直接返回错误。
func (s *Service) streamSequential(ctx context.Context, p streamParams) error {
	for _, t := range p.targets {
		if err := s.streamOne(ctx, p, t); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if len(p.targets) == 1 {
				return err
			}
			p.sink(containerdata.LogLine{Container: t.Name, Data: `[` + t.Name + `] 读取日志失败: ` + err.Error()})
		}
	}
	return nil
}

// streamConcurrent 并发合流多个容器的 follow 日志（每行带来源容器名）。
func (s *Service) streamConcurrent(ctx context.Context, p streamParams) error {
	lines := make(chan containerdata.LogLine, 256)
	var wg sync.WaitGroup
	for _, t := range p.targets {
		wg.Add(1)
		go func(t logTarget) {
			defer wg.Done()
			line := func(l containerdata.LogLine) {
				select {
				case lines <- l:
				case <-ctx.Done():
				}
			}
			one := streamParams{cli: p.cli, query: p.query, prefix: true, sink: line}
			if err := s.streamOne(ctx, one, t); err != nil && ctx.Err() == nil {
				line(containerdata.LogLine{Container: t.Name, Data: `[` + t.Name + `] 读取日志失败: ` + err.Error()})
			}
		}(t)
	}
	go func() {
		wg.Wait()
		close(lines)
	}()
	for l := range lines {
		p.sink(l)
	}
	return ctx.Err()
}

// streamOne 打开单个容器日志流并按行输出（prefix 为真时每行加 [容器名] 前缀）。
// 非 follow 读完返回 nil；ctx 取消返回 ctx.Err()。
func (s *Service) streamOne(ctx context.Context, p streamParams, t logTarget) error {
	info, err := p.cli.ContainerInspect(ctx, t.ID, client.ContainerInspectOptions{})
	if err != nil {
		return fmt.Errorf(`查询容器 %s 失败: %v`, t.Name, err)
	}
	tty := info.Container.Config != nil && info.Container.Config.Tty
	opts := client.ContainerLogsOptions{
		ShowStdout: true, ShowStderr: true,
		Follow:     p.query.Follow,
		Timestamps: p.query.Timestamps,
	}
	if p.query.Tail > 0 {
		opts.Tail = strconv.Itoa(p.query.Tail)
	}
	if v := strings.TrimSpace(p.query.Since); strings.Compare(v, ``) != 0 && strings.Compare(v, `all`) != 0 {
		opts.Since = v
	}
	if v := strings.TrimSpace(p.query.Until); strings.Compare(v, ``) != 0 {
		opts.Until = v
	}
	reader, err := p.cli.ContainerLogs(ctx, t.ID, opts)
	if err != nil {
		return fmt.Errorf(`打开容器 %s 日志失败: %v`, t.Name, err)
	}
	defer func() { _ = reader.Close() }()

	sp := scanParams{container: t.Name, prefix: p.prefix, sink: p.sink}
	if tty {
		return scanLogLines(ctx, reader, sp)
	}
	// 非 TTY 容器：stdout/stderr 多路复用流，需拆 8 字节帧头
	pr, pw := io.Pipe()
	go func() {
		_, copyErr := stdcopy.StdCopy(pw, pw, reader)
		pw.CloseWithError(copyErr)
	}()
	defer func() { _ = pr.Close() }()
	return scanLogLines(ctx, pr, sp)
}

// scanLogLines 逐行读取日志流并回调（prefix 为真时每行加 [容器名] 前缀）。
func scanLogLines(ctx context.Context, r io.Reader, p scanParams) error {
	prefix := ``
	if p.prefix {
		prefix = `[` + p.container + `] `
	}
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), logLineMax)
	for scanner.Scan() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		p.sink(containerdata.LogLine{Container: p.container, Data: prefix + scanner.Text()})
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return scanner.Err()
}

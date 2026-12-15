// redis.go Redis 客户端：统一远程（go-redis）与本地（容器 exec redis-cli）操作。
//
// 参考 1Panel agent/utils/redis/redis.go 与 service/database_redis.go：
// 配置读取/修改、密码修改、持久化配置、运行状态。
package database

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// redisExec Redis 命令执行器。
type redisExec struct {
	cli       *redis.Client // 远程模式连接（nil 时走容器）
	container string        // 本地容器名
	endpoint  string        // 容器所属引擎端点
	password  string        // 本地容器密码
	timeout   uint          // 超时（秒）
}

// ctx 返回带超时的 context。
func (e *redisExec) ctx() (context.Context, context.CancelFunc) {
	timeout := e.timeout
	if timeout == 0 {
		timeout = 30
	}
	return context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
}

// Config 读取配置项（CONFIG GET）。
func (e *redisExec) Config(keys ...string) (map[string]string, error) {
	if e.cli != nil {
		ctx, cancel := e.ctx()
		defer cancel()
		// go-redis v9 ConfigGet 直接返回 map[string]string
		return e.cli.ConfigGet(ctx, strings.Join(keys, ` `)).Result()
	}
	// 本地模式：redis-cli CONFIG GET
	out, code, err := e.execCli([]string{`CONFIG`, `GET`, strings.Join(keys, ` `)})
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, errors.New(strings.TrimSpace(out))
	}
	return parseRedisConfig(out), nil
}

// parseRedisConfig 解析 redis-cli CONFIG GET 输出（k v k v 行式）。
func parseRedisConfig(out string) map[string]string {
	fields := strings.Fields(out)
	res := map[string]string{}
	for i := 0; i+1 < len(fields); i += 2 {
		res[fields[i]] = fields[i+1]
	}
	return res
}

// SetConfig 修改配置项（CONFIG SET）。
func (e *redisExec) SetConfig(key, value string) error {
	if e.cli != nil {
		ctx, cancel := e.ctx()
		defer cancel()
		return e.cli.ConfigSet(ctx, key, value).Err()
	}
	out, code, err := e.execCli([]string{`CONFIG`, `SET`, key, value})
	if err != nil {
		return err
	}
	if code != 0 {
		return errors.New(strings.TrimSpace(out))
	}
	return nil
}

// ChangePassword 修改密码（CONFIG SET requirepass + AUTH 校验）。
func (e *redisExec) ChangePassword(newPassword string) error {
	if err := e.SetConfig(`requirepass`, newPassword); err != nil {
		return err
	}
	// 修改后立即用新密码校验连通性
	ctx, cancel := e.ctx()
	defer cancel()
	if e.cli != nil {
		e.cli.Options().Password = newPassword
		return e.cli.Ping(ctx).Err()
	}
	e.password = newPassword
	_, code, err := e.execCli([]string{`AUTH`, newPassword})
	if err != nil {
		return err
	}
	if code != 0 {
		return errors.New(`新密码校验失败`)
	}
	return nil
}

// Status 读取运行状态（INFO）。
func (e *redisExec) Status() (map[string]string, error) {
	if e.cli != nil {
		ctx, cancel := e.ctx()
		defer cancel()
		info, err := e.cli.Info(ctx).Result()
		if err != nil {
			return nil, err
		}
		return parseRedisInfo(info), nil
	}
	out, code, err := e.execCli([]string{`INFO`})
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, errors.New(strings.TrimSpace(out))
	}
	return parseRedisInfo(out), nil
}

// parseRedisInfo 解析 INFO 输出（key:value 行，跳过 # 分段标题）。
func parseRedisInfo(info string) map[string]string {
	res := map[string]string{}
	for _, line := range strings.Split(info, "\n") {
		line = strings.TrimSpace(line)
		if strings.Compare(line, ``) == 0 || strings.HasPrefix(line, `#`) {
			continue
		}
		idx := strings.Index(line, `:`)
		if idx <= 0 {
			continue
		}
		res[strings.TrimSpace(line[:idx])] = strings.TrimSpace(line[idx+1:])
	}
	return res
}

// Close 释放远程连接（容器模式无连接可释放）。
func (e *redisExec) Close() {
	if e.cli != nil {
		_ = e.cli.Close()
	}
}

// execCli 本地模式执行 redis-cli。
func (e *redisExec) execCli(args []string) (string, int, error) {
	cmd := append([]string{`redis-cli`, `--no-auth-warning`}, args...)
	ctx, cancel := e.ctx()
	defer cancel()
	env := []string{}
	if strings.Compare(e.password, ``) != 0 {
		env = append(env, `REDISCLI_AUTH=`+e.password)
	}
	return execInContainer(ctx, &execParams{Container: e.container, Endpoint: e.endpoint, Cmd: cmd, Env: env})
}

// 常见状态键名。
const (
	redisKeyTcpPort          = `tcp_port`
	redisKeyUptimeInDays     = `uptime_in_days`
	redisKeyConnectedClients = `connected_clients`
	redisKeyUsedMemory       = `used_memory`
	redisKeyUsedMemoryRss    = `used_memory_rss`
	redisKeyUsedMemoryPeak   = `used_memory_peak`
	redisKeyMemFragRatio     = `mem_fragmentation_ratio`
	redisKeyTotalConns       = `total_connections_received`
	redisKeyTotalCommands    = `total_commands_processed`
	redisKeyOpsPerSec        = `instantaneous_ops_per_sec`
	redisKeyKeyspaceHits     = `keyspace_hits`
	redisKeyKeyspaceMisses   = `keyspace_misses`
)

// PickStatus 从 INFO 结果中提取关键状态字段。
func PickStatus(info map[string]string) map[string]string {
	keys := []string{
		redisKeyTcpPort, redisKeyUptimeInDays, redisKeyConnectedClients,
		redisKeyUsedMemory, redisKeyUsedMemoryRss, redisKeyUsedMemoryPeak,
		redisKeyMemFragRatio, redisKeyTotalConns, redisKeyTotalCommands,
		redisKeyOpsPerSec, redisKeyKeyspaceHits, redisKeyKeyspaceMisses,
	}
	out := map[string]string{}
	for _, k := range keys {
		if v, ok := info[k]; ok {
			out[k] = v
		}
	}
	return out
}

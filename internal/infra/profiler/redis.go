package profiler

import (
	"context"
	"fmt"
	"strings"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

type RedisHook struct{}

func (RedisHook) DialHook(next goredis.DialHook) goredis.DialHook { return next }

func (RedisHook) ProcessHook(next goredis.ProcessHook) goredis.ProcessHook {
	return func(ctx context.Context, cmd goredis.Cmder) error {
		started := time.Now()
		err := next(ctx, cmd)
		event := RedisEvent{
			Command:    strings.ToUpper(cmd.Name()),
			Args:       redisArgs(cmd.Args()),
			DurationMs: millis(time.Since(started)),
			StartedAt:  started.Format(time.RFC3339Nano),
		}
		if err != nil && err != goredis.Nil {
			event.Error = err.Error()
		}
		RecordRedis(ctx, event)
		return err
	}
}

func (RedisHook) ProcessPipelineHook(next goredis.ProcessPipelineHook) goredis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []goredis.Cmder) error {
		started := time.Now()
		err := next(ctx, cmds)
		names := make([]string, 0, len(cmds))
		for _, cmd := range cmds {
			names = append(names, strings.ToUpper(cmd.Name()))
		}
		event := RedisEvent{
			Command:    "PIPELINE",
			Args:       names,
			DurationMs: millis(time.Since(started)),
			StartedAt:  started.Format(time.RFC3339Nano),
		}
		if err != nil && err != goredis.Nil {
			event.Error = err.Error()
		}
		RecordRedis(ctx, event)
		return err
	}
}

func redisArgs(args []interface{}) []string {
	out := make([]string, 0, len(args))
	for i, arg := range args {
		value := fmt.Sprint(arg)
		if i > 0 && looksSensitiveRedisArg(args[0]) {
			value = "[redacted]"
		}
		if len(value) > 120 {
			value = value[:120] + "..."
		}
		out = append(out, value)
	}
	return out
}

func looksSensitiveRedisArg(cmd any) bool {
	name := strings.ToLower(fmt.Sprint(cmd))
	return name == "auth" || strings.Contains(name, "password") || strings.Contains(name, "token") || strings.Contains(name, "secret")
}

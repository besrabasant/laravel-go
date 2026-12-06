// SPDX-License-Identifier: MIT
// Version: 1.0.0

package wake

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	rds "github.com/redis/go-redis/v9"
	socketRedis "github.com/zishang520/socket.io/adapters/redis/v3"
	"github.com/zishang520/socket.io/adapters/redis/v3/adapter"
	"github.com/zishang520/socket.io/servers/socket/v3"
)

// configureSharedSocketIOAdapter opts into cross-instance room broadcasts when Redis is configured.
func configureSharedSocketIOAdapter(ctx context.Context, options *socket.ServerOptions, redisURL string) (func() error, error) {
	if strings.TrimSpace(redisURL) == "" {
		return nil, nil
	}
	client, err := newSocketIORedisClient(ctx, redisURL)
	if err != nil {
		return nil, err
	}
	options.SetAdapter(&adapter.RedisAdapterBuilder{Redis: client, Opts: &adapter.RedisAdapterOptions{}})
	return client.Client.Close, nil
}

// newSocketIORedisClient validates and verifies the shared adapter connection before serving sockets.
func newSocketIORedisClient(ctx context.Context, redisURL string) (*socketRedis.RedisClient, error) {
	options, err := rds.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("parse shared Socket.IO Redis URL: invalid URL")
	}
	client := rds.NewClient(options)
	if err := pingSocketIORedis(ctx, client); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("connect shared Socket.IO Redis adapter: %w", err)
	}
	adapterClient := socketRedis.NewRedisClient(ctx, client)
	adapterClient.On("error", logSocketIORedisFailure)
	return adapterClient, nil
}

// logSocketIORedisFailure exposes adapter transport failures to application monitoring.
func logSocketIORedisFailure(arguments ...any) {
	slog.Error("shared Socket.IO Redis adapter failure", "details", arguments)
}

// pingSocketIORedis bounds startup validation so a misconfigured cluster cannot hang boot.
func pingSocketIORedis(ctx context.Context, client *rds.Client) error {
	pingContext, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return client.Ping(pingContext).Err()
}

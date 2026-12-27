// SPDX-License-Identifier: AGPL-3.0-or-later

package redissrv

import (
	"context"
	"crypto/tls"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/redis/go-redis/v9"
)

// Service wraps Redis operations with scan limits and dangerous-command controls.
type Service struct {
	MaxScanCount       int
	MaxValueItems      int
	DisableDangerous   bool
}

// New creates a Redis service with safe defaults.
func New(disableDangerous bool) *Service {
	return &Service{
		MaxScanCount:     1000,
		MaxValueItems:    200,
		DisableDangerous: disableDangerous,
	}
}

// Client builds a go-redis client from a connection definition.
func Client(c model.Connection) (*redis.Client, error) {
	opts := &redis.Options{
		Addr:     fmt.Sprintf("%s:%d", c.Host, c.Port),
		Password: c.Password,
		DB:            c.RedisDB,
		DialTimeout:   5 * time.Second,
		ReadTimeout:   5 * time.Second,
		WriteTimeout:  5 * time.Second,
	}
	if c.TLS {
		opts.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	return redis.NewClient(opts), nil
}

// Ping verifies connectivity.
func Ping(ctx context.Context, c model.Connection) error {
	client, err := Client(c)
	if err != nil {
		return err
	}
	defer client.Close()
	return client.Ping(ctx).Err()
}

// Keys performs a bounded SCAN (KEYS is never used).
func (s *Service) Keys(ctx context.Context, c model.Connection, cursor uint64, match string, count int64) ([]model.RedisKeyInfo, uint64, error) {
	client, err := Client(c)
	if err != nil {
		return nil, 0, err
	}
	defer client.Close()
	if match == "" {
		match = "*"
	}
	if count <= 0 {
		count = 100
	}
	if max := int64(s.MaxScanCount); count > max {
		count = max
	}
	keys, next, err := client.Scan(ctx, cursor, match, count).Result()
	if err != nil {
		return nil, 0, err
	}
	out := make([]model.RedisKeyInfo, 0, len(keys))
	for _, k := range keys {
		kt, err := client.Type(ctx, k).Result()
		if err != nil {
			continue
		}
		ttl, _ := client.TTL(ctx, k).Result()
		item := model.RedisKeyInfo{Key: k, Type: kt, TTL: int64(ttl.Seconds())}
		if ttl == -1*time.Nanosecond {
			item.TTL = -1
		} else if ttl < 0 {
			item.TTL = -2
		}
		out = append(out, item)
	}
	return out, next, nil
}

// GetValue reads a bounded representation of a key by its Redis type.
func (s *Service) GetValue(ctx context.Context, c model.Connection, key string, limit int64) (model.RedisValue, error) {
	client, err := Client(c)
	if err != nil {
		return model.RedisValue{}, err
	}
	defer client.Close()
	if limit <= 0 {
		limit = int64(s.MaxValueItems)
	}
	if limit > int64(s.MaxValueItems) {
		limit = int64(s.MaxValueItems)
	}
	kt, err := client.Type(ctx, key).Result()
	if err != nil {
		return model.RedisValue{}, err
	}
	if kt == "none" {
		return model.RedisValue{}, fmt.Errorf("key not found: %s", key)
	}
	ttl, _ := client.TTL(ctx, key).Result()
	ttlSec := int64(ttl.Seconds())
	if ttl == -1*time.Nanosecond {
		ttlSec = -1
	}
	res := model.RedisValue{Key: key, Type: kt, TTL: ttlSec}
	switch kt {
	case "string":
		val, err := client.Get(ctx, key).Result()
		if err != nil {
			return res, err
		}
		res.Value = truncate(val, 64*1024)
	case "hash":
		items, _, err := client.HScan(ctx, key, 0, "*", limit).Result()
		if err != nil {
			return res, err
		}
		for i := 0; i+1 < len(items); i += 2 {
			res.Items = append(res.Items, items[i]+" : "+items[i+1])
		}
		res.Total, _ = client.HLen(ctx, key).Result()
	case "list":
		items, err := client.LRange(ctx, key, 0, limit-1).Result()
		if err != nil {
			return res, err
		}
		res.Items = items
		res.Total, _ = client.LLen(ctx, key).Result()
	case "set":
		items, _, err := client.SScan(ctx, key, 0, "*", limit).Result()
		if err != nil {
			return res, err
		}
		res.Items = items
		res.Total, _ = client.SCard(ctx, key).Result()
	case "zset":
		items, err := client.ZRangeWithScores(ctx, key, 0, limit-1).Result()
		if err != nil {
			return res, err
		}
		for _, z := range items {
			res.Items = append(res.Items, fmt.Sprintf("%v : %g", z.Member, z.Score))
		}
		res.Total, _ = client.ZCard(ctx, key).Result()
	default:
		res.Value = fmt.Sprintf("unsupported type: %s", kt)
	}
	return res, nil
}

// SetTTL sets or clears a key's TTL. Use ttl=-1 to persist, ttl=0 to only query.
func (s *Service) SetTTL(ctx context.Context, c model.Connection, key string, ttl int64) (int64, error) {
	client, err := Client(c)
	if err != nil {
		return 0, err
	}
	defer client.Close()
	switch {
	case ttl == 0:
		d, err := client.TTL(ctx, key).Result()
		if err != nil {
			return 0, err
		}
		if d == -1*time.Nanosecond {
			return -1, nil
		}
		return int64(d.Seconds()), nil
	case ttl < 0:
		ok, err := client.Persist(ctx, key).Result()
		if err != nil {
			return 0, err
		}
		if !ok {
			return 0, fmt.Errorf("key does not exist or has no TTL: %s", key)
		}
		return -1, nil
	default:
		ok, err := client.Expire(ctx, key, time.Duration(ttl)*time.Second).Result()
		if err != nil {
			return 0, err
		}
		if !ok {
			return 0, fmt.Errorf("key does not exist: %s", key)
		}
		return ttl, nil
	}
}

// Info returns INFO, DBSIZE and selected fields as a compact map.
func (s *Service) Info(ctx context.Context, c model.Connection) (map[string]string, error) {
	client, err := Client(c)
	if err != nil {
		return nil, err
	}
	defer client.Close()
	info, err := client.Info(ctx).Result()
	if err != nil {
		return nil, err
	}
	out := map[string]string{"raw": truncate(info, 32*1024)}
	for _, line := range strings.Split(info, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if i := strings.IndexByte(line, ':'); i > 0 {
			out[line[:i]] = line[i+1:]
		}
	}
	size, err := client.DBSize(ctx).Result()
	if err == nil {
		out["db_size"] = strconv.FormatInt(size, 10)
	}
	return out, nil
}

// Delete deletes keys with optional dangerous-operation enforcement.
func (s *Service) Delete(ctx context.Context, c model.Connection, keys []string, force bool) (int64, error) {
	if len(keys) == 0 {
		return 0, fmt.Errorf("no keys supplied")
	}
	if !force {
		return 0, fmt.Errorf("deleting keys requires confirmation (force)")
	}
	client, err := Client(c)
	if err != nil {
		return 0, err
	}
	defer client.Close()
	return client.Del(ctx, keys...).Result()
}

// Flush executes FLUSHDB or FLUSHALL after explicit confirmation.
func (s *Service) Flush(ctx context.Context, c model.Connection, all, force bool) error {
	if s.DisableDangerous {
		return fmt.Errorf("dangerous Redis operations are disabled by configuration")
	}
	if !force {
		return fmt.Errorf("flush requires explicit confirmation (force)")
	}
	client, err := Client(c)
	if err != nil {
		return err
	}
	defer client.Close()
	if all {
		return client.FlushAll(ctx).Err()
	}
	return client.FlushDB(ctx).Err()
}

var reDangerous = regexp.MustCompile(`(?i)^\s*(FLUSHALL|FLUSHDB|DEL|UNLINK|SCRIPT\s+FLUSH|DEBUG|CONFIG\s+SET|SHUTDOWN)\b`)

// IsDangerous reports whether a command or intent is destructive.
func IsDangerous(command string) bool { return reDangerous.MatchString(command) }

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "...[truncated]"
}

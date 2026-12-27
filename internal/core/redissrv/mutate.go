// SPDX-License-Identifier: AGPL-3.0-or-later

package redissrv

import (
	"context"
	"errors"
	"time"

	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/redis/go-redis/v9"
)

// ValueEdit describes a typed Redis value mutation.
type ValueEdit struct {
	Type   string  `json:"type"`
	Key    string  `json:"key"`
	Value  string  `json:"value,omitempty"`
	Field  string  `json:"field,omitempty"`
	Member string  `json:"member,omitempty"`
	Score  float64 `json:"score,omitempty"`
	Index  int64   `json:"index,omitempty"`
	Action string  `json:"action,omitempty"` // list: push|set|remove
	Delete bool    `json:"delete,omitempty"`
	TTL    int64   `json:"ttl,omitempty"`
}

// ApplyValueEdit dispatches a typed write to the appropriate Redis command.
func (s *Service) ApplyValueEdit(ctx context.Context, c model.Connection, in ValueEdit) error {
	if in.Key == "" {
		return errors.New("key is required")
	}
	if in.Delete && s.DisableDangerous {
		return errors.New("dangerous Redis operations are disabled by configuration")
	}
	client, err := Client(c)
	if err != nil {
		return err
	}
	defer client.Close()
	switch in.Type {
	case "string":
		return s.setString(ctx, client, in)
	case "hash":
		return s.editHash(ctx, client, in)
	case "list":
		return s.editList(ctx, client, in)
	case "set":
		return s.editSet(ctx, client, in)
	case "zset":
		return s.editZSet(ctx, client, in)
	default:
		return errors.New("unsupported Redis type: " + in.Type)
	}
}

func (s *Service) setString(ctx context.Context, client *redis.Client, in ValueEdit) error {
	if in.Delete {
		return client.Del(ctx, in.Key).Err()
	}
	var exp time.Duration
	if in.TTL > 0 {
		exp = time.Duration(in.TTL) * time.Second
	}
	return client.Set(ctx, in.Key, in.Value, exp).Err()
}

func (s *Service) editHash(ctx context.Context, client *redis.Client, in ValueEdit) error {
	if in.Field == "" {
		return errors.New("field is required")
	}
	if in.Delete {
		return client.HDel(ctx, in.Key, in.Field).Err()
	}
	return client.HSet(ctx, in.Key, in.Field, in.Value).Err()
}

func (s *Service) editList(ctx context.Context, client *redis.Client, in ValueEdit) error {
	switch in.Action {
	case "push", "":
		if in.Delete {
			return client.LRem(ctx, in.Key, 1, in.Value).Err()
		}
		return client.RPush(ctx, in.Key, in.Value).Err()
	case "set":
		return client.LSet(ctx, in.Key, in.Index, in.Value).Err()
	case "remove":
		return client.LRem(ctx, in.Key, 1, in.Value).Err()
	default:
		return errors.New("unsupported list action: " + in.Action)
	}
}

func (s *Service) editSet(ctx context.Context, client *redis.Client, in ValueEdit) error {
	if in.Member == "" {
		return errors.New("member is required")
	}
	if in.Delete {
		return client.SRem(ctx, in.Key, in.Member).Err()
	}
	return client.SAdd(ctx, in.Key, in.Member).Err()
}

func (s *Service) editZSet(ctx context.Context, client *redis.Client, in ValueEdit) error {
	if in.Member == "" {
		return errors.New("member is required")
	}
	if in.Delete {
		return client.ZRem(ctx, in.Key, in.Member).Err()
	}
	return client.ZAdd(ctx, in.Key, redis.Z{Score: in.Score, Member: in.Member}).Err()
}

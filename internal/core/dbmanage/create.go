// SPDX-License-Identifier: AGPL-3.0-or-later

package dbmanage

import (
	"context"

	"github.com/HerryABU/DBManager/internal/core/model"
)

// Create dispatches database creation for the requested engine type.
func Create(ctx context.Context, dataDir string, req CreateRequest) (Outcome, error) {
	if req.Type == "" {
		return Outcome{}, invalidf("type is required")
	}
	switch req.Type {
	case model.TypeSQLite:
		return createSQLite(ctx, dataDir, req)
	case model.TypeMySQL:
		return createMySQL(ctx, req)
	case model.TypePostgres:
		return createPostgres(ctx, req)
	case model.TypeRedis:
		return createRedis(ctx, req)
	default:
		return Outcome{}, invalidf("unsupported type %q", req.Type)
	}
}

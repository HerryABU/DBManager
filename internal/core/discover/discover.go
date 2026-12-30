// SPDX-License-Identifier: AGPL-3.0-or-later

package discover

import (
	"context"
	"time"

	"github.com/HerryABU/DBManager/internal/core/model"
)

// Discover probes local database software and the databases inside their data directories.
// When inspect is true, it automatically executes lookup queries and returns table/row previews.
func Discover(ctx context.Context, inspect bool, conns []model.Connection) (DiscoveryResult, error) {
	sw, warnings := DetectSoftware(ctx)
	dbs, _, dirWarnings := DetectDataDirs(ctx, sw)
	res := DiscoveryResult{
		Software:  sw,
		Databases: dbs,
		Warnings:  append(warnings, dirWarnings...),
		ScannedAt: time.Now(),
	}
	if inspect {
		res.Contents = Inspect(ctx, dbs, InspectOptions{Connections: conns})
	}
	return res, nil
}

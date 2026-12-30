// SPDX-License-Identifier: AGPL-3.0-or-later

package discover

import (
	"context"
	"time"
)

// Discover probes local database software and the databases inside their data directories.
func Discover(ctx context.Context) (DiscoveryResult, error) {
	sw, warnings := DetectSoftware(ctx)
	dbs, _, dirWarnings := DetectDataDirs(ctx, sw)
	return DiscoveryResult{
		Software:  sw,
		Databases: dbs,
		Warnings:  append(warnings, dirWarnings...),
		ScannedAt: time.Now(),
	}, nil
}

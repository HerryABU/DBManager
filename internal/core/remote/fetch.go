// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/HerryABU/DBManager/internal/core/model"
	"github.com/pkg/sftp"
)

const maxFetchBytes = 200 * 1024 * 1024

// FetchFile downloads a remote database file over SFTP into localPath.
func FetchFile(ctx context.Context, c model.Connection, remotePath, localPath string) (int64, error) {
	if !strings.HasPrefix(remotePath, "/") {
		return 0, fmt.Errorf("remote path must be absolute")
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	cl, err := Dial(ctx, c)
	if err != nil {
		return 0, err
	}
	defer cl.Close()
	client, err := sftp.NewClient(cl)
	if err != nil {
		return 0, fmt.Errorf("sftp: %w", err)
	}
	defer client.Close()
	src, err := client.Open(remotePath)
	if err != nil {
		return 0, fmt.Errorf("open remote file: %w", err)
	}
	defer src.Close()
	st, err := src.Stat()
	if err != nil {
		return 0, err
	}
	if st.Size() > maxFetchBytes {
		return 0, fmt.Errorf("remote file too large (%d bytes, limit %d)", st.Size(), maxFetchBytes)
	}
	if err := os.MkdirAll(filepath.Dir(localPath), 0o700); err != nil {
		return 0, err
	}
	tmp := localPath + ".tmp"
	dst, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(dst, io.LimitReader(src, maxFetchBytes+1))
	if closeErr := dst.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return 0, err
	}
	if n > maxFetchBytes {
		_ = os.Remove(tmp)
		return 0, fmt.Errorf("remote file exceeds size limit")
	}
	if err := os.Rename(tmp, localPath); err != nil {
		_ = os.Remove(tmp)
		return 0, err
	}
	return n, nil
}

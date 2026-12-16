package channels

import (
	"fmt"
	"io"
	"strings"
)

func CopyArchive(dst io.Writer, src io.Reader, name string) (int64, error) {
	limit := int64(65 << 30)
	switch {
	case strings.HasSuffix(strings.ToLower(name), ".lxsync"):
		limit = 8 << 20
	case !strings.HasSuffix(strings.ToLower(name), ".lxbak"):
		return io.Copy(dst, src)
	}
	n, err := io.Copy(dst, io.LimitReader(src, limit+1))
	if n > limit {
		return n, fmt.Errorf("加密文件超过大小限制")
	}
	return n, err
}

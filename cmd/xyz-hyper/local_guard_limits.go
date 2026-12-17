package main

import (
	"bytes"
	"errors"
	"io"
	"net/http"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// capBody：POST 请求体最多 limit 字节。先看 Content-Length，再把（不超过 limit 的）正文读进内存
// 换回 r.Body，这样分块上传超限时也能统一回 413，而不是让各处理函数各自把错误当成 400。
// 返回 false 表示已回了 413。
func capBody(w http.ResponseWriter, r *http.Request, limit int64) bool {
	if r.Body == nil || r.Body == http.NoBody {
		return true
	}
	if r.ContentLength > limit {
		http.Error(w, "请求体太大", http.StatusRequestEntityTooLarge)
		return false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			http.Error(w, "请求体太大", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "读取请求体失败", http.StatusBadRequest)
		}
		return false
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	return true
}

// bodyLimit：写接口一律 64 KiB；只有节点互相同步的 /p2p/sync 要放整份状态，给 4 MiB。
func bodyLimit(path string) int64 {
	if path == "/p2p/sync" {
		return maxSyncBody
	}
	if path == core.SyncPushPath { // 差量同步的一页：≤ SyncPageBytes，不用放到 4 MiB
		return core.SyncPageBytes + 64<<10
	}
	return maxWriteBody
}

// capFromSoft：名额取 fd 软上限的一半（另一半留给状态文件、日志、对外取数等），夹在 [128, 1024]。
// 先在 uint64 里夹好范围再转 int，RLIM_INFINITY 之类的巨大值不会溢出。
func capFromSoft(soft uint64) int {
	half := soft / 2
	if half < connCapMin {
		return connCapMin
	}
	if half > connCapMax {
		return connCapMax
	}
	return int(half)
}

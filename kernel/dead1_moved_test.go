package kernel

import (
	"encoding/json"
	"strings"
)

// 下面四个原先在产品文件里，只有测试在用（deadcode 判为不可达），按 DEAD1 判词挪进测试文件。

// SyncPublicWishSea 让同进程两个节点互对公开愿（只测试用；跨机同步真入口是 P2PCareNode.SyncWithPeer）。
func SyncPublicWishSea(nodeA, nodeB *DistributedWishSea) DeltaSyncStats {
	stats := ReconcileBidirectional(nodeA.pubTrie, nodeB.pubTrie)
	syncBack := func(node *DistributedWishSea) {
		for k, val := range node.pubTrie.items {
			if !strings.HasPrefix(k, "wish/") {
				continue
			}
			var w CommonsWish
			if json.Unmarshal(val, &w) == nil && w.ID != "" {
				node.commons.mu.Lock()
				node.commons.wishes[w.ID] = &w
				node.commons.mu.Unlock()
			}
		}
	}
	syncBack(nodeA)
	syncBack(nodeB)
	return stats
}

// PredictNext 偷看 key 最强的赫布后继（Access 内部已做预取，产品路径不需要单独问）。
func (m *PredictiveHebbianMemory) PredictNext(key string) (string, float64) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	edges := m.synapses[key]
	bestK := ""
	bestW := 0.0
	for k, w := range edges {
		if w > bestW {
			bestW = w
			bestK = k
		}
	}
	return bestK, bestW
}

// EvictHot 清空热缓存、保留赫布联结，模拟冷内存压力。
func (m *PredictiveHebbianMemory) EvictHot() {
	m.mu.Lock()
	m.hotCache = make(map[string][]byte)
	m.mu.Unlock()
}

// HitRate 读预测命中率。
func (m *PredictiveHebbianMemory) HitRate() (hits, misses int64, rate float64) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	total := m.predHits + m.coldMisses
	if total == 0 {
		return 0, 0, 0
	}
	return m.predHits, m.coldMisses, float64(m.predHits) / float64(total)
}

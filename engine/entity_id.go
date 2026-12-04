package engine

import "hash/fnv"

// EntityID maps a stable GameObject identifier to a deterministic 64-bit
// instance ID. It is intentionally the same FNV-1a construction used by the
// physics lifecycle so Go, Lua, and persisted references agree.
func EntityID(name string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(name))
	return h.Sum64()
}

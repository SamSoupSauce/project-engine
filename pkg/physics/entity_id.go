package physics

import "hash/fnv"

// EntityID maps a stable string GameObject/prop name to a numeric lifecycle ID.
// FNV-1a is deterministic across processes and platforms, so Lua and Go agree.
func EntityID(name string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(name))
	return h.Sum64()
}

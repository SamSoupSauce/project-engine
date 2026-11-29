package luabridge

// lifecycleFFICDefs declares the Go-exported C shims for the LuaJIT FFI layer.
const lifecycleFFICDefs = `
void Lifecycle_SetBudget(int budget);
int Lifecycle_GetBudget(void);
int Lifecycle_PendingCount(void);
unsigned long long Lifecycle_EntityId(const char *name);
int Lifecycle_QueueEviction(unsigned long long entityId, unsigned int bodyId);
int Lifecycle_QueueInstantiation(unsigned long long entityId, const char *prefabPath, float x, float y, float z);
`

// lifecycleLuaModule wires the ticket 0033 API onto the LuaJIT `physics` module.
const lifecycleLuaModule = `
if _G.__project_engine_lifecycle_ffi_registered then return end
_G.__project_engine_lifecycle_ffi_registered = true

local ffi = require("ffi")
ffi.cdef[=========================[
` + lifecycleFFICDefs + `
]=========================]

local ok, physics = pcall(require, "physics")
if not ok or type(physics) ~= "table" then
	physics = {}
	package.loaded["physics"] = physics
end

function physics.SetTrickleBudget(n)
	ffi.C.Lifecycle_SetBudget(tonumber(n) or 1)
end

function physics.GetTrickleBudget()
	return tonumber(ffi.C.Lifecycle_GetBudget())
end

function physics.GetPendingLifecycleCount()
	return tonumber(ffi.C.Lifecycle_PendingCount())
end

function physics.EntityId(name)
	return tonumber(ffi.C.Lifecycle_EntityId(tostring(name or "")))
end

local function lifecycle_entity_id(value)
	if type(value) == "string" then
		return ffi.C.Lifecycle_EntityId(value)
	end
	return tonumber(value) or 0
end

function physics.QueueEviction(entityId, bodyId)
	return ffi.C.Lifecycle_QueueEviction(lifecycle_entity_id(entityId), tonumber(bodyId) or 0) ~= 0
end

function physics.QueueInstantiation(entityId, prefabPath, x, y, z)
	local path = prefabPath or ""
	return ffi.C.Lifecycle_QueueInstantiation(
		lifecycle_entity_id(entityId),
		path,
		tonumber(x) or 0,
		tonumber(y) or 0,
		tonumber(z) or 0
	) ~= 0
end
`

// RegisterLifecycleFFI exposes the lifecycle worker controls through the
// LuaJIT `physics` module. It is safe to call more than once per VM.
func (b *LuaJITBridge) RegisterLifecycleFFI() error {
	if b == nil {
		return nil
	}
	return b.DoString(lifecycleLuaModule)
}

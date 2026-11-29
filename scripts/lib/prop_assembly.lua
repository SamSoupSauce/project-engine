-- Generic JSON/Lua prop assembly helpers. No prop-specific rules live here.
local PropAssembly = {}

function PropAssembly.weighted_pick(pool)
    if type(pool) ~= "table" or #pool == 0 then return nil end
    local total = 0
    for _, item in ipairs(pool) do
        total = total + (tonumber(item.weight) or 1)
    end
    if total <= 0 then return pool[1] end
    local roll = math.random() * total
    for _, item in ipairs(pool) do
        roll = roll - (tonumber(item.weight) or 1)
        if roll <= 0 then return item end
    end
    return pool[#pool]
end

function PropAssembly.has_tag(item, tags)
    if type(tags) ~= "table" or type(item.tags) ~= "table" then return false end
    for _, wanted in ipairs(tags) do
        for _, tag in ipairs(item.tags) do
            if tag == wanted then return true end
        end
    end
    return false
end

function PropAssembly.compatible(pool, accepted)
    local out = {}
    for _, item in ipairs(pool or {}) do
        if PropAssembly.has_tag(item, accepted) then
            out[#out + 1] = item
        end
    end
    return out
end

function PropAssembly.spawn(prefab, opts)
    return spawn_prefab(prefab, opts or {})
end

function PropAssembly.attach(parent, child, offset)
    if parent == nil or child == nil then return child end
    parent:AddChild(child)
    local tr = child:GetComponent("Transform")
    if tr ~= nil and offset ~= nil then
        tr:SetPosition(offset[1] or 0, offset[2] or 0, offset[3] or 0)
    end
    return child
end

function PropAssembly.destroy(obj)
    if obj ~= nil then
        Engine.DestroyGameObject(obj)
    end
end

return PropAssembly

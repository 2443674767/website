local key = KEYS[1]
local id = ARGV[1]
local input = cjson.decode(ARGV[2])
local clock = redis.call('TIME')
local now = clock[1] * 1000 + math.floor(clock[2] / 1000)
local lifetime = 12000
local capacity = 256
local spawnDistanceSquared = 2.7 ^ 2
local halfLength, halfWidth, height = 1.04, 0.54, 1.24

local function forward(pose)
    local x, y, z, w = pose[4], pose[5], pose[6], pose[7]
    local fx, fy = 1 - 2 * (y * y + z * z), 2 * (x * y + w * z)
    local length = math.sqrt(fx * fx + fy * fy)
    if length < 0.001 then return 1, 0 end
    return fx / length, fy / length
end

local function contactTime(from, to, other)
    -- Sweep the chassis along its proposed translation on both cars' axes.
    local fx, fy = forward(to)
    local ox, oy = forward(other)
    local dx, dy = to[1] - from[1], to[2] - from[2]
    local x, y = from[1] - other[1], from[2] - other[2]
    local first, last = 0, 1
    local function clip(offset, delta, extent)
        if delta == 0 then return math.abs(offset) < extent end
        local low, high = (-extent - offset) / delta, (extent - offset) / delta
        first = math.max(first, math.min(low, high))
        last = math.min(last, math.max(low, high))
        return first < last
    end

    local long = math.abs(fx * ox + fy * oy)
    local cross = math.abs(fx * oy - fy * ox)
    local length = halfLength * (1 + long) + halfWidth * cross
    local width = halfWidth * (1 + long) + halfLength * cross
    if clip(from[3] - other[3], to[3] - from[3], height)
        and clip(x * fx + y * fy, dx * fx + dy * fy, length)
        and clip(y * fx - x * fy, dy * fx - dx * fy, width)
        and clip(x * ox + y * oy, dx * ox + dy * oy, length)
        and clip(y * ox - x * oy, dy * ox - dx * oy, width) then
        return first
    end
end

-- Keep the authoritative row and its lease/coordinate indexes in the same
-- atomic script. A whole-room read is required only on join or index rebuild.
local leases, xs, ys = KEYS[2], KEYS[3], KEYS[4]
local function index(player)
    redis.call('ZADD', leases, player.last, player.id)
    redis.call('ZADD', xs, player.pose[1], player.id)
    redis.call('ZADD', ys, player.pose[2], player.id)
end
local function remove(member)
    redis.call('HDEL', key, member)
    redis.call('ZREM', leases, member)
    redis.call('ZREM', xs, member)
    redis.call('ZREM', ys, member)
end
if redis.call('HLEN', key) ~= redis.call('ZCARD', leases) then
    -- Existing rooms from before the indexes were introduced are still live.
    redis.call('DEL', leases, xs, ys)
    for _, raw in ipairs(redis.call('HVALS', key)) do
        local player = cjson.decode(raw)
        if player.last > now - lifetime then index(player)
        else redis.call('HDEL', key, player.id) end
    end
end
for _, member in ipairs(redis.call('ZRANGEBYSCORE', leases, '-inf', now - lifetime)) do
    local raw = redis.call('HGET', key, member)
    local player = raw and cjson.decode(raw)
    if player and player.last > now - lifetime then index(player) else remove(member) end
end

local raw = redis.call('HGET', key, id)
if not raw and redis.call('HLEN', key) >= capacity then return false end
if not raw and ARGV[7] == 'checkpoint' then return {'checkpoint'} end
local self = raw and cjson.decode(raw)
local oldX = self and self.pose[1]
local oldY = self and self.pose[2]
local names = {}
local function spawn()
    local occupied = {}
    for _, value in ipairs(redis.call('HVALS', key)) do
        local other = cjson.decode(value)
        if other.last <= now - lifetime then
            remove(other.id)
        elseif other.id ~= id then
            names[other.name] = true
            local x, y = other.pose[1], other.pose[2]
            -- Only the four nearest lattice points can be within 2.7 units.
            for row = math.floor(y / 3), math.ceil(y / 3) do
                for col = math.floor(x / 3), math.ceil(x / 3) do
                    if (col * 3 - x)^2 + (row * 3 - y)^2 < spawnDistanceSquared then
                        occupied[row .. ':' .. col] = true
                    end
                end
            end
        end
    end
    for row = 0, 64 do
        for column = 0, 16 do
            local col = math.floor((column + 1) / 2) * (column % 2 == 0 and 1 or -1)
            if not occupied[row .. ':' .. col] then
                return {col * 3, row * 3, 12, 0, 0, -0.70710678, 0.70710678}
            end
        end
    end
end

local function candidates(from, to)
    -- Two chassis have a total bounding-circle radius below 2.4 units.
    -- Select the narrower axis range, then test the other axis and exact OBB.
    local left, right = math.min(from[1], to[1])-2.4, math.max(from[1], to[1])+2.4
    local low, high = math.min(from[2], to[2])-2.4, math.max(from[2], to[2])+2.4
    local ids
    if redis.call('ZCOUNT', xs, left, right) <= redis.call('ZCOUNT', ys, low, high) then
        ids = redis.call('ZRANGEBYSCORE', xs, left, right)
    else
        ids = redis.call('ZRANGEBYSCORE', ys, low, high)
    end
    local peers = {}
    if #ids > 0 then
        for _, row in ipairs(redis.call('HMGET', key, unpack(ids))) do
            if row then
                local p = cjson.decode(row)
                if p.id ~= id and p.last > now - lifetime and
                   p.pose[1] >= left and p.pose[1] <= right and p.pose[2] >= low and p.pose[2] <= high then
                    peers[#peers + 1] = p
                end
            end
        end
    end
    return peers
end

local spawned = not self or input.respawn == true
local blocked = false
local flying = ARGV[8] == '1'
if spawned then
    local pose = spawn()
    if not pose then return false end
    if not self then
        local bodies = {'blue', 'red', 'green', 'orange', 'purple', 'emeraldGreen', 'yellow', 'beige'}
        local tires = {'gray', 'brown', 'purple', 'blue', 'emeraldGreen', 'red'}
        local name = '游客' .. ARGV[3]
        local suffix = 1
        while names[name] do
            name = '游客' .. ARGV[3] .. '-' .. suffix
            suffix = suffix + 1
        end
        self = {id = id, name = name, body = bodies[tonumber(ARGV[4]) % #bodies + 1],
                tire = tires[tonumber(ARGV[5]) % #tires + 1], cyberTruck = input.cyberTruck == true}
    end
    if not raw and ARGV[7] and ARGV[7] ~= '' then
        local saved = cjson.decode(ARGV[7])
        local clear = true
        for _, peer in ipairs(candidates(saved, saved)) do
            if contactTime(saved, saved, peer.pose) then clear = false; break end
        end
        if clear then pose = saved end
    end
    self.pose = flying and input.pose or pose
    self.steering = 0
elseif flying and input.pose then
    self.pose = input.pose
elseif input.pose then
    local from = input.teleport and input.pose or self.pose
    local peers = candidates(from, input.pose)
    local contact
    for _, peer in ipairs(peers) do
        local t = contactTime(from, input.pose, peer.pose)
        if t and (not contact or t < contact) then contact = t end
    end
    if contact == 0 and not input.teleport then
        -- A steering change can put the new heading into contact at the old
        -- position. Allow a full move away if the original heading is clear
        -- along the translation and the new heading fits at the destination.
        local pose = input.pose
        local translated = {pose[1], pose[2], pose[3], from[4], from[5], from[6], from[7]}
        local separates = true
        for _, peer in ipairs(peers) do
            if contactTime(from, translated, peer.pose) or contactTime(pose, pose, peer.pose) then
                separates = false
                break
            end
        end
        if separates then contact = nil end
    end
    if not contact then
        self.pose = input.pose
    elseif contact > 0 and not input.teleport then
        -- Stay just outside the contact point so the driver can steer away.
        local t = math.max(0, contact - 0.005)
        for axis = 1, 3 do
            input.pose[axis] = from[axis] + (input.pose[axis] - from[axis]) * t
        end
        self.pose = input.pose
    end
    blocked = contact ~= nil
    self.steering = input.steering or 0
end

if spawned or (input.teleport and not blocked) then
    self.motionEpoch = math.max(now, (self.motionEpoch or 0) + 1)
end
self.updatedAt = (spawned or input.pose) and now or (self.updatedAt or self.last)
self.motionEpoch = self.motionEpoch or 0
if input.nickname then self.name = input.nickname end
local chatCursor = ''
if ARGV[6] ~= '' then
    if not self.chatCursor or ARGV[6] == '0-0' or (self.chatPollAt or 0) <= now - lifetime then
        self.chatCursor = 'join:' .. tostring(now)
    end
    self.chatPollAt = now
    chatCursor = self.chatCursor
end
self.last = now
redis.call('ZADD', leases, now, id)
if self.pose[1] ~= oldX then redis.call('ZADD', xs, self.pose[1], id) end
if self.pose[2] ~= oldY then redis.call('ZADD', ys, self.pose[2], id) end
redis.call('HSET', key, id, cjson.encode(self))
for _, part in ipairs({key, leases, xs, ys}) do redis.call('PEXPIRE', part, lifetime) end
self.last = nil
self.chatCursor = nil
self.chatPollAt = nil

return {'{"self":' .. cjson.encode(self) ..
    ',"spawned":' .. tostring(spawned) .. ',"blocked":' .. tostring(blocked) .. ',"serverTime":' .. tostring(now) .. ',"online":' .. redis.call('HLEN', key) .. '}', chatCursor}

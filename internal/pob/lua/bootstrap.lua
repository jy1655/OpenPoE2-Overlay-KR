-- The release layout puts Lua modules under lua/ and native modules in cwd.
package.path = "./lua/?.lua;./lua/?/init.lua;./?.lua"
package.cpath = "./?.dll"
local originalDofile, open = dofile, io.open
function dofile(path)
    -- The host has already evaluated the embedded definitions.
    if path ~= "_SimpleGraphic.def.lua" then return originalDofile(path) end
end
function io.open(path, mode)
    if path == "first.run" or (mode and mode ~= "r" and mode ~= "rb") then
        return nil, "read-only worker"
    end
    return open(path, mode)
end
os.remove, os.rename, os.execute, io.popen, io.tmpfile = nil, nil, nil, nil, nil
io.output = function() error("read-only worker") end
print = function() end
io.write = function() end
io.read = function() error(__mainObject__.promptMsg or "unexpected worker input") end

arg = {}

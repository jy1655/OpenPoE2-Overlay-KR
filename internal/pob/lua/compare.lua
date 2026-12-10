local json = require("dkjson")
function openBuild(xml, name)
    local parsed, err = require("xml").ParseXML(xml)
    assert(parsed and parsed[1] and parsed[1].elem == "PathOfBuilding2", err or "Invalid build XML")
    loadBuildFromXML(xml, name)
    runCallback("OnFrame")
    assert(not __mainObject__.promptMsg, __mainObject__.promptMsg)
    assert(build.targetVersion and build.buildName == name, "Build needs conversion in PoB")
    local tab = build.itemsTab
    tab:UpdateSockets()
    local layout = {activeSet=build.calcsTab.mainEnv.weaponSet or (tab.activeItemSet.useSecondWeaponSet and 2 or 1), slots={}}
    for name, slot in pairs(tab.slots) do
        if not slot.inactive and (slot.weaponSet or slot.shown()) then
            table.insert(layout.slots, {name=name, weaponSet=slot.weaponSet or 0})
        end
    end
    return json.encode(layout)
end

local function stats(output, dps)
    local damage = dps ~= "FullDPS" and output.Minion or output
    local result = { DPS = damage[dps] or 0 }
    for _, name in ipairs({"Life","EnergyShield","FireResist","ColdResist","LightningResist","ChaosResist"}) do
        result[name] = output[name] or 0
    end
    return result
end

function compare(text, candidates)
    local tab, calcs = build.itemsTab, build.calcsTab
    local env = calcs.mainEnv
    local result = {buildName=build.buildName, mainSkill=env.player.mainSkill.activeEffect.grantedEffect.name, slots={}, warnings={}}
    local item = new("Item"):Item(text)
    if item.base then
        for key, lines in pairs(item) do
            if type(key) == "string" and key:match("ModLines$") then
                for _, line in ipairs(lines) do
                    if line.extra then table.insert(result.warnings, "unparsed: " .. line.line) end
                end
            end
        end
        if #result.warnings > 0 then return json.encode(result) end
        local calculate, base = calcs:GetMiscCalculator()
        local full = base.FullDPS ~= nil
        local dps = full and "FullDPS" or "TotalDPS"
        if not full then
            local actor = env.minion or env.player
            local output = base.Minion or base
            local display = env.minion and build.minionDisplayStats or build.displayStats
            for _, stat in ipairs(display) do
                if stat.stat == "CombinedDPS" and output.CombinedDPS and
                    (not stat.flag or actor.mainSkill.activeEffect.statSet.skillFlags[stat.flag]) and
                    (not stat.condFunc or stat.condFunc(output.CombinedDPS, output)) then
                    dps = "CombinedDPS"
                    break
                end
            end
        end
        for _, name in ipairs(json.decode(candidates)) do
            if tab:IsItemValidForSlot(item, name) then
                local after = calculate({repSlotName=name, repItem=item}, full)
                table.insert(result.slots, {name=name, before=stats(base,dps), after=stats(after,dps)})
            end
        end
    end
    if #result.slots == 0 then table.insert(result.warnings,"unsupported") end
    return json.encode(result)
end

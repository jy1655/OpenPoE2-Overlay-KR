local json = require("dkjson")
function exportPlanner()
    local selection = {specIndex=build.treeTab.activeSpec, skillSetId=build.skillsTab.activeSkillSetId, itemSetId=build.itemsTab.activeItemSetId}
    return assert(require("Modules.BuildExportPoE2").Export(build, {}, selection))
end

function openBuild(xml, name)
    local parsed, err = require("xml").ParseXML(xml)
    assert(parsed and parsed[1] and parsed[1].elem == "PathOfBuilding2", err or "Invalid build XML")
    loadBuildFromXML(xml, name)
    runCallback("OnFrame")
    assert(not __mainObject__.promptMsg, __mainObject__.promptMsg)
    assert(build.targetVersion and build.buildName == name, "Build needs conversion in PoB")
    local tab = build.itemsTab
    tab:UpdateSockets()
    -- PoB 0.25 keeps the active set as a number and has a third weapon set,
    -- usable only with "Gain an additional Weapon Set"; 0.24 has two sets.
    local itemSet = tab.activeItemSet
    local layout = {activeSet=build.calcsTab.mainEnv.weaponSet or itemSet.weaponSet or (itemSet.useSecondWeaponSet and 2 or 1), slots={}}
    local setCount = tab.GetWeaponSetCount and tab:GetWeaponSetCount() or 2
    for name, slot in pairs(tab.slots) do
        if not slot.inactive and (slot.weaponSet or slot.shown()) and (slot.weaponSet or 0) <= setCount then
            table.insert(layout.slots, {name=name, weaponSet=slot.weaponSet or 0})
        end
    end
    layout.skills = {}
    for groupIndex, group in ipairs(build.skillsTab.socketGroupList) do
        for index, skill in ipairs(group.displaySkillList or {}) do
            local effect = skill.activeEffect.grantedEffect
            local id = table.concat({groupIndex, index, effect.id}, ":")
            table.insert(layout.skills, {id=id, group=groupIndex, active=index, name=effect.name, label=group.label})
            if groupIndex == build.mainSocketGroup and index == (group.mainActiveSkill or 1) then
                layout.defaultSkill = id
            end
        end
    end
    return json.encode(layout)
end

-- Each side uses the same weapon set and socket group. FullDPS aggregates
-- all included groups and therefore cannot represent the selected skill.
local function stats(override, effectId)
    local calcs = build.calcsTab.calcs
    local env = calcs.initEnv(build, "CALCULATOR", override)
    env.override = override
    calcs.perform(env)
    local output = env.player.output
    local damage = output.Minion or output
    local result = { DPS = 0 }
    if env.player.mainSkill.activeEffect.grantedEffect.id == effectId then
        result.DPS = damage.CombinedDPS or damage.TotalDPS or 0
    end
    for _, name in ipairs({"Life","EnergyShield","Mana","Spirit","Armour","Evasion","FireResist","ColdResist","LightningResist","ChaosResist"}) do
        result[name] = output[name]
    end
    if output.EffectiveMovementSpeedMod then
        result.MovementSpeed = (output.EffectiveMovementSpeedMod - 1) * 100
    end
    return result
end

local function itemDetail(item)
    if not item then return nil end
    local detail = {
        name=item.title or (item.rarity == "MAGIC" and item.name) or "",
        baseType=item.baseName, rarity=item.rarity:lower(), itemLevel=item.itemLevel, mods={},
    }
    -- Older PoB versions can compare stats but lack the tooltip variant API.
    if type(item.GetModLineVariantCount) ~= "function" then return detail end
    for _, kind in ipairs({"enchant", "rune", "implicit", "explicit"}) do
        for _, mod in ipairs(item[kind .. "ModLines"]) do
            if not mod.disabled then
                for _ = 1, item:GetModLineVariantCount(mod) do
                    local line = itemLib.formatModLine(mod, false, true)
                    if line then
                        local modType = kind
                        if kind == "explicit" then
                            modType = mod.fractured and "fractured" or mod.crafted and "crafted" or mod.desecrated and "desecrated" or kind
                        end
                        table.insert(detail.mods, {type=modType, text=StripEscapes(line)})
                    end
                end
            end
        end
    end
    return detail
end

function compare(text, candidates, groupIndex, activeIndex)
    local tab, env = build.itemsTab, build.calcsTab.mainEnv
    local group = build.skillsTab.socketGroupList[tonumber(groupIndex)]
    local skill = group and group.displaySkillList[tonumber(activeIndex)] or env.player.mainSkill
    local effect = skill.activeEffect.grantedEffect
    local result = {buildName=build.buildName, mainSkill=effect.name, slots={}, warnings={}}
    local item = new("Item"):Item(text)
    if item.base then
        result.hovered = itemDetail(item)
        result.itemClass = item.type
        for key, lines in pairs(item) do
            if type(key) == "string" and key:match("ModLines$") then
                for _, line in ipairs(lines) do
                    if line.extra then table.insert(result.warnings, "unparsed: " .. line.line) end
                end
            end
        end
        if #result.warnings > 0 then return json.encode(result) end
        local original = group and group.mainActiveSkill
        if group then group.mainActiveSkill = tonumber(activeIndex) end
        local baselines = {}
        for _, name in ipairs(json.decode(candidates)) do
            if tab:IsItemValidForSlot(item, name) then
                local set = tab.slots[name].weaponSet or build.skillsTab:GetSocketGroupWeaponSet(group)
                local override = {weaponSet=set, mainSocketGroup=group and tonumber(groupIndex)}
                local before = baselines[set]
                if not before then
                    before = stats(override, effect.id)
                    baselines[set] = before
                end
                override.repSlotName, override.repItem = name, item
                table.insert(result.slots, {name=name, before=before, after=stats(override, effect.id),
                    equipped=itemDetail(tab.items[tab.slots[name].selItemId])})
            end
        end
        if group then group.mainActiveSkill = original end
    end
    if #result.slots == 0 then table.insert(result.warnings,"unsupported") end
    return json.encode(result)
end

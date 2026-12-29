-- Corvo rides an updraft round its owner instead of hovering still in one spot: a slow circle at the edge
-- of its roam range, climbing and dipping a little as it goes, so the crow is always soaring while it keeps up.
return ai.module {
    id = 'fmm:pet/corvo_soar', revision = 1,
    -- radius is the circle in blocks (capped by the species roam range), radius_wave how far the circle swells and
    -- shrinks, height_wave how far it climbs and dips around species hover_height, and speed is in blocks per tick
    -- at species speed 1. angular_speed is radians per tick: 0.04 is one lap every ~8 seconds.
    settings = { radius = 2.8, radius_wave = 0.4, height_wave = 0.5, speed = 0.1, angular_speed = 0.04 },
    memories = { corvo_soar_angle = 'number' },
    behaviors = {
        ai.behavior {
            id = 'fmm:pet/corvo_soar', priority = 18, probe_interval = 4,
            controls = { ai.controls.move, ai.controls.look },
            can_start = function(c)
                if c.pet.staying or not c.pet.settled or c.pet.anchor == nil then return false end
                return c.pet.anchor.world == c.pet.position.world
            end,
            can_continue = function(c)
                local anchor = c.pet.anchor
                return anchor ~= nil and anchor.world == c.pet.position.world
                        and not c.pet.staying and c.pet.settled
            end,
            start = function(c)
                if c.memory:get('corvo_soar_angle') == nil then
                    c.memory:set('corvo_soar_angle', math.random() * math.pi * 2)
                end
            end,
            tick = function(c)
                local anchor = c.pet.anchor
                if anchor == nil then return end
                local s = c.settings
                local angle = (c.memory:get('corvo_soar_angle') or 0) + s.angular_speed
                c.memory:set('corvo_soar_angle', angle)
                local radius = math.min(s.radius, c.pet.roam_range) + math.sin(angle * 3) * s.radius_wave
                radius = math.max(0.5, radius)
                local x = anchor.x + math.cos(angle) * radius
                local z = anchor.z + math.sin(angle) * radius
                local hover = c.pet.species.hover_height
                local y = anchor.y + hover + math.sin(angle * 2) * s.height_wave
                local ground = c.pet:ground_below({ world = anchor.world, x = x, y = anchor.y + hover + 8, z = z }, 20)
                if ground ~= nil then
                    local lowest = ground + math.max(0.5, hover - c.pet.species.hover_variance)
                    if y < lowest then y = lowest end
                end
                c.pet:steer_to({ world = anchor.world, x = x, y = y, z = z }, s.speed * c.pet.species.speed)
            end,
            stop = function(c) c.pet:stop() end
        }
    }
}

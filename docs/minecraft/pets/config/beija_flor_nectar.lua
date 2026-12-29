-- Néctar do beija-flor: a cada interval_seconds, enquanto o dono estiver dentro de range blocos,
-- aplica um pulso curto de Regeneração. O pulso expira antes do próximo, então a Regeneração
-- funciona normalmente (o owner_effect padrão renovando a cada segundo não serve para Regeneração).
return ai.module {
    id = 'fmm:pet/beija_flor_nectar', revision = 1,
    -- interval_seconds entre pulsos; duration_ticks e amplifier como em qualquer efeito; range em blocos.
    settings = { interval_seconds = 8, duration_ticks = 60, amplifier = 0, range = 16 },
    memories = { nectar_next = 'integer' },
    sensors = {
        ai.sensor {
            id = 'fmm:pet/beija_flor_nectar', interval = 20,
            sense = function(c)
                if c.pet.wild then return end
                local next_tick = c.memory:get('nectar_next')
                if next_tick == nil then
                    -- first pulse a few seconds after the pet settles in
                    c.memory:set('nectar_next', c.tick + 60)
                    return
                end
                if c.tick < next_tick then return end
                local interval = math.max(20, math.floor(c.settings.interval_seconds * 20))
                c.memory:set('nectar_next', c.tick + interval)
                local duration = math.max(1, math.min(6000, math.floor(c.settings.duration_ticks)))
                c.pet:owner_effect('REGENERATION', duration, c.settings.amplifier, c.settings.range)
            end
        }
    }
}

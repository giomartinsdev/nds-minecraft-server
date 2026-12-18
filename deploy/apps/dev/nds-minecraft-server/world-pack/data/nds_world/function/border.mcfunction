# Borda do overworld: 15.000 de diâmetro = 7.500 blocos para cada lado do 0,0.
# Roda no `minecraft:load`, isto é, em todo boot e em todo mundo novo. O
# comando é por dimensão; Nether/End estão desligados no dev.
worldborder center 0 0
worldborder set 15000
worldborder damage amount 0.2
worldborder damage buffer 5
worldborder warning distance 100
worldborder warning time 15

# Overworld border: 15,000 diameter = 7,500 blocks on each side of 0,0.
# Runs on `minecraft:load`, i.e. on every boot and every new world. The
# command is per dimension; Nether/End are disabled in dev.
worldborder center 0 0
worldborder set 15000
worldborder damage amount 0.2
worldborder damage buffer 5
worldborder warning distance 100
worldborder warning time 15

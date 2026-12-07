10 print"first":poke 65,217:poke 66,8:for i=1 to 3:read c:poke 53280,c
20 next i:poke 65,231:poke 66,8:read n$:print n$
30 as=peek(65):am=peek(66):poke 65,185:poke 66,8
40 for ai=0 to 5:read ab:poke 49152+ai,ab:next:poke 65,as:poke 66,am:sys 49152
50 data 169,0,141,32,208,96
60 end
70 data 1, 2, 3
80 data "pagezero", "c64"

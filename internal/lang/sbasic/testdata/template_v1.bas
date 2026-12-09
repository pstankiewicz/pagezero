10 goto 30
20 for i=1 to n:next i:return
30 print"{clr}structured basic + machine code"
40 print"any key flashes the border, q quits"
50 get ke$:if(ke$<>""and ke$<>"q")=0 then 100
60 as=peek(65):am=peek(66):poke 65,249:poke 66,8
70 for ai=0 to 3:read ab:poke 49152+ai,ab:next:poke 65,as:poke 66,am:sys 49152
80 data 238,32,208,96
90 n=20:gosub 20
100 if(ke$="q")=0 then 50
110 poke 53280,14

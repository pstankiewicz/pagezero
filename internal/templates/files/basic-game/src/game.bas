10 rem catch the falling balls: a = left, d = right, q = quit
20 poke 53280,0:poke 53281,0:print chr$(147);
30 sc=1024:px=20:bx=int(rnd(1)*40):by=0:s=0
40 get k$:if k$="q" then end
50 poke sc+960+px,32
60 if k$="a" and px>0 then px=px-1
70 if k$="d" and px<39 then px=px+1
80 poke sc+960+px,160
90 poke sc+by*40+bx,32
100 by=by+1
110 if by<24 then 150
120 if bx=px then s=s+1
130 bx=int(rnd(1)*40):by=0
140 print chr$(19);"score";s;
150 poke sc+by*40+bx,81
160 for t=1 to 40:next
170 goto 40

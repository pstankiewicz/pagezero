10 rem bouncing ball for the plus/4 in basic 3.5: q quits
20 color 0,1:color 4,7,3:color 1,8,7:scnclr
30 x=20:y=12:dx=1:dy=1
40 do
50 char 1,x,y," "
60 x=x+dx:y=y+dy
70 if x<1 or x>38 then dx=-dx:sound 1,800,2
80 if y<1 or y>23 then dy=-dy:sound 1,600,2
90 char 1,x,y,"o"
100 get k$
110 loop until k$="q"
120 scnclr:print "bye"

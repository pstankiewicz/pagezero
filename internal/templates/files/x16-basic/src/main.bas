10 rem bouncing ball for the commander x16 in x16 basic: q quits
20 screen 0:color 1,6:cls
30 x=40:y=30:dx=1:dy=1
40 locate y,x:print " ";
50 x=x+dx:y=y+dy
60 if x<2 or x>79 then dx=-dx
70 if y<2 or y>59 then dy=-dy
80 locate y,x:print "o";
90 sleep 1
100 get k$:if k$<>"q" then 40
110 cls:print "bye"

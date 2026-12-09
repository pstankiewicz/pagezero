10 n=0:for i=1 to 3:if(i=1)=0 then 30
20 print"one":goto 80
30 if(i=2)=0 then 50
40 print"two":goto 80
50 if(i=3)=0 then 70
60 print"three":goto 80
70 print"other"
80 if(n<10)=0 then 110
90 n=n+i:if n>7 then goto 110
100 goto 80
110 if(n>0)=0 then 150
120 n=n-2:if(n=3)=0 then 140
130 goto 150
140 goto 110
150 n=n+1:if n>20 then goto 170
160 if(n>12)=0 then 150
170 n=n-1:if n>5 then 170
180 next i:for j=1 to 2:print j:next j:k=0
190 for a=1 to 3:for b=1 to 3:if a*b=4 then goto 210
200 k=k+1:next b
210 next a:if k>0 then goto 230
220 print"never"
230 print k

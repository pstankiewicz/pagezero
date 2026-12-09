10 goto 80
20 if(sc$="a"or sc$="e"or sc$="i"or sc$="o"or sc$="u")=0 then 40
30 so=1:return
40 if(sc$="q"or sc$="z")=0 then 60
50 so=10:return
60 so=2:return
70 so=0:return
80 n=0
90 n=n+1:ca=n*2:if(ca=2)=0 then 110
100 print"two":goto 180
110 if(ca>=3 and ca<=6)=0 then 140
120 print"three to six":if n=3 then goto 190
130 goto 180
140 if(ca>10)=0 then 160
150 print"big":goto 180
160 if(n=1)=0 then 180
170 print"one"
180 sc$="q":gosub 20:if(n>=8 or so>20)=0 then 90
190 i=0
200 if(i<3)=0 then 300
210 i=i+1
220 i=i+1:if i>2 then goto 240
230 if(i>9)=0 then 220
240 if(i=2)=0 then 260
250 print"two":goto 290
260 if(i=3)=0 then 280
270 print"three":goto 290
280 goto 300
290 goto 200
300 sc$="a":gosub 20:aa=so:sc$="x":gosub 20:print aa+so

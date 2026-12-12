10 goto 30
20 sq=su*su:return
30 goto 80
40 pa$=pd$
50 if(len(pa$)<pn)=0 then 70
60 pa$=" "+pa$:goto 50
70 pr$=pa$:return
80 goto 110
90 if ma>mx then m2=ma:return
100 m2=mx:return
110 goto 130
120 sh$="":pd$=so$:pn=8:gosub 40:sh$=pr$+":":print sh$;sw:return
130 goto 150
140 poke 1024+pl*40+po,81:return
150 x=3:y=4:su=x+1:gosub 20:so$="square":sw=sq:gosub 120:su=x:gosub 20
160 aa=sq:su=y:gosub 20:so$="sum":sw=aa+sq:gosub 120:po=x:pl=y
170 gosub 140:su=2:gosub 20:aa=sq:ma=x:mx=y:gosub 90:ab=m2:ma=aa:mx=ab
180 gosub 90:ac=m2:su=y:gosub 20:z=ac*2+sq:pd$=str$(z):pn=6:gosub 40
190 aa$=pr$:su=2:gosub 20:ab=sq:su=ab:gosub 20:print aa$;sq
200 if(x<y)=0 then 220
210 so$="smaller":sw=x:gosub 120
220 su=x:gosub 20:if sq>5 then print"big"
230 s=0
240 su=s:gosub 20:if(sq<50)=0 then 260
250 s=s+1:goto 240
260 s=s-1:su=s:gosub 20:if(sq<10)=0 then 260
270 print"done"

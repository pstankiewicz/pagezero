10 goto 110
20 sq=su*su:return
30 pa$=pd$
40 if len(pa$)>=pn then 60
50 pa$=" "+pa$:goto 40
60 pr$=pa$:return
70 if ma>mx then m2=ma:return
80 m2=mx:return
90 sh$="":pd$=so$:pn=8:gosub 30:sh$=pr$+":":print sh$;sw:return
100 poke 1024+pl*40+po,81:return
110 x=3:y=4:su=x+1:gosub 20:so$="square":sw=sq:gosub 90:su=x:gosub 20
120 aa=sq:su=y:gosub 20:so$="sum":sw=aa+sq:gosub 90:po=x:pl=y
130 gosub 100:su=2:gosub 20:aa=sq:ma=x:mx=y:gosub 70:ab=m2:ma=aa:mx=ab
140 gosub 70:ac=m2:su=y:gosub 20:z=ac*2+sq:pd$=str$(z):pn=6:gosub 30
150 aa$=pr$:su=2:gosub 20:ab=sq:su=ab:gosub 20:print aa$;sq
160 if x>=y then 180
170 so$="smaller":sw=x:gosub 90
180 su=x:gosub 20:if sq>5 then print"big"
190 s=0
200 su=s:gosub 20:if sq>=50 then 220
210 s=s+1:goto 200
220 s=s-1:su=s:gosub 20:if sq>=10 then 220
230 print"done"

10 li=3:pl=20:pa=12:sc=0:poke 53280,0:poke 53281,0:print"{clr}{white}score"
20 get ke$:if(ke$="a")=0 then 40
30 pl=pl-1:goto 70
40 if(ke$="d")=0 then 60
50 pl=pl+1:goto 70
60 if ke$="q"then goto 80
70 x=pl:y=pa:ch$="*":gosub 90:sc=sc+1:if(li=0)=0 then 20
80 print"game over";sc:end
90 poke 1024+y*40+x,asc(ch$):return

10 for i=1 to 10 step 2:print i;:next i
20 if a<>b then 10
30 on x goto 10,20:on y gosub 10
40 a$=chr$(147)+left$("abc",2):b=peek(197)
50 rem a remark: with "quotes" and {clr} text
60 data 1,2,"x:y",3:read a
70 input "name";n$
80 get k$:if k$="" then 80
90 print tab(5)spc(2)fn a(3):def fn a(x)=x^2
100 go to 20
110 list 10-20
120 run 10
130 stop:cont:clr:new
140 a=val("12")+asc("a")+len("xyz")+sgn(-1)+int(2.5)+abs(-1)+sqr(4)+rnd(1)
150 b=log(1)+exp(0)+cos(0)+sin(0)+tan(0)+atn(0)+fre(0)+pos(0)+usr(0)
160 c$=str$(1)+right$("ab",1)+mid$("abc",2,1):open1,8,15:close1:print#1,a:input#1,a
170 sys 49152:wait 198,1:end

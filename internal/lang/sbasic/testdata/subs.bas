10 print"subs":va=1:la$="a":gosub 30:ca=b:cl=a:a=ca:b=cl:gosub 60
20 gosub 80:end
30 if va>5 then return
40 print la$;va:return
50 goto 70
60 print a;b:return
70 goto 90
80 print"nothing":return
90 end

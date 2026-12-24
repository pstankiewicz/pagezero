10 print"subs":va=1:la$="a":gosub 30:ca=b:cl=a:a=ca:b=cl:gosub 50
20 gosub 60:end
30 if va>5 then return
40 print la$;va:return
50 print a;b:return
60 print"nothing":return

10 rem mega65 hello
20 border 0:background 0
30 print chr$(147);"hello, mega65!"
40 for i=1 to 10:print i;:next
50 a$=hex$(255):print a$
60 dopen#1,"test",w:dclose#1
70 if x<<2 then print "ok" else print "no"
80 do:loop until joy(1)
90 bank 0:wpoke $c000,$1234:print wpeek($c000)
100 velocity=1:speed 40:fast
110 x=mod(7,3):print pointer(x)

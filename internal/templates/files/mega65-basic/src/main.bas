10 rem hello for the mega65 in basic 65
20 border 6:background 6:foreground 1
30 print chr$(147);
40 for i=1 to 8
50 print tab(i*4);"hello, mega65!"
60 next i
70 sleep 1
80 print "basic 65 lines start at $2001."

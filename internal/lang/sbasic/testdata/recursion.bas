10 dim sa(64),sa$(64):goto 60
20 if fi<2 then fb=fi:return
30 sa(sp)=fi:sp=sp+1:fi=fi-1:gosub 20:sp=sp-1:fi=sa(sp):f1=fb:sa(sp)=fi
40 sa(sp+1)=f1:sp=sp+2:fi=fi-2:gosub 20:sp=sp-2:fi=sa(sp):f1=sa(sp+1)
50 fb=f1+fb:return
60 goto 90
70 if is=0 then ie=1:return
80 sa(sp)=is:sp=sp+1:io=is-1:gosub 100:sp=sp-1:is=sa(sp):ie=id:return
90 goto 120
100 if io=0 then id=0:return
110 sa(sp)=io:sp=sp+1:is=io-1:gosub 70:sp=sp-1:io=sa(sp):id=ie:return
120 goto 160
130 re$="":if len(rv$)<2 then rr$=rv$:return
140 re$=left$(rv$,1):sa$(sp)=rv$:sa$(sp+1)=re$:sp=sp+2:rv$=mid$(rv$,2)
150 gosub 130:sp=sp-2:rv$=sa$(sp):re$=sa$(sp+1):rr$=rr$+re$:return
160 goto 190
170 if co<0 then return
180 print co;:sa(sp)=co:sp=sp+1:co=co-1:gosub 170:sp=sp-1:co=sa(sp):return
190 goto 210
200 print tw,tc:return
210 fi=10:gosub 20:print fb:is=7:gosub 70:aa=ie:rv$="pagezero"
220 gosub 130:print aa;rr$:co=5:gosub 170:fi=3:gosub 20:aa=fb:fi=4
230 gosub 20:tw=aa:tc=fb:gosub 200

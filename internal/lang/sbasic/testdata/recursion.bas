10 dim sa(64),sa$(64):goto 160
20 if fi<2 then fb=fi:return
30 sa(sp)=fi:sp=sp+1:fi=fi-1:gosub 20:sp=sp-1:fi=sa(sp):f1=fb:sa(sp)=fi
40 sa(sp+1)=f1:sp=sp+2:fi=fi-2:gosub 20:sp=sp-2:fi=sa(sp):f1=sa(sp+1)
50 fb=f1+fb:return
60 if is=0 then ie=1:return
70 sa(sp)=is:sp=sp+1:io=is-1:gosub 80:sp=sp-1:is=sa(sp):ie=id:return
80 if io=0 then id=0:return
90 sa(sp)=io:sp=sp+1:is=io-1:gosub 60:sp=sp-1:io=sa(sp):id=ie:return
100 re$="":if len(rv$)<2 then rr$=rv$:return
110 re$=left$(rv$,1):sa$(sp)=rv$:sa$(sp+1)=re$:sp=sp+2:rv$=mid$(rv$,2)
120 gosub 100:sp=sp-2:rv$=sa$(sp):re$=sa$(sp+1):rr$=rr$+re$:return
130 if co<0 then return
140 print co;:sa(sp)=co:sp=sp+1:co=co-1:gosub 130:sp=sp-1:co=sa(sp):return
150 print tw,tc:return
160 fi=10:gosub 20:print fb:is=7:gosub 60:aa=ie:rv$="pagezero"
170 gosub 100:print aa;rr$:co=5:gosub 130:fi=3:gosub 20:aa=fb:fi=4
180 gosub 20:tw=aa:tc=fb:gosub 150

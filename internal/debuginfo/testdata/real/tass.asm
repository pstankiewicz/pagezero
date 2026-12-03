        * = $0801
        .word (+), 2005
        .null $9e, format("%d", start)
+       .word 0
start   inc $d020
        jmp start
        .include "inc/t.asm"
tbl     .byte 1,2,3,4,5,6,7,8,9,10
        .text "abc"
here    lda tbl,x

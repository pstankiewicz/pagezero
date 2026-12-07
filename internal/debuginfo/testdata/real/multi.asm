!to "multi.prg", cbm
*= $0801
!byte $0c,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
start   jsr sub
loop    inc $d020
        jmp loop
!source "inc/lib.asm"
data    !text "hello, world"
        !fill 20, $ea
.local  lda data,x
        bne .local
        rts

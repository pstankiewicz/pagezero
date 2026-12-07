; basic instructions, labels and forward references
BORDER = $d020
SCREEN = $0400
zp1    = $fb

        * = $0801
        .byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00

        * = $080d
start   lda #$00
        sta BORDER
        ldx #<message
        ldy #>message
        stx zp1
        sty zp1+1
        ldy #0
loop    lda (zp1),y
        beq done
        sta SCREEN,y
        iny
        bne loop
done    inc BORDER
        lda fwdzp       ; forward zero page symbol: shrunk to zero page in 64tass
        lda fwdabs
        jsr sub
        jmp (vector)
        lda $10,x
        ldx $10,y
        lda ($20,x)
        lda ($20),y
        asl
        asl a
        asl $10
        asl $1234,x
        cmp #'a'
        bit $1234
        rts
sub     ldx #8
-       dex
        bne -
        rts
vector  .word start
message .text "hello"
        .byte 0
fwdzp = $12
fwdabs = $1234

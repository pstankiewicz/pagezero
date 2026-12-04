; macros, procedures, blocks, local labels, anonymous labels
        * = $1000

ldax    .macro value
        lda #<\value
        ldx #>\value
        .endm

inc16   .macro addr
        inc \addr
        bne _skip
        inc \addr + 1
_skip
        .endm

fill    .macro ch, count=40
        ldx #0
_l      lda #\ch
        sta $0400,x
        inx
        cpx #\count
        bne _l
        .endm

store   .macro
        sta \1
        stx \2
        .endm

init    #ldax message
        #inc16 counter
        #inc16 $fb
        #fill 32
        #fill 65, 10
        #store $d020, $d021
        rts

main    .proc
        lda #1
_loop   sta $d020
        dec counter
        bne _loop
        jsr helper
        rts
helper  ldx #2
_loop   dex
        bne _loop
        rts
        .pend

other   .block
        lda #5
        sta value
value   .byte 0
        .bend

        jsr main.helper
        jsr main
        lda other.value
        jmp other

cheap1  lda #0
_loop   inx
        bne _loop
cheap2  ldy #4
_loop   dey
        bne _loop

; anonymous labels
        ldx #5
-       dex
        bne -
        ldy #3
-       ldx #3
-       dex
        bne -
        dey
        bne --
        jmp +
        nop
+       jmp ++
        nop
+
+       rts

counter .byte 0
message .text "msg"

// Synthetic test program for PageZero
.import source "lib.asm"
BasicUpstart2(start)

* = $0810 "Code"
start:
        lda #$00
        sta $d020
        jsr clear
loop:
        inc $d021
        jmp loop

* = $0900 "Data"
table:
        .byte 1, 2, 3

; EasyFlash program in bank 0 (ROML at $8000), for the built-in assembler.
; It reads the first byte of bank 1 and shows it with a message. Switching
; the bank swaps out the ROM the code runs from, so the read is done by a
; small routine that is copied to RAM first.

SCREEN = $0400
COLOUR = $d800
EF_BANK = $de00
RAMCODE = $0334                 ; the cassette buffer is free

        * = $8000
        !word cold
        !word cold
        !byte $c3, $c2, $cd, $38, $30   ; "CBM80"

cold    sei
        stx $d016
        jsr $fda3
        jsr $fd50
        jsr $fd15
        jsr $ff5b
        cli

        ldx #peek_len - 1
copy    lda peek_src,x
        sta RAMCODE,x
        dex
        bpl copy
        jsr RAMCODE             ; A = the first byte of bank 1
        sta SCREEN + 40*12 + 9  ; shown in front of the message

        ldx #0
show    lda text,x
        beq done
        sta SCREEN + 40*11 + 9,x
        lda #1
        sta COLOUR + 40*11 + 9,x
        inx
        bne show
done    jmp done

text    !scr "hello from easyflash", 0

; Runs from RAM: select bank 1, read, select bank 0 again.
peek_src
!pseudopc RAMCODE {
        lda #1
        sta EF_BANK
        lda $8000
        ldx #0
        stx EF_BANK
        rts
}
peek_len = * - peek_src

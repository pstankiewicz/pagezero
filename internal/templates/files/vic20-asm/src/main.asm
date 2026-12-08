; Hello for the VIC-20 with the built-in assembler (ACME syntax).
; Made for the RAM expansion "@EXPANSION@": BASIC starts at @LOAD@, the
; screen is at @SCREEN@ and the colour RAM at @COLOR@. With another
; expansion these addresses move; change them and expansion in
; pagezero.toml together.

SCREEN  = @SCREEN@      ; the screen, 22 columns by 23 rows
COLOR   = @COLOR@       ; its colour RAM
VICCRF  = $900f         ; background (bits 4-7) and border (bits 0-2)
CHROUT  = $ffd2         ; KERNAL: print the character in A

        * = @LOAD@
        ; 10 SYS @SYS@: link, line number, SYS, the digits, end of line
        !byte <(@NEXT@), >(@NEXT@), $0a, $00, $9e, @SYSBYTES@, $00
        !byte $00, $00  ; end of the BASIC program

start   lda #$93        ; clear the screen
        jsr CHROUT
        ldx #0
print   lda message,x
        beq colours
        jsr CHROUT
        inx
        bne print
colours lda #$6e        ; blue background, blue border
        sta VICCRF
        ldx #message_end-message-2  ; the last letter (not the 0)
paint   lda #7          ; yellow letters
        sta COLOR,x
        dex
        bpl paint
done    rts             ; back to BASIC

message !text "HELLO, VIC-20!", 0
message_end

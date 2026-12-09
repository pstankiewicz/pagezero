; Hello for the Commodore 128 (C128 mode) with the built-in assembler (ACME
; syntax). BASIC 7.0 starts at $1C01. SYS calls the code with BASIC, the
; KERNAL and the I/O switched in ($FF00 = $00). The 40-column screen of the
; VIC-IIe is at $0400, its colour RAM at $D800.

SCREEN  = $0400         ; the 40-column screen, 40 columns by 25 rows
COLOR   = $d800         ; its colour RAM
EXTCOL  = $d020         ; VIC-IIe: border colour
BGCOL0  = $d021         ; VIC-IIe: background colour
CHROUT  = $ffd2         ; KERNAL: print the character in A

        * = $1c01
        ; 10 SYS 7181: link, line number, SYS, the digits, end of line
        !byte <next, >next, $0a, $00, $9e, $37, $31, $38, $31, $00
next    !byte $00, $00  ; end of the BASIC program

start   lda #$93        ; clear the screen
        jsr CHROUT
        ldx #0
print   lda message,x
        beq colours
        jsr CHROUT
        inx
        bne print
colours lda #0          ; black background and border
        sta BGCOL0
        sta EXTCOL
        ldx #message_end-message-2  ; the last letter (not the 0)
paint   lda #7          ; yellow letters
        sta COLOR,x
        dex
        bpl paint
done    rts             ; back to BASIC

message !text "HELLO, C128!", 0
message_end

; Hello for the Commodore Plus/4 with the built-in assembler (ACME syntax).
; BASIC 3.5 starts at $1001. The text screen is at $0C00 and its
; attributes at $0800: a colour (bits 0-3) and a luminance (bits 4-6) for
; each character. The TED's registers are at $FF00-$FF1F.

SCREEN  = $0c00         ; the screen, 40 columns by 25 rows
ATTR    = $0800         ; its attributes
BGCOL0  = $ff15         ; TED: background colour
EXTCOL  = $ff19         ; TED: border colour
CHROUT  = $ffd2         ; KERNAL: print the character in A

        * = $1001
        ; 10 SYS 4109: link, line number, SYS, the digits, end of line
        !byte <next, >next, $0a, $00, $9e, $34, $31, $30, $39, $00
next    !byte $00, $00  ; end of the BASIC program

start   lda #$93        ; clear the screen
        jsr CHROUT
        ldx #0
print   lda message,x
        beq colours
        jsr CHROUT
        inx
        bne print
colours lda #$00        ; black background
        sta BGCOL0
        lda #$6e        ; dark blue border, luminance 6
        sta EXTCOL
        ldx #message_end-message-2  ; the last letter (not the 0)
paint   lda #$77        ; yellow letters, luminance 7
        sta ATTR,x
        dex
        bpl paint
done    rts             ; back to BASIC

message !text "HELLO, PLUS/4!", 0
message_end

; Hello for the MEGA65 with the built-in assembler (ACME syntax, the
; 45GS02 instructions on). A program of the MEGA65's own mode loads at $2001
; behind a BASIC 65 line. The 45GS02 reaches all of its 28-bit address space
; through a 32-bit pointer in the zero page and the [zp],Z mode, whatever the
; memory map: this program writes the text into the screen RAM at $0800 of
; bank 0 and the colours into the VIC-IV at $FFD3020 (the 28-bit address of
; $D020) that way.

ptr     = $fb           ; 4 bytes: a 32-bit pointer for [ptr],z

        * = $2001
        ; 10 BANK 0:SYS 8209: link, line number, BANK ($FE $02), "0:",
        ; SYS ($9E), the digits, end of line
        !word next
        !word 10
        !byte $fe, $02
        !pet "0:"
        !byte $9e
        !pet "8209"
        !byte $00
next    !byte $00, $00  ; end of the BASIC program

start   ldq screen      ; Q (A, X, Y, Z) = the 32-bit address of the screen
        stq ptr
        ldx #0
        ldz #0
print   lda message,x
        beq colours
        sta [ptr],z     ; a flat 28-bit store: NOP prefix, STA (zp),Z
        inx
        inz
        bra print
colours ldq border
        stq ptr
        ldz #0
        lda #6          ; blue
        sta [ptr],z     ; the border
        inz
        sta [ptr],z     ; and the background
        rts             ; back to BASIC 65

screen  !32 $00000800   ; the text screen of MEGA65 mode
border  !32 $0ffd3020   ; $D020 in the MEGA65 I/O area
message !scr "HELLO, MEGA65!"
        !byte 0

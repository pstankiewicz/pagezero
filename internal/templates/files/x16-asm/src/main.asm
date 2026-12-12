; Hello for the Commander X16 with the built-in assembler (ACME syntax, the
; 65C02 instructions on). BASIC starts at $0801, as on the C64. The program
; writes its text straight into VERA's video RAM: the text screen is the
; tile map of layer 1, two bytes a cell (the screen code, then the colour:
; background in the high nibble, foreground in the low one).

VERA_ADDR_L = $9f20     ; VERA: video RAM address, bits 7-0
VERA_ADDR_M = $9f21     ; bits 15-8
VERA_ADDR_H = $9f22     ; bit 16, and the increment in bits 7-4
VERA_DATA0  = $9f23     ; data port 0: reads and writes video RAM
VERA_CTRL   = $9f25     ; ADDRSEL in bit 0
L1_MAPBASE  = $9f35     ; layer 1 map base, address bits 16-9

        * = $0801
        ; 10 SYS 2061: link, line number, SYS, the digits, end of line
        !byte <next, >next, $0a, $00, $9e, $32, $30, $36, $31, $00
next    !byte $00, $00  ; end of the BASIC program

start   stz VERA_CTRL   ; use address port 0
        lda L1_MAPBASE  ; the map starts at L1_MAPBASE * 512
        asl             ; carry = address bit 16, A = bits 15-8
        sta VERA_ADDR_M
        stz VERA_ADDR_L
        lda #0
        rol             ; A = address bit 16
        ora #$10        ; step 1 after each access
        sta VERA_ADDR_H
        ldx #0
print   lda message,x
        beq done
        sta VERA_DATA0  ; the character
        lda #$61        ; white (1) on blue (6)
        sta VERA_DATA0  ; its colour
        inx
        bra print
done    rts             ; back to BASIC

message !scr "HELLO, X16!"
        !byte 0

; Raster interrupt demo for the built-in assembler (ACME syntax).
; Two stacked interrupts paint a coloured band of the border.

RASTER_A = 90           ; the band starts here
RASTER_B = 130          ; and ends here

        * = $0801
        !byte $0b, $08, $0a, $00, $9e, $32, $30, $36, $31, $00, $00, $00   ; 10 SYS 2061

; Point the interrupt vector at a routine and ask for it at a raster line.
!macro next_irq .vec, .line {
        lda #<.vec
        sta $fffe
        lda #>.vec
        sta $ffff
        lda #.line
        sta $d012
}

start   sei
        lda #$7f
        sta $dc0d       ; no CIA interrupts
        sta $dd0d
        lda $dc0d       ; acknowledge any that are pending
        lda $dd0d
        lda #$35
        sta $01         ; I/O and RAM only: the vector at $fffe is ours
        lda #$1b
        sta $d011       ; raster line bit 8 = 0
        lda #$01
        sta $d01a       ; raster interrupts on
        lda #$ff
        sta $d019       ; clear anything pending
        +next_irq band_on, RASTER_A
        cli
forever jmp forever

band_on pha
        lda #$02        ; red
        sta $d020
        +next_irq band_off, RASTER_B
        lda #$ff
        sta $d019
        pla
        rti

band_off
        pha
        lda #$00        ; black
        sta $d020
        +next_irq band_on, RASTER_A
        lda #$ff
        sta $d019
        pla
        rti

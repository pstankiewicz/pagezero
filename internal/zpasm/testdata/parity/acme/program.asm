; a small raster demo written for the parity tests
VIC         = $d000
BORDER      = $d020
BACKGROUND  = $d021
RASTER      = $d012
IRQVEC      = $0314
SCREEN      = $0400
COLORRAM    = $d800
zp_ptr      = $fb
zp_tmp      = $fd

NUMBARS     = 6

        * = $0801
        !byte $0b, $08, $0a, $00, $9e
        !text "2061"
        !byte 0, 0, 0

        * = $080d
entry   sei
        lda #$7f
        sta $dc0d
        sta $dd0d
        lda $dc0d
        lda $dd0d
        lda #$01
        sta $d01a
        lda #$1b
        sta $d011
        lda #50
        sta RASTER
        lda #<irq
        sta IRQVEC
        lda #>irq
        sta IRQVEC+1
        jsr clear
        jsr colors
        cli
        jmp *

!zone clear
clear   lda #<SCREEN
        sta zp_ptr
        lda #>SCREEN
        sta zp_ptr+1
        ldx #4
        lda #$20
.page   ldy #0
.byte   sta (zp_ptr),y
        iny
        bne .byte
        inc zp_ptr+1
        dex
        bne .page
        rts

!zone colors
colors  ldx #0
.l      lda bars,x
        sta COLORRAM,x
        sta COLORRAM+$100,x
        inx
        bne .l
        rts

!zone irq
irq     inc BORDER
        lda counter
        and #NUMBARS
        tax
        lda bars,x
        sta BACKGROUND
        inc counter
        lda #$01
        sta $d019
        dec BORDER
        jmp $ea31

counter !byte 0
bars    !byte 0, 6, 14, 3, 1, 3, 14, 6
        !fill 248, 1

!macro delay .n {
        !if .n > 2 {
                !for i, 1, .n / 2 {
                        nop
                }
        }
}

wait    +delay 10
        rts
sprites !byte %00111100, %01111110, %11111111
        !byte %11111111, %11111111, %01111110
        !byte %00111100
        !align 63, 0

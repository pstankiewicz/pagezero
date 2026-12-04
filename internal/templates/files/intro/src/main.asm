; Intro: a logo made of screen cells and a tiny tune, played from the
; system interrupt. Built-in assembler, ACME syntax. The logo and the tune
; are original and tiny on purpose: replace logo.asm and music.asm with
; your own.

SCREEN     = $0400
LOGO_ROW   = 9          ; first screen row of the logo

ptr        = $fb        ; zero page work cells
bytes_left = $fd
cur        = $fe
bitc       = $02

        * = $0801
        !byte $0b, $08, $0a, $00, $9e, $32, $30, $36, $31, $00, $00, $00   ; 10 SYS 2061

start   lda #$00
        sta $d020
        sta $d021
        jsr $e544       ; clear the screen
        jsr draw_logo
        jsr music_init
        sei
        lda #<irq
        sta $0314
        lda #>irq
        sta $0315
        cli
forever jmp forever

; The system interrupt calls this once per frame.
irq     jsr music_play
        jmp $ea31

; Plot the logo: 5 rows of 5 bytes, one screen cell per bit.
draw_logo
        lda #<(SCREEN + LOGO_ROW * 40)
        sta ptr
        lda #>(SCREEN + LOGO_ROW * 40)
        sta ptr + 1
        ldx #0          ; offset into logo_data
dl_row  ldy #0          ; screen column
        lda #5
        sta bytes_left
dl_byte lda logo_data,x
        sta cur
        inx
        lda #8
        sta bitc
dl_bit  asl cur
        bcc dl_empty
        lda #$a0        ; a reversed space
        sta (ptr),y
dl_empty
        iny
        dec bitc
        bne dl_bit
        dec bytes_left
        bne dl_byte
        clc             ; next screen row
        lda ptr
        adc #40
        sta ptr
        bcc dl_same
        inc ptr + 1
dl_same cpx #25
        bne dl_row
        rts

!source "logo.asm"
!source "music.asm"

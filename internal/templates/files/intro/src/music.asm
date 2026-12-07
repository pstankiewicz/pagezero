; A tiny original tune and a player for one SID voice.
; music_init sets the voice up; music_play runs once per frame.

NOTE_FRAMES = 10        ; frames per note

music_init
        lda #$0f
        sta $d418       ; volume
        lda #$00
        sta $d402       ; pulse width $0800
        lda #$08
        sta $d403
        lda #$09
        sta $d405       ; attack 0, decay 9
        lda #$00
        sta $d406       ; sustain 0, release 0
        lda #$00
        sta mus_pos
        lda #$01
        sta mus_timer
        rts

music_play
        dec mus_timer
        beq mp_next
        lda mus_timer
        cmp #3
        bne mp_done
        lda #$40
        sta $d404       ; gate off before the next note
mp_done rts
mp_next lda #NOTE_FRAMES
        sta mus_timer
        ldx mus_pos
        lda mus_melody,x
        bpl mp_note
        ldx #0          ; $ff: start again
        lda mus_melody
mp_note tay
        inx
        stx mus_pos
        lda freq_lo,y
        sta $d400
        lda freq_hi,y
        sta $d401
        lda #$41
        sta $d404       ; pulse wave, gate on
        rts

mus_pos   !byte 0
mus_timer !byte 1

; Note numbers into the frequency table, $ff ends the tune.
mus_melody
        !byte 0, 3, 6, 3, 1, 4, 7, 4
        !byte 2, 5, 6, 5, 3, 2, 1, 0
        !byte $ff

; PAL frequencies of A3 C4 D4 E4 F4 G4 A4 C5.
freq_lo !byte $a2, $67, $88, $ed, $3b, $13, $44, $ce
freq_hi !byte $0e, $11, $13, $15, $17, $1a, $1d, $22

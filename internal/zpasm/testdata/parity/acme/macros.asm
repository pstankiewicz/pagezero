; macros, zones, local labels, anonymous labels
        * = $1000

!macro ldax .value {
        lda #<.value
        ldx #>.value
}

!macro inc16 .addr {
        inc .addr
        bne .skip
        inc .addr + 1
.skip
}

!macro fill_screen .ch, .count {
        ldx #0
.l      lda #.ch
        sta $0400,x
        inx
        cpx #.count
        bne .l
}

!macro twice .m {
        nop
        nop
}

!zone init
init    +ldax message
        +inc16 counter
        +inc16 $fb
        +fill_screen 32, 40
        +fill_screen 65, 10
.loop   dex
        bne .loop
        rts

!zone main
main    lda #1
.loop   sta $d020
        dec counter
        bne .loop
        jmp init

!zone second {
second  ldx #3
.loop   dex
        bne .loop
        rts
}

; cheap local labels
cheap1  lda #0
@loop   inx
        bne @loop
cheap2  ldy #4
@loop   dey
        bne @loop

; anonymous labels
        ldx #5
-       dex
        bne -
        ldy #3
--      ldx #3
-       dex
        bne -
        dey
        bne --
        jmp +
        nop
+       jmp ++
        nop
+
++      rts

counter !byte 0
message !text "msg"

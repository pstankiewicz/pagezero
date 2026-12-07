; zero page versus absolute, and operand forms
        * = $1000
zp = $20
big = $1234
        lda zp
        lda zpf
        lda zp + 1
        lda $0020
        lda @w zp
        lda @b zp
        lda @w $20
        sta zp,x
        ldx zp,y
        stx zp,y
        sty zp,x
        jmp zp
        jsr $0020
        bit zp
        lda #zp
        lda #<big
        lda #>big
        lda #zpf
        lda (zp),y
        lda (zp,x)
        lda $ff
        lda $100
        lda 255
        lda 256
        lda big
        lda big,x
        lda big,y
        lda zp,x
        lda zpf,x
        lda zpfwd2 - 1
here    lda here
        lda *
        lda here - 1
        lda <big
        lda >big
        lda (zp + 2),y
        lda ((zp + 2) * 2),y
        ldx #-1
        ldx #-128
        ldy #255
        cmp #'z'
        ora #%11110000
        eor #$0f ^ 3
        and #(1 + 2) * 3
        adc #<(big + 1)
        sbc #>(big - $1000)
        inc zp
        dec big
        lsr zp,x
        rol big,x
        ror
        nop
        brk
        beq here
        bne there
        bcc there
        bcs there
there   bvc there
        bvs there
        bpl there
        bmi there
        clc
        sec
        cli
        sei
        clv
        cld
        sed
        php
        plp
        pha
        pla
        tax
        tay
        txa
        tya
        tsx
        txs
        rti
        rts
zpf = $12
zpfwd2 = $9000

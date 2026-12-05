clear:
        ldx #0
!l:     sta $0400,x
        inx
        bne !l-
        rts

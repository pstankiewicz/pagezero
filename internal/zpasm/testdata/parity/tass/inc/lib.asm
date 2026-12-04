; library routines
libroutine
        ldx #0
-       lda lib_table,x
        sta $0400,x
        inx
        cpx #4
        bne -
        rts
lib_table
        .text "lib!"

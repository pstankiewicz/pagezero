; includes and binary files
        * = $3000
        !source "inc/lib.asm"
start   jsr libroutine
        jmp start
        !binary "data.bin"
        !binary "data.bin", 4
        !binary "data.bin", 4, 2
        !source "inc/lib2.asm"
        !byte helper_size
        !pseudopc $c000 {
relocated
        lda relocated2
        jmp relocated
relocated2
        !byte $11
}
after   !byte $22
        !word relocated, relocated2, after

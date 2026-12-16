; Part 2 of a trackmo, loaded by the loader call of part 1.
        * = $2000

        lda #$5a
        sta $c000       ; a marker: this part ran (the tests look for it)
loop    inc $d020       ; the border flashes through all colours
        jmp loop

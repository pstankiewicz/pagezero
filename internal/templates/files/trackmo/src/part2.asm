; Part 2 of a trackmo, loaded by the loader call of part 1.
        * = $2000

loop    inc $d020       ; the border flashes through all colours
        jmp loop

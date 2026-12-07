; data directives
        * = $c000
        .byte 1, 2, $ff, %1010, 'a', "b"
        .word $1234, 65535, label
        .long $123456
        .dword $12345678
        .char -1, -128, 127
        .sint -1, -32768
label   .text "Hello, World", 13, 0
        .null "zero"
        .ptext "pascal"
        .fill 3, 0
        .fill 4, $aa
        .align 16, $ea
        .align 4, $11
        .byte <label, >label
        .byte "x" + 1
        .text "A", "B"
        .byte 3 * 4 + 1, (3 + 4) * 2, 100 / 7, 100 % 7, 100 // 7
        .byte 1 << 4, $f0 >> 4, $0f & $3c, $0f | $30, 5 ^ 1
        .byte 3 > 2, 3 < 2, 3 == 3, 3 != 3, 2 >= 2, 2 <= 1
        .byte (1 + 2) * 3 - 4
        .word 2 ** 8, 2 ** 3 ** 2
        .byte int(3.7), int(sin(pi / 2) * 100)
        .word label - $c000 + 5
        .enc "screen"
        .text "Hello World@"
        .enc "none"
        .text "Hello World@"
        .byte true, false
        .byte len("four")
        .byte abs(-3)

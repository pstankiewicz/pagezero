; data directives
        * = $c000
        !byte 1, 2, $ff, %1010, 'a', "b"
        !by 3
        !8 4
        !word $1234, 65535, label
        !wo 7
        !16 8
        !24 $123456
        !32 $12345678
        !be16 $1234
        !be24 $123456
        !be32 $12345678
        !le16 $1234
        !le24 $123456
        !le32 $12345678
label   !text "Hello, World", 13, 0
        !pet "Hello World"
        !scr "Hello World@[]"
        !raw "Raw"
        !fill 3
        !fill 4, $aa
        !fi 2, 9
        !align 15, 0
        !align 3, 3, $11
        !byte <label, >label
        !byte -1, -128, 255
        !word -1, -32768
        !byte 'x' + 1
        !text "A", "B"
        !hex 01 23 45 ab
        !byte 3 * 4 + 1, (3 + 4) * 2, 100 / 7, 100 % 7, 7 div 2
        !byte 1 << 4, $f0 >> 4, $0f & $3c, $0f | $30, 5 xor 1
        !byte 3 > 2, 3 < 2, 3 = 3, 3 != 3, 2 >= 2, 2 <= 1
        !byte !0 & 1, 7 & !1
        !byte (1 + 2) * 3 - 4
        !word 2 ^ 8, 2 ^ 3 ^ 2
        !byte int(3.7), int(sin(1.5707963) * 100)
        !word label - $c000 + 5

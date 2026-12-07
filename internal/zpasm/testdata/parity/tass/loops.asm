; loops, conditionals, sine table, logical blocks, include
        * = $2000
DEBUG = 1
SIZE  = 8

        .if DEBUG == 1
        .byte $de, $bd
        .else
        .byte $00
        .endif

        .if DEBUG > 5
        .byte 1
        .elsif DEBUG > 0
        .byte 2
        .else
        .byte 3
        .fi

        .ifne DEBUG
        .byte 4
        .endif
        .ifeq DEBUG
        .byte 5
        .endif

        .for i = 0, i < SIZE, i += 1
        .byte i * 2
        .next

        .for i = 3, i > 0, i -= 1
        .byte $80 + i
        .next

        .rept 3
        nop
        .endrept

        .for i = 0, i < 4, i += 1
        lda table + i
        sta $0400 + i
        .next

        .for y = 0, y < 3, y += 1
        .for x = 0, x < 3, x += 1
        .byte y * 16 + x
        .next
        .next

sinus
        .for a = 0, a < 32, a += 1
        .byte 128 + int(127 * sin(a * 3.14159265 / 16))
        .next

; variables
count   := 0
        .rept 4
        .byte count
count   := count + 1
        .endrept
        .byte $ee

table   .fill 4, $55

        .if (SIZE & 1) == 0
        .byte $e0
        .endif
        .if SIZE > 4
        .if SIZE > 6
        .byte $e1
        .else
        .byte $e2
        .endif
        .endif

        .include "inc/lib.asm"
start   jsr libroutine
        .binary "data.bin"
        .binary "data.bin", 4
        .binary "data.bin", 4, 2
        .include "inc/lib2.asm"
        .byte helper_size
        .logical $c000
relocated
        lda relocated2
        jmp relocated
relocated2
        .byte $11
        .here
after   .byte $22
        .word relocated, relocated2, after

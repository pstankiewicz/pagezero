; loops, conditionals, sine table
        * = $2000
DEBUG = 1
SIZE  = 8

!if DEBUG = 1 {
        !byte $de, $bd
} else {
        !byte $00
}

!if DEBUG > 5 {
        !byte 1
} else {
        !byte 2
}

!ifdef DEBUG {
        !byte 3
}
!ifndef NOPE {
        !byte 4
}
!ifdef LATER {
        !byte 5
} else {
        !byte 6
}
LATER = 1

!for i, 0, SIZE - 1 {
        !byte i * 2
}

!for i, 3, 1 {
        !byte $80 + i
}

; unrolled code
!for i, 0, 3 {
        lda table + i
        sta $0400 + i
}

; nested loops
!for y, 0, 2 {
        !for x, 0, 2 {
                !byte y * 16 + x
        }
}

; sine table
sinus
!for a, 0, 31 {
        !byte 128 + int(127 * sin(a * 3.14159265 / 16))
}

!set count = 0
!do while count < 4 {
        !byte count
        !set count = count + 1
}
        !byte $ee

table   !fill 4, $55

; conditional code with a computed condition
!if (SIZE & 1) = 0 {
        !byte $e0
}
!if SIZE > 4 {
        !if SIZE > 6 {
                !byte $e1
        } else {
                !byte $e2
        }
}

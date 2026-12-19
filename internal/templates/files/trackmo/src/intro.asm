; Part 1 of a trackmo. Spindle's boot program loads this file to $0800 and
; jumps to its first byte. Interrupts are off and $01 is $35.
LOADER = $0200          ; the resident page of the loader (spin -r 02)

        * = $0800

        lda #$06
        sta $d020       ; blue border while part 2 loads
        sta $d021
        jsr LOADER      ; the next part of the script: part 2 to $2000
        jmp $2000

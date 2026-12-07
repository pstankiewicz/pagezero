; 8K cartridge for the built-in assembler (ACME syntax).
; The program is assembled at $8000, where the cartridge's ROM appears. The
; KERNAL's reset routine looks for the "CBM80" signature at $8004 and, when
; it finds it, jumps through the cold start vector at $8000.

SCREEN = $0400
COLOUR = $d800

        * = $8000
        !word cold              ; cold start (power on, reset)
        !word warm              ; warm start (RESTORE)
        !byte $c3, $c2, $cd, $38, $30   ; "CBM80"

cold    sei
        stx $d016               ; the KERNAL's own start-up, but no BASIC
        jsr $fda3               ; initialise the I/O chips
        jsr $fd50               ; test and clear the RAM
        jsr $fd15               ; set the I/O vectors
        jsr $ff5b               ; initialise the VIC and clear the screen
        cli

        ldx #0
show    lda text,x
        beq done
        sta SCREEN + 40*11 + 9,x
        lda #1                  ; white
        sta COLOUR + 40*11 + 9,x
        inx
        bne show
done    jmp done                ; the program runs here forever

warm    jmp cold                ; RESTORE starts the program again

text    !scr "hello from a cartridge", 0

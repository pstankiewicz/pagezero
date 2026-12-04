; EasyFlash boot code for the built-in assembler (ACME syntax).
; At reset the cartridge is in Ultimax mode: only the ROMH chip of bank 0 is
; visible, at $E000-$FFFF, and the CPU takes its vectors from the end of it.
; This code switches the cartridge to 16K mode and starts the C64's normal
; reset, which finds the "CBM80" signature in ROML ($8000) and starts the
; program there. The switch pulls the ROMH chip away from under the running
; code, so the last steps run from RAM.

EF_BANK = $de00                 ; bank number
EF_MODE = $de02                 ; bit 7 LED, bits 0-2 mode ($07 = 16K)

        * = $e000
boot    sei
        ldx #$ff
        txs
        cld
        ldx #stub_len - 1
copy    lda stub_src,x
        sta $0200,x
        dex
        bpl copy
        jmp $0200

stub_src
!pseudopc $0200 {
        lda #0
        sta EF_BANK             ; bank 0
        lda #$87
        sta EF_MODE             ; LED on, 16K mode: ROML and ROMH at $8000 and $A000
        jmp ($fffc)             ; the KERNAL's reset routine
}
stub_len = * - stub_src

nmi     rti

        * = $fffa
        !word nmi               ; NMI
        !word boot              ; reset
        !word nmi               ; IRQ

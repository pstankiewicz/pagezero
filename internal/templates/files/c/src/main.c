/* Cycles the border colour. The same source builds with cc65, oscar64 and
 * llvm-mos: it touches the hardware through a plain pointer and includes
 * no compiler specific header. */

#define BORDER (*(volatile unsigned char *)0xd020)
#define BACKGROUND (*(volatile unsigned char *)0xd021)

static void delay(void)
{
    volatile unsigned int i;
    for (i = 0; i < 3000; ++i) {
    }
}

int main(void)
{
    unsigned char colour = 0;

    BACKGROUND = 0;
    for (;;) {
        BORDER = colour;
        colour = (unsigned char)((colour + 1) & 15);
        delay();
    }
    return 0;
}

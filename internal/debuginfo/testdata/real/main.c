unsigned char counter;
int total = 5;

static void bump(unsigned char n)
{
    counter += n;
    total = total + n;
}

int main(void)
{
    unsigned char i;
    for (i = 0; i < 3; ++i) {
        bump(i);
    }
    return 0;
}

#define NOINLINE __attribute__((noinline))
volatile unsigned char sink8, sinkz;
volatile unsigned sink16;
volatile unsigned long sink32;
volatile unsigned char *volatile sinkp;
struct S { unsigned char a; unsigned b; };
NOINLINE static void helper0(void)
{
    sinkz = 0xEE;
}
NOINLINE static void f1(unsigned char a)
{
    sink8 = a;
    sinkz = 0x01;
}
NOINLINE static void f2(unsigned char a, unsigned char b)
{
    sink8 = a;
    sink8 = b;
    sinkz = 0x02;
}
NOINLINE static void f3(unsigned char a, unsigned b)
{
    sink8 = a;
    sink16 = b;
    sinkz = 0x03;
}
NOINLINE static void f4(unsigned a, unsigned char b)
{
    sink16 = a;
    sink8 = b;
    sinkz = 0x04;
}
NOINLINE static void f5(unsigned a)
{
    sink16 = a;
    sinkz = 0x05;
}
NOINLINE static void f6(unsigned a, unsigned b)
{
    sink16 = a;
    sink16 = b;
    sinkz = 0x06;
}
NOINLINE static void f7(unsigned long a)
{
    sink32 = a;
    sinkz = 0x07;
}
NOINLINE static void f8(unsigned long a, unsigned char b)
{
    sink32 = a;
    sink8 = b;
    sinkz = 0x08;
}
NOINLINE static void f9(unsigned char * q)
{
    sinkp = q;
    sinkz = 0x09;
}
NOINLINE static void f10(unsigned char a, unsigned char * q)
{
    sink8 = a;
    sinkp = q;
    sinkz = 0x0A;
}
NOINLINE static void f11(unsigned char a, unsigned char b, unsigned char c)
{
    sink8 = a;
    sink8 = b;
    sink8 = c;
    sinkz = 0x0B;
}
NOINLINE static void f12(unsigned char a, unsigned char b)
{
    sink8 = b;
    sinkz = 0x0C;
}
NOINLINE static void f13(unsigned char a, unsigned char b)
{
    sink8 = a;
    sinkz = 0x0D;
}
NOINLINE static void f14(unsigned char a)
{
    sinkz = 0x0E;
}
NOINLINE static void f15(unsigned char a, unsigned b)
{
    sink16 = b;
    sinkz = 0x0F;
}
NOINLINE static void f16(struct S s)
{
    sink8 = s.a;
    sink16 = s.b;
    sinkz = 0x10;
}
NOINLINE static void f17(unsigned char a, unsigned char b, unsigned char c, unsigned char d)
{
    sink8 = a;
    sink8 = b;
    sink8 = c;
    sink8 = d;
    sinkz = 0x11;
}
NOINLINE static void f18(unsigned char a)
{
    sink8 = a;
    helper0();
    sinkz = 0x12;
}
NOINLINE static void f19(unsigned a, unsigned char b)
{
    sink16 = a;
    helper0();
    sink8 = b;
    sinkz = 0x13;
}
NOINLINE static void f20(unsigned char a, unsigned b)
{
    sink8 = a;
    sink16 = b;
    { unsigned char i; for (i = 0; i < 2; i++) sink16 += b; }
    sinkz = 0x14;
}
NOINLINE static void f21(unsigned char * q, unsigned char b)
{
    sinkp = q;
    helper0();
    sink8 = b;
    sinkz = 0x15;
}
NOINLINE static void f22(unsigned a, unsigned b, unsigned char c)
{
    sink16 = a;
    helper0();
    sink8 = c;
    sinkz = 0x16;
}
volatile unsigned char in_f1_a;
volatile unsigned char in_f2_a;
volatile unsigned char in_f2_b;
volatile unsigned char in_f3_a;
volatile unsigned in_f3_b;
volatile unsigned in_f4_a;
volatile unsigned char in_f4_b;
volatile unsigned in_f5_a;
volatile unsigned in_f6_a;
volatile unsigned in_f6_b;
volatile unsigned long in_f7_a;
volatile unsigned long in_f8_a;
volatile unsigned char in_f8_b;
unsigned char *volatile in_f9_q;
volatile unsigned char in_f10_a;
unsigned char *volatile in_f10_q;
volatile unsigned char in_f11_a;
volatile unsigned char in_f11_b;
volatile unsigned char in_f11_c;
volatile unsigned char in_f12_a;
volatile unsigned char in_f12_b;
volatile unsigned char in_f13_a;
volatile unsigned char in_f13_b;
volatile unsigned char in_f14_a;
volatile unsigned char in_f15_a;
volatile unsigned in_f15_b;
volatile unsigned char in_f16_s_a;
volatile unsigned in_f16_s_b;
volatile unsigned char in_f17_a;
volatile unsigned char in_f17_b;
volatile unsigned char in_f17_c;
volatile unsigned char in_f17_d;
volatile unsigned char in_f18_a;
volatile unsigned in_f19_a;
volatile unsigned char in_f19_b;
volatile unsigned char in_f20_a;
volatile unsigned in_f20_b;
unsigned char *volatile in_f21_q;
volatile unsigned char in_f21_b;
volatile unsigned in_f22_a;
volatile unsigned in_f22_b;
volatile unsigned char in_f22_c;
int main(void)
{
    struct S s;
    in_f1_a = 0x31;
    in_f2_a = 0x4E;
    in_f2_b = 0x55;
    in_f3_a = 0x6B;
    in_f3_b = 0x7572;
    in_f4_a = 0x8B88;
    in_f4_b = 0x8F;
    in_f5_a = 0xA8A5;
    in_f6_a = 0xC5C2;
    in_f6_b = 0xCCC9;
    in_f7_a = 0xE8E5E2DFUL;
    in_f8_a = 0x0502FFFCUL;
    in_f8_b = 0x03;
    in_f9_q = (unsigned char *)0x1C19;
    in_f10_a = 0x36;
    in_f10_q = (unsigned char *)0x403D;
    in_f11_a = 0x53;
    in_f11_b = 0x5A;
    in_f11_c = 0x61;
    in_f12_a = 0x70;
    in_f12_b = 0x77;
    in_f13_a = 0x8D;
    in_f13_b = 0x94;
    in_f14_a = 0xAA;
    in_f15_a = 0xC7;
    in_f15_b = 0xD1CE;
    in_f16_s_a = 0xE4; in_f16_s_b = 0xEAE7;
    in_f17_a = 0x01;
    in_f17_b = 0x08;
    in_f17_c = 0x0F;
    in_f17_d = 0x16;
    in_f18_a = 0x1E;
    in_f19_a = 0x3E3B;
    in_f19_b = 0x42;
    in_f20_a = 0x58;
    in_f20_b = 0x625F;
    in_f21_q = (unsigned char *)0x7875;
    in_f21_b = 0x7C;
    in_f22_a = 0x9592;
    in_f22_b = 0x9C99;
    in_f22_c = 0xA0;
    for (;;) {
        f1(in_f1_a);
        f2(in_f2_a, in_f2_b);
        f3(in_f3_a, in_f3_b);
        f4(in_f4_a, in_f4_b);
        f5(in_f5_a);
        f6(in_f6_a, in_f6_b);
        f7(in_f7_a);
        f8(in_f8_a, in_f8_b);
        f9(in_f9_q);
        f10(in_f10_a, in_f10_q);
        f11(in_f11_a, in_f11_b, in_f11_c);
        f12(in_f12_a, in_f12_b);
        f13(in_f13_a, in_f13_b);
        f14(in_f14_a);
        f15(in_f15_a, in_f15_b);
        s.a = in_f16_s_a; s.b = in_f16_s_b;
        f16(s);
        f17(in_f17_a, in_f17_b, in_f17_c, in_f17_d);
        f18(in_f18_a);
        f19(in_f19_a, in_f19_b);
        f20(in_f20_a, in_f20_b);
        f21(in_f21_q, in_f21_b);
        f22(in_f22_a, in_f22_b, in_f22_c);
        *(volatile unsigned char *)0xd020 = sinkz;
    }
    return 0;
}

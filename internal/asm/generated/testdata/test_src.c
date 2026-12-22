#include <stdint.h>

// gocc: Test_fn_4818_0(a int32, b int, c int8, res *int)
void test_fn_fn_4818_0(int a, long b, char c, long *res) {
    *res = (c*a) + b;

    return;
}

// gocc: Test_fn_111_0(a, b, c byte)
void test_fn_111_0(uint8_t a, uint8_t b, uint8_t c) {
    (c*a) + b;
}

// gocc: Test_fn_111_1(a, b, c byte) byte
uint8_t test_fn_111_1(uint8_t a, uint8_t b, uint8_t c) {
    return (c*a) + b;
}

// gocc: Test_fn_1114_1(a, b, c byte, d int32) byte
uint8_t test_fn_1114_1(uint8_t a, uint8_t b, uint8_t c, int d) {
    return (c*a) + b + d;
}

// gocc: Test_fn_282_2(a int16, b int, c int16) int16
short test_fn_282_2(short a, long b, short c) {
    return (c*a) + b;
}

// gocc: Test_fn_481_1(a int32, b int, c int8) byte
uint8_t test_fn_481_1(int a, long b, char c) {
    return (c*a) + b;
}

// gocc: Test_fn_444_4(a int32, b int32, c int32) int32
int test_fn_444_4(int a, int b, int c) {
    return (c*a) + b;
}

// gocc: Test_fn_44F4F8_4(a int32, b int32, c float32, d float64) int32
int test_fn_44F4F8_4(int a, int b, float c, double d) {
    return (c*a) + b + d;
}

// gocc: Test_fn_F4F4F8_F8(a, b float32, c float64) float64
double test_fn_F4F4F8_F8(float a, float b, double c) {
    return (c*a) + b;
}

// gocc: Test_fn_888888_8(a,b,c,d,e,f int) int
long test_fn_888888_8(long a, long b, long c, long d, long e, long f) {
    return (c*a) + b + (f*d) + e;
}

// gocc: Test_fn_sq_floats(input []float32, output []float32)
void test_fn_sq_floats(float *input, long input_len, long input_cap, float *output, long output_len, long output_cap) {
    for (int i = 0; i < input_len; i++) {
        output[i] = input[i] * input[i];
    }
}

// Functions with variants: the C code takes a pointer and a length for every
// string and slice, and is entered with either. Each has a parameter after
// the first of them, which is read from the wrong place if the capacity
// word of the frame is not skipped.

// The string form is the main signature here and the []byte one the variant.
// gocc: Test_fn_sum_string(data string, bias int) int
// gocc-variant: Test_fn_sum_bytes(data []byte, bias int) int
long test_fn_sum(const unsigned char *data, long data_len, long bias) {
    long sum = bias;
    for (long i = 0; i < data_len; i++) {
        sum += data[i];
    }
    return sum;
}

// Two strings and an integer, each of the five C arguments at its own weight
// in the result: one that is loaded from the wrong word of the frame, or
// swapped with another, changes it.
// gocc: Test_fn_layout_strings(a, b string, k int) int
// gocc-variant: Test_fn_layout_bytes(a, b []byte, k int) int
// gocc-variant: Test_fn_layout_bytes_string(a []byte, b string, k int) int
long test_fn_layout(const unsigned char *a, long a_len, const unsigned char *b, long b_len, long k) {
    return a[a_len - 1] + 1000 * a_len + 1000000 * b[b_len - 1] + 1000000000 * b_len + 1000000000000 * k;
}

// A slice of another type, a floating-point argument and no result.
// gocc: Test_fn_scale_bytes(dst []float32, src []byte, factor float32)
// gocc-variant: Test_fn_scale_string(dst []float32, src string, factor float32)
void test_fn_scale(float *dst, long dst_len, const unsigned char *src, long src_len, float factor) {
    for (long i = 0; i < src_len && i < dst_len; i++) {
        dst[i] = src[i] * factor;
    }
}

// Slices listed in gocc-omit-cap are a pointer and a length in C; the
// others keep their capacity. As above, each argument has its own weight in
// the result, so one loaded from the wrong word of the frame changes it.
// gocc: Test_fn_omit_cap_mixed(a []int64, b []int32, k int) int
// gocc-omit-cap: a
long test_fn_omit_cap_mixed(const long *a, long a_len, const int *b, long b_len, long b_cap, long k) {
    return a[a_len - 1] + 1000 * a_len + 1000000 * b[b_len - 1] + 1000000000 * b_len +
           1000000000000 * b_cap + 1000000000000000 * k;
}

// Three slices are six arguments without their capacities, which is all the
// integer argument registers of amd64, and nine with them.
// gocc: Test_fn_omit_cap_three(a, b, c []byte) int
// gocc-omit-cap: a, b, c
long test_fn_omit_cap_three(const unsigned char *a, long a_len, const unsigned char *b, long b_len,
                            const unsigned char *c, long c_len) {
    return a[a_len - 1] + 1000 * a_len + 1000000 * b[b_len - 1] + 1000000000 * b_len +
           1000000000000 * c[c_len - 1] + 1000000000000000 * c_len;
}

// Twenty values that live through the whole function and thirty more in each
// of its loops: more than there are registers. The compiler keeps some of
// the twenty in callee-saved registers, stores them before a loop that needs
// the registers and loads them back after it. That store is not the save of
// a register for the caller, which gocc leaves out.
//
// Which registers it stores is up to the compiler. With these numbers clang
// 17 to 21 all store one that way; with 18 and 28, clang 18 did not.
#define PRESSURE_KEPT(X, r) X(0, r) X(1, r) X(2, r) X(3, r) X(4, r) X(5, r) X(6, r) X(7, r) \
    X(8, r) X(9, r) X(10, r) X(11, r) X(12, r) X(13, r) X(14, r) X(15, r) X(16, r) X(17, r) \
    X(18, r) X(19, r)
// the value, the one it is mixed with, and the kept value it starts from
#define PRESSURE_LOOP(X, r) X(r, 0, 3, 0) X(r, 1, 10, 1) X(r, 2, 17, 2) X(r, 3, 24, 3) \
    X(r, 4, 1, 4) X(r, 5, 8, 5) X(r, 6, 15, 6) X(r, 7, 22, 7) X(r, 8, 29, 8) X(r, 9, 6, 9) \
    X(r, 10, 13, 10) X(r, 11, 20, 11) X(r, 12, 27, 12) X(r, 13, 4, 13) X(r, 14, 11, 14) \
    X(r, 15, 18, 15) X(r, 16, 25, 16) X(r, 17, 2, 17) X(r, 18, 9, 18) X(r, 19, 16, 19) \
    X(r, 20, 23, 0) X(r, 21, 0, 1) X(r, 22, 7, 2) X(r, 23, 14, 3) X(r, 24, 21, 4) \
    X(r, 25, 28, 5) X(r, 26, 5, 6) X(r, 27, 12, 7) X(r, 28, 19, 8) X(r, 29, 26, 9)
#define PRESSURE_KEPT_INIT(i, r) unsigned long k##i = seed * (2 * i + 3) + n * (i + 1) + i;
#define PRESSURE_KEPT_NEXT(i, r) k##i = k##i * 3 + total + r;
#define PRESSURE_KEPT_XOR(i, r) ^ k##i
#define PRESSURE_LOOP_INIT(r, i, j, h) unsigned long a##r##_##i = k##h + i;
#define PRESSURE_LOOP_STEP(r, i, j, h) a##r##_##i = (a##r##_##i ^ (v + i)) + a##r##_##j * (2 * i + 1);
#define PRESSURE_LOOP_XOR(r, i, j, h) ^ a##r##_##i
#define PRESSURE_ROUND(r)                               \
    PRESSURE_LOOP(PRESSURE_LOOP_INIT, r)                \
    for (unsigned long i = 0; i < n; i++) {             \
        unsigned long v = (unsigned long)p[i];          \
        PRESSURE_LOOP(PRESSURE_LOOP_STEP, r)            \
    }                                                   \
    total += 0 PRESSURE_LOOP(PRESSURE_LOOP_XOR, r);     \
    PRESSURE_KEPT(PRESSURE_KEPT_NEXT, r)

// gocc: Test_fn_pressure(p []int64, seed uint64) int64
long test_fn_pressure(const long *p, unsigned long n, unsigned long cap, unsigned long seed) {
    unsigned long total = 0;
    PRESSURE_KEPT(PRESSURE_KEPT_INIT, 0)
    PRESSURE_ROUND(0)
    PRESSURE_ROUND(1)
    PRESSURE_ROUND(2)
    return (long)(total PRESSURE_KEPT(PRESSURE_KEPT_XOR, 0));
}

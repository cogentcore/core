// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build cgo

// Helpers of the MSVC x86 runtime that the MSVC-built wgpu_native library for
// 32-bit Windows references, which MinGW does not have.

// Stub for MSVC's const type_info::vftable, referenced for Rust panics.
// A Rust panic that unwinds may crash instead of being reported.
const void* type_info_vftable[2] __asm__("??_7type_info@@6B@") = {0, 0};

// _fltused tells the MSVC linker that floating point is used.
int msvc_fltused __asm__("__fltused") = 0x9875;

typedef unsigned long long u64;
typedef long long i64;

// udivmod returns n / d and sets *rem to n % d, by shifting and subtracting,
// without the 64-bit division helpers of libgcc or compiler-rt: those are
// also in wgpu_native.lib (from Rust), which can make them duplicate symbols.
// Dividing by 0 gives all ones, as Rust checks for 0 before dividing.
static u64 udivmod(u64 n, u64 d, u64* rem) {
	if ((n >> 32) == 0 && (d >> 32) == 0 && d != 0) {
		unsigned int n32 = (unsigned int)n, d32 = (unsigned int)d;
		*rem = n32 % d32;
		return n32 / d32;
	}
	u64 q = 0, r = 0;
	for (int i = 63; i >= 0; i--) {
		r = (r << 1) | ((n >> i) & 1);
		if (r >= d) {
			r -= d;
			q |= 1ULL << i;
		}
	}
	*rem = r;
	return q;
}

// The 64-bit division helpers of MSVC use the stdcall convention (the callee
// pops the arguments), with undecorated names.

__attribute__((stdcall)) u64 msvc_aulldiv(u64 a, u64 b) __asm__("__aulldiv");
__attribute__((stdcall)) u64 msvc_aulldiv(u64 a, u64 b) {
	u64 r;
	return udivmod(a, b, &r);
}

__attribute__((stdcall)) u64 msvc_aullrem(u64 a, u64 b) __asm__("__aullrem");
__attribute__((stdcall)) u64 msvc_aullrem(u64 a, u64 b) {
	u64 r;
	udivmod(a, b, &r);
	return r;
}

// uabs returns the magnitude of a as unsigned, which is right for INT64_MIN.
static u64 uabs(i64 a) { return a < 0 ? -(u64)a : (u64)a; }

__attribute__((stdcall)) i64 msvc_alldiv(i64 a, i64 b) __asm__("__alldiv");
__attribute__((stdcall)) i64 msvc_alldiv(i64 a, i64 b) {
	u64 r;
	u64 q = udivmod(uabs(a), uabs(b), &r);
	return ((a < 0) != (b < 0)) ? -(i64)q : (i64)q;
}

__attribute__((stdcall)) i64 msvc_allrem(i64 a, i64 b) __asm__("__allrem");
__attribute__((stdcall)) i64 msvc_allrem(i64 a, i64 b) {
	u64 r;
	udivmod(uabs(a), uabs(b), &r);
	return a < 0 ? -(i64)r : (i64)r;
}

__asm__(
	// __tls_array is the offset of the TLS slot array in the TEB (fs:0x2c).
	".globl __tls_array\n"
	".set __tls_array, 0x2c\n"

	// __chkstk takes the number of bytes to allocate in eax, touches each
	// new stack page in order (Windows grows the stack one guard page at a
	// time), and moves esp down by that amount, as the MSVC one does.
	".text\n"
	".globl __chkstk\n"
	"__chkstk:\n"
	"	pushl %ecx\n"
	"	leal 8(%esp), %ecx\n" // the stack pointer of the caller
	"1:\n"
	"	cmpl $0x1000, %eax\n"
	"	jb 2f\n"
	"	subl $0x1000, %ecx\n"
	"	orl $0, (%ecx)\n"
	"	subl $0x1000, %eax\n"
	"	jmp 1b\n"
	"2:\n"
	"	subl %eax, %ecx\n"
	"	orl $0, (%ecx)\n"
	"	movl %esp, %eax\n"
	"	movl %ecx, %esp\n"
	"	movl (%eax), %ecx\n" // restore ecx
	"	movl 4(%eax), %eax\n" // the return address
	"	jmp *%eax\n"
);

// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build freebsd || netbsd || openbsd

package desktop

/*
#include <pthread.h>
#include <stdint.h>

static uintptr_t currentThreadID(void) { return (uintptr_t)pthread_self(); }
*/
import "C"

// currentThreadID returns the id of the current thread, which is that of
// pthreads, as each BSD has its own system call for that of the kernel.
func currentThreadID() int { return int(C.currentThreadID()) }

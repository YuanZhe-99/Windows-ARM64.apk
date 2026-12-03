/*
 * Copyright (C) 2014 The Android Open Source Project
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *      http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */
.text
	.text


	.globl	__memcmp16
	.byte	255
	.byte	255
	.byte	255
	.byte	255
	.p2align	4, 0xff
__memcmp16:

	cbz	x2, .Lret0
	lsl	x2, x2, #1
	eor	x8, x0, x1
	tst	x8, #0x7
	b.ne	.Lmisaligned8
	ands	x8, x0, #0x7
	b.ne	.Lmutual_align
	add	x12, x2, #7
	lsr	x12, x12, #3
.Lloop_aligned:
	ldr	x3, [x0], #8
	ldr	x4, [x1], #8
.Lstart_realigned:
	subs	x12, x12, #1
	eor	x6, x3, x4
	csinv	x7, x6, xzr, ne
	cbz	x7, .Lloop_aligned
	cbnz	x12, .Lnot_limit
	ands	x2, x2, #0x7
	b.eq	.Lnot_limit
	lsl	x2, x2, #3
	mov	x13, #-1                        // =0xffffffffffffffff
	lsl	x13, x13, x2
	bic	x3, x3, x13
	bic	x4, x4, x13
.Lnot_limit:
	rev	x6, x6
	clz	x6, x6
	bfxil	x6, xzr, #0, #4
	mov	x13, #65535                     // =0xffff
	lsr	x3, x3, x6
	lsr	x4, x4, x6
	and	x3, x3, x13
	and	x4, x4, x13
	sub	x0, x3, x4
	ret
.Lmutual_align:
	and	x0, x0, #0xfffffffffffffff8
	and	x1, x1, #0xfffffffffffffff8
	add	x2, x2, x8
	lsl	x8, x8, #3
	ldr	x3, [x0], #8
	neg	x8, x8
	ldr	x4, [x1], #8
	mov	x9, #-1                         // =0xffffffffffffffff
	lsr	x9, x9, x8
	add	x12, x2, #7
	orr	x3, x3, x9
	orr	x4, x4, x9
	lsr	x12, x12, #3
	b	.Lstart_realigned
.Lret0:
	mov	x0, #0                          // =0x0
	ret
	.p2align	6
.Lmisaligned8:
	sub	x2, x2, #1
.Ltmp0:
	ldrh	w3, [x0], #2
	ldrh	w4, [x1], #2
	subs	x2, x2, #2
	ccmp	w3, w4, #0, hs
	b.eq	.Ltmp0
	sub	x0, x3, x4
	ret

.Ltmp1:


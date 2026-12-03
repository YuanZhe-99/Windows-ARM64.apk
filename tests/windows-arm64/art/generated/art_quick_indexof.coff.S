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
	.globl	art_quick_indexof
	.byte	255
	.byte	255
	.byte	255
	.byte	255
	.p2align	4, 0xff
art_quick_indexof:

	ldr	w4, [x0, #8]
	add	x0, x0, #16
	lsr	w3, w4, #1
	cmp	w2, #0
	csel	w2, wzr, w2, lt
	cmp	w2, w3
	csel	w2, w3, w2, gt
	mov	x5, x0
	tbz	w4, #0, .Lstring_indexof_compressed
	add	x0, x0, x2, lsl #1
	sub	x0, x0, #2
	sub	w2, w3, w2
	subs	w2, w2, #4
	b.lt	.Lindexof_remainder
.Lindexof_loop4:
	ldrh	w6, [x0, #2]!
	ldrh	w7, [x0, #2]!
	ldrh	w16, [x0, #2]!
	ldrh	w17, [x0, #2]!
	cmp	w6, w1
	b.eq	.Lmatch_0
	cmp	w7, w1
	b.eq	.Lmatch_1
	cmp	w16, w1
	b.eq	.Lmatch_2
	cmp	w17, w1
	b.eq	.Lmatch_3
	subs	w2, w2, #4
	b.ge	.Lindexof_loop4
.Lindexof_remainder:
	adds	w2, w2, #4
	b.eq	.Lindexof_nomatch
.Lindexof_loop1:
	ldrh	w6, [x0, #2]!
	cmp	w6, w1
	b.eq	.Lmatch_3
	subs	w2, w2, #1
	b.ne	.Lindexof_loop1
.Lindexof_nomatch:
	mov	x0, #-1                         // =0xffffffffffffffff
	ret
.Lmatch_0:
	sub	x0, x0, #6
	sub	x0, x0, x5
	asr	x0, x0, #1
	ret
.Lmatch_1:
	sub	x0, x0, #4
	sub	x0, x0, x5
	asr	x0, x0, #1
	ret
.Lmatch_2:
	sub	x0, x0, #2
	sub	x0, x0, x5
	asr	x0, x0, #1
	ret
.Lmatch_3:
	sub	x0, x0, x5
	asr	x0, x0, #1
	ret
.Lstring_indexof_compressed:
	add	x0, x0, x2
	sub	x0, x0, #1
	sub	w2, w3, w2
.Lstring_indexof_compressed_loop:
	subs	w2, w2, #1
	b.lt	.Lindexof_nomatch
	ldrb	w6, [x0, #1]!
	cmp	w6, w1
	b.eq	.Lstring_indexof_compressed_matched
	b	.Lstring_indexof_compressed_loop
.Lstring_indexof_compressed_matched:
	sub	x0, x0, x5
	ret

.Ltmp410:

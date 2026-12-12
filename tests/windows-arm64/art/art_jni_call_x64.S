        .text
        .globl ArtCallWindows
        .seh_proc ArtCallWindows
ArtCallWindows:
        // 32 bytes home space, 256 stack slots, saved result pointer.
        subq $2088, %rsp
        .seh_stackalloc 2088
        .seh_endprologue
        testq %rcx, %rcx
        jz .Linvalid
        testq %rdx, %rdx
        jz .Linvalid
        testq %r8, %r8
        jz .Linvalid
        movq %r8, 2080(%rsp)
        movq %rcx, %rax
        movq %rdx, %r10
        movq 2176(%r10), %r11
        cmpq $256, %r11
        ja .Linvalid
        testq %r11, %r11
        jz .Lregisters
.Lcopy:
        decq %r11
        movq 128(%r10,%r11,8), %rcx
        movq %rcx, 32(%rsp,%r11,8)
        jnz .Lcopy
.Lregisters:
        movq 64(%r10), %xmm0
        movq 72(%r10), %xmm1
        movq 80(%r10), %xmm2
        movq 88(%r10), %xmm3
        movq 0(%r10), %rcx
        movq 8(%r10), %rdx
        movq 16(%r10), %r8
        movq 24(%r10), %r9
        callq *__guard_dispatch_icall_fptr(%rip)
        movq 2080(%rsp), %r10
        movq %rax, (%r10)
        movq %xmm0, 8(%r10)
        movl $1, %eax
        jmp .Lexit
.Linvalid:
        xorl %eax, %eax
.Lexit:
        addq $2088, %rsp
        retq
        .seh_endproc

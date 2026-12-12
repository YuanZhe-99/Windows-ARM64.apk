        .text
        .globl ExecuteSwitchImplAsm
        .seh_proc ExecuteSwitchImplAsm
ExecuteSwitchImplAsm:
        pushq %rbx
        .seh_pushreg %rbx
        subq $32, %rsp
        .seh_stackalloc 32
        .seh_endprologue
        // r84 records the DEX PC in RBX; RCX already holds the context.
        movq %r8, %rbx
        movq %rdx, %rax
        callq *__guard_dispatch_icall_fptr(%rip)
        addq $32, %rsp
        popq %rbx
        retq
        .seh_endproc

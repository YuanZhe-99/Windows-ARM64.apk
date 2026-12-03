        .text
        .p2align 2
        .globl ExecuteSwitchImplAsm
        .seh_proc ExecuteSwitchImplAsm
ExecuteSwitchImplAsm:
        stp     x29, x30, [sp, #-32]!
        .seh_save_fplr_x 32
        stp     x19, x20, [sp, #16]
        .seh_save_regp x19, 16
        mov     x29, sp
        .seh_set_fp
        .seh_endprologue

        // ART records the DEX PC in x19 while the C++ interpreter runs.
        mov     x19, x2
        mov     x20, x1
        adrp    x9, __guard_check_icall_fptr
        ldr     x9, [x9, :lo12:__guard_check_icall_fptr]
        mov     x15, x20
        blr     x9
        blr     x20

        .seh_startepilogue
        ldp     x19, x20, [sp, #16]
        .seh_save_regp x19, 16
        ldp     x29, x30, [sp], #32
        .seh_save_fplr_x 32
        .seh_endepilogue
        ret
        .seh_endproc

        .text
        .p2align 2
        .globl ArtCallWindows
        .seh_proc ArtCallWindows
ArtCallWindows:
        stp     x29, x30, [sp, #-48]!
        .seh_save_fplr_x 48
        stp     x19, x20, [sp, #16]
        .seh_save_regp x19, 16
        str     x21, [sp, #32]
        .seh_save_reg x21, 32
        mov     x29, sp
        .seh_set_fp
        sub     sp, sp, #2048
        .seh_stackalloc 2048
        .seh_endprologue

        cbz     x0, .Linvalid
        cbz     x1, .Linvalid
        cbz     x2, .Linvalid
        ldr     x9, [x1, #2176]
        cmp     x9, #256
        b.hi    .Linvalid
        mov     x19, x2
        mov     x20, x0
        mov     x21, x1
        adrp    x9, __guard_check_icall_fptr
        ldr     x9, [x9, :lo12:__guard_check_icall_fptr]
        mov     x15, x20
        blr     x9
        mov     x17, x21
        ldr     x9, [x17, #2176]
        add     x10, x17, #128
        mov     x11, sp
        cbz     x9, .Lregisters
.Lcopy:
        ldr     x12, [x10], #8
        str     x12, [x11], #8
        subs    x9, x9, #1
        b.ne    .Lcopy
.Lregisters:
        ldp     d0, d1, [x17, #64]
        ldp     d2, d3, [x17, #80]
        ldp     d4, d5, [x17, #96]
        ldp     d6, d7, [x17, #112]
        ldp     x0, x1, [x17]
        ldp     x2, x3, [x17, #16]
        ldp     x4, x5, [x17, #32]
        ldp     x6, x7, [x17, #48]
        blr     x20
        str     x0, [x19]
        str     d0, [x19, #8]
        mov     w0, #1
        b       .Lexit
.Linvalid:
        mov     w0, wzr
.Lexit:
        .seh_startepilogue
        add     sp, sp, #2048
        .seh_stackalloc 2048
        ldr     x21, [sp, #32]
        .seh_save_reg x21, 32
        ldp     x19, x20, [sp, #16]
        .seh_save_regp x19, 16
        ldp     x29, x30, [sp], #48
        .seh_save_fplr_x 48
        .seh_endepilogue
        ret
        .seh_endproc

// X2 only: explicit opcodes distinguish baseline exclusives from ARMv8.1 LSE.
.text
.global x2_exclusive
.type x2_exclusive,%function
// Atomically increments the shared uint64_t at x0 and returns its old value.
x2_exclusive:
1:  ldaxr x2, [x0]
    add x3, x2, #1
    stlxr w4, x3, [x0]
    cbnz w4, 1b
    mov x0, x2
    ret
.size x2_exclusive, .-x2_exclusive

.global x2_lse
.type x2_lse,%function
// Performs the same operation with a single LSE read-modify-write.
x2_lse:
    mov x1, #1
    ldaddal x1, x2, [x0]
    mov x0, x2
    ret
.size x2_lse, .-x2_lse

.global x2_neon
.type x2_neon,%function
// Doubles four 32-bit lanes and sums them to a scalar.
x2_neon:
    dup v0.4s, w0
    add v0.4s, v0.4s, v0.4s
    addv s1, v0.4s
    fmov w0, s1
    ret
.size x2_neon, .-x2_neon

.global x2_tls
.type x2_tls,%function
// Reads the simulated CPU's private word without touching the host thread pointer.
x2_tls:
    mrs x1, tpidr_el0
    ldr x0, [x1]
    ret
.size x2_tls, .-x2_tls

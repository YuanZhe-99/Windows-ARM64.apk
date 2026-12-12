// X2: fixture-only A64 execution. No APK entry, direct guest calls or fastmem.
#include "elf_loader.h"
#include <dynarmic/interface/A64/a64.h>
#include <dynarmic/interface/A64/config.h>
#include <dynarmic/interface/exclusive_monitor.h>
#include <windows.h>
#include <array>
#include <atomic>
#include <barrier>
#include <bit>
#include <cstdio>
#include <cstring>
#include <stdexcept>
#include <thread>
#ifdef X2_JNI
#include <jni.h>
#endif

static std::atomic<unsigned> writable{}, executable{};

/// Verifies each committed JIT region before emission or execution resumes.
extern "C" void X2CheckCache(const void* base, size_t size, bool rx) {
    auto p = reinterpret_cast<uintptr_t>(base);
    const auto end = p + size;
    while (p < end) {
        MEMORY_BASIC_INFORMATION region{};
        if (!VirtualQuery(reinterpret_cast<void*>(p), &region, sizeof(region)) ||
            region.State != MEM_COMMIT || region.Protect != (rx ? PAGE_EXECUTE_READ : PAGE_READWRITE))
            std::terminate();
        p = reinterpret_cast<uintptr_t>(region.BaseAddress) + region.RegionSize;
    }
    ++(rx ? executable : writable);
}

namespace {
using namespace winapk::guest;
using Dynarmic::A64::Vector;
using Dynarmic::HaltReason;
using HostFunction = uint64_t (*)(uint64_t, uint64_t);
constexpr GuestAddress done{0x1000}, add{0x1004}, reenter{0x1008};

/// Fails the probe even in Release builds.
void Check(bool ok, const char* what) {
    if (!ok) throw std::runtime_error(what);
}

/// Adds the two guest LP64 arguments on the host.
uint64_t HostAdd(uint64_t a, uint64_t b) { return a + b; }

/// Owns one simulated CPU, its stack and its checked N0 memory view.
class GuestExecutionBackend final : public Dynarmic::A64::UserCallbacks {
    const Module& image;
    uint64_t& counter;
    alignas(16) std::array<uint64_t, 8192> stack{};
    uint64_t privateWord, tls, budget = 100000, trap = 0;
    uint32_t pendingLse = 0;
    std::unique_ptr<Dynarmic::A64::Jit> cpu;

    /// Admits the stack, read-only TLS word, shared variable and checked ELF segments.
    bool Allowed(uint64_t p, size_t n, bool write) const {
        auto inside = [=](const void* base, size_t size) {
            return n <= size && p - reinterpret_cast<uintptr_t>(base) <= size - n;
        };
        return (!write && inside(&privateWord, sizeof(privateWord))) ||
               inside(stack.data(), sizeof(stack)) || inside(&counter, sizeof(counter)) ||
               image.Accessible({p}, n, write);
    }

    /// Records a fatal guest fault without unwinding through generated code.
    void Abort(uint64_t pc) {
        uint64_t offset = 0;
        const bool inModule = image.FaultAddress(pc, &offset);
        std::fprintf(stderr, "GUEST_EXECUTION_FAULT guestPc=0x%llx module=%s moduleOffset=%s0x%llx\n",
                     pc, image.Name().c_str(), inModule ? "" : "unmapped:", offset);
        cpu->HaltExecution(HaltReason::MemoryAbort);
    }

    /// Reads an unaligned value or requests immediate termination on an invalid range.
    template<class T> T Read(uint64_t p) {
        T result{};
        if constexpr (std::is_same_v<T, uint64_t>) {
            if (p == reinterpret_cast<uintptr_t>(&counter)) return std::atomic_ref(counter).load();
        }
        if (Allowed(p, sizeof(T), false)) std::memcpy(&result, reinterpret_cast<void*>(p), sizeof(T));
        else Abort(cpu->GetPC());
        return result;
    }

    /// Writes only to explicitly admitted writable data, including checks for RELRO overlap.
    template<class T> void Write(uint64_t p, T value) {
        if constexpr (std::is_same_v<T, uint64_t>) {
            if (p == reinterpret_cast<uintptr_t>(&counter)) return std::atomic_ref(counter).store(value);
        }
        if (Allowed(p, sizeof(T), true)) std::memcpy(reinterpret_cast<void*>(p), &value, sizeof(T));
        else Abort(cpu->GetPC());
    }

    /// Fetches only aligned executable guest words or a reserved synthetic HLE breakpoint.
    std::optional<uint32_t> MemoryReadCode(uint64_t p) override {
        if (p == done.value || p == add.value || p == reenter.value) return 0xd4200000; // BRK #0
        if (!image.Executable(p) || !image.Accessible({p}, 4, false)) return std::nullopt;
        ++fetches;
        const auto word = Read<uint32_t>(p);
        // The pinned frontend lacks LSE. Route 64-bit LDADDAL to a checked exit.
        return (word & 0xffe0fc00u) == 0xf8e00000u ? 0xd4200000u : word;
    }

    /// Adapts Dynarmic's five access widths to checked byte transfers.
#define ACCESS(bits, type) \
    type MemoryRead##bits(uint64_t p) override { return Read<type>(p); } \
    void MemoryWrite##bits(uint64_t p, type v) override { Write(p, v); }
    ACCESS(8, uint8_t)
    ACCESS(16, uint16_t)
    ACCESS(32, uint32_t)
    ACCESS(64, uint64_t)
    ACCESS(128, Vector)
#undef ACCESS

    /// Completes an exclusive store only on the shared, aligned fixture word.
    bool MemoryWriteExclusive64(uint64_t p, uint64_t value, uint64_t expected) override {
        if (p != reinterpret_cast<uintptr_t>(&counter)) {
            Abort(cpu->GetPC());
            return false;
        }
        return std::atomic_ref(counter).compare_exchange_strong(expected, value);
    }

    /// Stops before dispatch, so a host callback never recursively calls an active Run.
    void ExceptionRaised(uint64_t pc, Dynarmic::A64::Exception e) override {
        if (e == Dynarmic::A64::Exception::Breakpoint && image.Executable(pc)) {
            const auto word = Read<uint32_t>(pc);
            if ((word & 0xffe0fc00u) == 0xf8e00000u) {
                pendingLse = word;
                trap = pc;
                cpu->HaltExecution();
                return;
            }
        }
        if (e != Dynarmic::A64::Exception::Breakpoint ||
            (pc != done.value && pc != add.value && pc != reenter.value)) return Abort(pc);
        trap = pc;
        cpu->HaltExecution();
    }

    /// Completes a checked LDADDAL after Run returns, using the host's shared atomic word.
    void CompleteLoadAdd() {
        const auto rs = (pendingLse >> 16) & 31, rn = (pendingLse >> 5) & 31, rt = pendingLse & 31;
        const auto p = rn == 31 ? cpu->GetSP() : cpu->GetRegister(rn);
        Check(p == reinterpret_cast<uintptr_t>(&counter), "LDADDAL outside shared word");
        const auto increment = rs == 31 ? 0 : cpu->GetRegister(rs);
        const auto old = std::atomic_ref(counter).fetch_add(increment, std::memory_order_acq_rel);
        if (rt != 31) cpu->SetRegister(rt, old);
        cpu->ClearExclusiveState();
        cpu->SetPC(trap + 4);
        pendingLse = 0;
    }
    /// Refuses unsupported instructions instead of substituting an interpreter.
    void InterpreterFallback(uint64_t pc, size_t) override { Abort(pc); }
    /// Never forwards a guest syscall to Windows.
    void CallSVC(uint32_t) override { Abort(cpu->GetPC()); }
    /// Bounds all nested invocations with one instruction budget.
    void AddTicks(uint64_t n) override { budget -= (std::min)(n, budget); }
    /// Reports the remaining shared budget.
    uint64_t GetTicksRemaining() override { return budget; }
    /// Rejects an unimplemented timer access.
    uint64_t GetCNTPCT() override { Abort(cpu->GetPC()); return 0; }

public:
    uint64_t fetches = 0, callbacks = 0;
#ifdef X2_JNI
    JNIEnv* env = nullptr;
    jclass owner = nullptr;
    jmethodID callback = nullptr;
#endif
    /// Binds a unique processor ID to the shared global monitor.
    GuestExecutionBackend(const Module& m, uint64_t& shared, Dynarmic::ExclusiveMonitor& monitor, size_t id)
        : image(m), counter(shared), privateWord(0x1234000000000000ull + id),
          tls(reinterpret_cast<uintptr_t>(&privateWord)) {
        Dynarmic::A64::UserConfig config{};
        config.callbacks = this;
        config.processor_id = id;
        config.global_monitor = &monitor;
        config.tpidr_el0 = &tls;
        config.check_halt_on_memory_access = true;
        config.code_cache_size = 16 << 20;
        cpu = std::make_unique<Dynarmic::A64::Jit>(config);
        cpu->SetSP(reinterpret_cast<uintptr_t>(stack.data() + stack.size()));
    }

    /// Resolves an N0 export without converting it to a host callable.
    GuestAddress Entry(const char* name) const {
        GuestAddress entry{reinterpret_cast<uintptr_t>(image.Find(name))};
        Check(image.Executable(entry.value), name);
        return entry;
    }

    /// Enters an audited scalar signature, preserving suspended AAPCS64 state across HLE.
    uint64_t Call(GuestAddress entry, uint64_t a, uint64_t b = 0, unsigned depth = 0, Vector* fp = nullptr) {
        Check(depth <= 5 && !cpu->IsExecuting() && image.Executable(entry.value), "invalid entry/depth");
        const auto regs = cpu->GetRegisters();
        const auto vectors = cpu->GetVectors();
        const auto pc = cpu->GetPC(), sp = cpu->GetSP();
        const auto flags = cpu->GetPstate(), fpcr = cpu->GetFpcr(), fpsr = cpu->GetFpsr();
        cpu->SetPC(entry.value);
        cpu->SetRegister(0, a);
        cpu->SetRegister(1, b);
        cpu->SetRegister(30, done.value);
        for (;;) {
            trap = 0;
            const auto halt = cpu->Run();
            Check(halt == HaltReason::UserDefined1 && trap && budget, "unexpected halt or exhausted budget");
            if (pendingLse) {
                CompleteLoadAdd();
                continue;
            }
            Check(!(cpu->GetSP() & 15), "misaligned guest SP");
            if (trap == done.value) break;
            ++callbacks;
            const auto lr = cpu->GetRegister(30);
            Check(image.Executable(lr) || lr == done.value, "invalid HLE return");
            uint64_t result;
            if (trap == add.value) {
                const HostFunction fn = HostAdd;
                result = fn(cpu->GetRegister(0), cpu->GetRegister(1));
            } else {
#ifdef X2_JNI
                result = env->CallStaticLongMethod(owner, callback, static_cast<jlong>(cpu->GetRegister(0)));
                Check(!env->ExceptionCheck(), "Java callback failed");
#else
                result = 2 * Call(Entry("n0_reenter"), cpu->GetRegister(0), 0, depth + 1);
#endif
            }
            cpu->SetRegister(0, result);
            cpu->SetPC(lr);
        }
        Check(cpu->GetSP() == sp, "SP not restored");
        if (fp) *fp = cpu->GetVector(0);
        const auto result = cpu->GetRegister(0);
        cpu->SetRegisters(regs);
        cpu->SetVectors(vectors);
        cpu->SetSP(sp);
        cpu->SetPC(pc);
        cpu->SetPstate(flags);
        cpu->SetFpcr(fpcr);
        cpu->SetFpsr(fpsr);
        return result;
    }

    /// Ensures a guest store to text halts in checked memory before touching the host page.
    void TestWriteFault() {
        const auto text = Entry("n0_store");
        const auto before = MemoryReadCode(text.value);
        cpu->SetPC(text.value);
        cpu->SetRegister(0, text.value);
        cpu->SetRegister(1, 0);
        cpu->SetRegister(30, done.value);
        Check(cpu->Run() == HaltReason::MemoryAbort && before && before == MemoryReadCode(text.value),
              "guest text write was not rejected");
    }

    /// Exercises eight integer and eight FP registers plus four AAPCS64 stack arguments.
    void TestStack() {
        const auto top = cpu->GetSP();
        cpu->SetSP(top - 32);
        for (size_t i = 0; i < 8; ++i) {
            cpu->SetRegister(i, i + 1);
            cpu->SetVector(i, {std::bit_cast<uint64_t>(double(i + 1)), 0});
        }
        Write(top - 32, uint64_t{9});
        Write(top - 24, uint64_t{10});
        Write(top - 16, 9.0);
        Write(top - 8, 10.0);
        Vector result{};
        Call(Entry("n0_stack"), 1, 2, 0, &result);
        Check(std::bit_cast<double>(result[0]) == 770.0, "AAPCS64 stack/FP");
        cpu->SetSP(top);
    }

    /// Requires a warm hit and a fresh translation after explicit range invalidation.
    void TestCache() {
        const auto entry = Entry("n0_add_i32");
        Check(Call(entry, 20, 22) == 42, "integer result");
        const auto warm = fetches;
        Check(Call(entry, 7, 8) == 15 && warm && fetches == warm, "warm translation");
        cpu->InvalidateCacheRange(entry.value, 4);
        Check(Call(entry, 1, 2) == 3 && fetches > warm, "range invalidation");
    }
};

#ifdef X2_JNI
thread_local GuestExecutionBackend* active = nullptr;
#else
/// Races two simulated cores against host atomic increments on the same word.
void TestAtomics(const Module& image, uint64_t& counter) {
    Dynarmic::ExclusiveMonitor monitor(2);
    counter = 0;
    const auto p = reinterpret_cast<uintptr_t>(&counter);
    std::atomic<bool> failed{};
    std::barrier start(3);
    auto worker = [&](size_t id) {
        bool ready = false;
        try {
            GuestExecutionBackend backend(image, counter, monitor, id);
            const auto inc = backend.Entry(id ? "x2_lse" : "x2_exclusive");
            const auto local = backend.Entry("x2_tls");
            const auto expected = 0x1234000000000000ull + id;
            Check(backend.Call(local, 0) == expected, "initial TLS");
            ready = true;
            start.arrive_and_wait();
            for (int i = 0; i < 1000; ++i) Check(backend.Call(inc, p) < 3000, "exclusive result");
            Check(backend.Call(local, 0) == expected, "TLS after contention");
        } catch (...) {
            if (!ready) start.arrive_and_drop();
            failed = true;
        }
    };
    std::jthread first(worker, 0), second(worker, 1);
    start.arrive_and_wait();
    for (int i = 0; i < 1000; ++i) std::atomic_ref(counter).fetch_add(1);
    first.join();
    second.join();
    Check(!failed && counter == 3000, "LL/SC shared monitor or host atomic");
    std::puts("X2 LL/SC + LDADDAL + host=3000");
    std::puts("X2 TLS=2 isolated words");
    Check(writable && executable, "missing JIT protection changes");
    std::printf("X2 VirtualQuery RW=%u RX=%u\n", writable.load(), executable.load());
    GuestExecutionBackend cpu(image, counter, monitor, 0);
    Check(cpu.Call(cpu.Entry("x2_neon"), 7) == 56, "NEON");
    std::puts("X2 NEON=56");
    counter = 0;
    Check(cpu.Call(cpu.Entry("x2_lse"), p) == 0 && counter == 1, "LDADDAL");
    std::puts("X2 LDADDAL=1 (checked host assist)");
}
#endif
} // namespace

#ifdef X2_JNI
/// Preserves a pending Java exception or raises a managed error at the host boundary.
static jlong Reject(JNIEnv* env, const char* reason) {
    if (!env->ExceptionCheck()) {
        if (auto type = env->FindClass("java/lang/IllegalStateException")) env->ThrowNew(type, reason);
    }
    return 0;
}

/// Reenters the current thread's suspended fixture without handing its address to Java.
extern "C" JNIEXPORT jlong JNICALL Java_X2Reentry_enter(JNIEnv* env, jclass, jlong depth) {
    if (!active || depth < 0 || depth >= 5 || active->callbacks != 5 - depth)
        return Reject(env, "inactive or invalid X2 activation");
    try {
        return active->Call(active->Entry("n0_reenter"), depth, 0, 5 - depth);
    } catch (const std::exception& e) {
        return Reject(env, e.what());
    }
}

/// Keeps the image, CPU and JNI local reference alive only for this synchronous call chain.
extern "C" JNIEXPORT jlong JNICALL Java_X2Reentry_run(JNIEnv* env, jclass owner, jstring path) {
    if (active || !path) return Reject(env, "invalid X2 invocation");
    try {
        std::wstring file(env->GetStringLength(path), L'\0');
        env->GetStringRegion(path, 0, static_cast<jsize>(file.size()), reinterpret_cast<jchar*>(file.data()));
        if (env->ExceptionCheck()) return 0;
        uint64_t counter = 7;
        const GuestImport imports[] = {{"host_add", add}, {"host_reenter", reenter},
                                       {"host_counter", {reinterpret_cast<uintptr_t>(&counter)}}};
        LoadError error;
        auto image = LoadTranslated(file, imports, &error);
        if (!image) return Reject(env, error.reason.c_str());
        Dynarmic::ExclusiveMonitor monitor(1);
        GuestExecutionBackend backend(*image, counter, monitor, 0);
        backend.env = env;
        backend.owner = owner;
        backend.callback = env->GetStaticMethodID(owner, "callback", "(J)J");
        if (!backend.callback) return 0;
        active = &backend;
        const auto result = backend.Call(backend.Entry("n0_reenter"), 5);
        active = nullptr;
        backend.TestWriteFault();
        return result;
    } catch (const std::exception& e) {
        active = nullptr;
        return Reject(env, e.what());
    }
}
#else
/// Runs a single audited fixture; exit 2 is a loader refusal and 3 a failed execution assertion.
int wmain(int argc, wchar_t** argv) {
    const bool virtualTls = argc == 3 && std::wstring_view(argv[2]) == L"--virtual-tls";
    if (argc != 2 && !virtualTls) return 64;
    uint64_t counter = 7;
    const GuestImport imports[] = {{"host_add", add}, {"host_reenter", reenter},
                                    {"host_counter", {reinterpret_cast<uintptr_t>(&counter)}}};
    LoadError error;
    auto image = LoadTranslated(argv[1], imports, &error, virtualTls);
    if (!image) {
        std::printf("reject %s %s: %s\n", CategoryName(error.category), error.where.c_str(), error.reason.c_str());
        return 2;
    }
    try {
        if (image->Find("x2_exclusive")) {
            TestAtomics(*image, counter);
            return 0;
        }
        Dynarmic::ExclusiveMonitor monitor(1);
        GuestExecutionBackend backend(*image, counter, monitor, 0);
        const auto entry = backend.Entry("n0_add_i32");
        MEMORY_BASIC_INFORMATION pages{};
        Check(VirtualQuery(reinterpret_cast<void*>(entry.value), &pages, sizeof(pages)) &&
              pages.Protect == PAGE_READONLY && !image->Accessible(entry, 4, true) &&
              !image->Accessible({UINT64_MAX}, 8, false), "guest NX/range");
        backend.TestCache();
        backend.TestStack();
        Check(backend.Call(backend.Entry("n0_mul_long"), 1ull << 32, 3) == 3ull << 32, "LP64");
        Check(backend.Call(backend.Entry("n0_op"), 0, 9) == 81, "relocated call");
        Check(backend.Call(backend.Entry("n0_call_import"), 10, 11) == 49 && counter == 8, "HLE/zero-copy");
        Check(backend.Call(backend.Entry("n0_reenter"), 5) == 89 && backend.callbacks == 6, "five nested HLE calls");
        backend.TestWriteFault();
        std::printf("X2 T05 PASS hostArchitecture=x64 guestAbi=arm64-v8a guestExecution=translated "
                    "nativeProfile=N0 translationEngine=Dynarmic translationVersion=%s codeFetches=%llu invalidations=1\n",
                    ENGINE_COMMIT, backend.fetches);
        return 0;
    } catch (const std::exception& e) {
        std::fprintf(stderr, "X2 FAIL: %s\n", e.what());
        return 3;
    }
}
#endif

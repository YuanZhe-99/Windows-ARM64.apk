cmake_minimum_required(VERSION 3.24)
project(winapk_art_host LANGUAGES C CXX)

# Expat uses a CRT postfix for its own artifacts. ART's PE names are fixed by the loader.
set(CMAKE_RELEASE_POSTFIX "")

if(NOT WIN32 OR NOT MSVC)
  message(FATAL_ERROR "Use a Windows Visual Studio developer shell.")
elseif(CMAKE_CXX_COMPILER_ARCHITECTURE_ID STREQUAL "x64" OR CMAKE_CXX_COMPILER_ARCHITECTURE_ID STREQUAL "X64")
  set(art_target x86_64)
  set(art_suffix x64)
  add_compile_options(/clang:-mcx16)
elseif(CMAKE_CXX_COMPILER_ARCHITECTURE_ID STREQUAL "ARM64")
  set(art_target aarch64)
  set(art_suffix windows)
else()
  message(FATAL_ERROR "Unsupported ART target ${CMAKE_CXX_COMPILER_ARCHITECTURE_ID}")
endif()

set(AOSP_ROOT "" CACHE PATH "Materialized Android 13 r84 source tree")
set(JDK_ROOT "" CACHE PATH "Windows JDK used for its JNI declarations")
if(NOT EXISTS "${AOSP_ROOT}/art/libdexfile/dex/modifiers.cc" OR NOT EXISTS "${JDK_ROOT}/include/win32/jni_md.h")
  message(FATAL_ERROR "Set AOSP_ROOT and JDK_ROOT to the verified source tree and Windows JDK.")
endif()

enable_testing()
set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
add_compile_options(/W4 /WX)

add_executable(art_heap_window_test heap_window_test.cpp)
add_test(NAME art_heap_window COMMAND art_heap_window_test)

add_library(art_jni_abi_fixture SHARED jni_abi_fixture.cpp)
add_library(dex_jni_semantics SHARED dex_jni_semantics.cpp)
get_filename_component(llvm_bin "${CMAKE_CXX_COMPILER}" DIRECTORY)
set(switch_object "${CMAKE_CURRENT_BINARY_DIR}/art_switch_windows.obj")
add_custom_command(OUTPUT "${switch_object}"
  COMMAND "${llvm_bin}/clang.exe" --target=${art_target}-pc-windows-msvc -c
    "${CMAKE_CURRENT_SOURCE_DIR}/art_switch_${art_suffix}.S" -o "${switch_object}"
  DEPENDS art_switch_${art_suffix}.S VERBATIM)
add_executable(art_switch_test art_switch_test.cpp "${switch_object}")
target_compile_options(art_switch_test PRIVATE /guard:cf)
target_link_options(art_switch_test PRIVATE /guard:cf)
add_test(NAME art_switch_windows COMMAND art_switch_test)
set_tests_properties(art_switch_windows PROPERTIES TIMEOUT 15)
set(native_call_object "${CMAKE_CURRENT_BINARY_DIR}/art_jni_call_windows.obj")
add_custom_command(OUTPUT "${native_call_object}"
  COMMAND "${llvm_bin}/clang.exe" --target=${art_target}-pc-windows-msvc -c
    "${CMAKE_CURRENT_SOURCE_DIR}/art_jni_call_${art_suffix}.S" -o "${native_call_object}"
  DEPENDS art_jni_call_${art_suffix}.S VERBATIM)
add_executable(art_jni_abi_test jni_abi_test.cpp art_jni_call_windows.cpp "${native_call_object}")
foreach(target art_jni_abi_fixture art_jni_abi_test dex_jni_semantics)
  target_include_directories(${target} SYSTEM PRIVATE "${JDK_ROOT}/include" "${JDK_ROOT}/include/win32")
  target_compile_options(${target} PRIVATE /guard:cf)
  target_link_options(${target} PRIVATE /guard:cf)
endforeach()
add_test(NAME art_jni_abi COMMAND art_jni_abi_test $<TARGET_FILE:art_jni_abi_fixture>)

add_executable(art_pe_loader_test art_pe_loader_test.cpp art_pe_loader_windows.cpp art_native_loader_windows.cpp)
target_include_directories(art_pe_loader_test PRIVATE win_compat)
target_include_directories(art_pe_loader_test SYSTEM PRIVATE
  "${AOSP_ROOT}/art/libnativeloader/include" "${AOSP_ROOT}/libnativehelper/include_jni")
add_test(NAME art_pe_loader COMMAND art_pe_loader_test $<TARGET_FILE:art_jni_abi_fixture>)
set_tests_properties(art_pe_loader PROPERTIES TIMEOUT 15)

add_executable(art_vm_probe art_vm_probe_windows.cpp art_pe_loader_windows.cpp)
add_executable(trace_art_crash trace_art_crash.cpp)
target_include_directories(art_vm_probe PRIVATE win_compat)
target_include_directories(art_vm_probe SYSTEM PRIVATE "${JDK_ROOT}/include" "${JDK_ROOT}/include/win32")
target_compile_options(art_vm_probe PRIVATE /guard:cf)
target_link_options(art_vm_probe PRIVATE /guard:cf)

add_executable(art_dex_modifiers_test dex_modifiers_test.cpp "${AOSP_ROOT}/art/libdexfile/dex/modifiers.cc")
target_include_directories(art_dex_modifiers_test PRIVATE "${AOSP_ROOT}/art/libdexfile")
add_test(NAME art_dex_modifiers COMMAND art_dex_modifiers_test)

set(ART_BASE "${AOSP_ROOT}/art/libartbase/base")
set(LIBBASE "${AOSP_ROOT}/system/libbase")
set_property(DIRECTORY APPEND PROPERTY CMAKE_CONFIGURE_DEPENDS "${ART_BASE}/mem_map.h" "${ART_BASE}/mem_map.cc")
file(READ "${ART_BASE}/mem_map.h" mem_map_header)
file(READ "${ART_BASE}/mem_map.cc" mem_map_source)
string(FIND "${mem_map_source}" "#ifndef _WIN32\n  if (mprotect(base_begin_, base_size_, prot) == 0) {" protect_begin)
if(protect_begin EQUAL -1)
  message(FATAL_ERROR "Unexpected r84 MemMap::Protect implementation")
endif()
string(REPLACE "off_t" "int64_t" mem_map_header "${mem_map_header}")
string(REPLACE "#include \"macros.h\"" "#include \"base/macros.h\"" mem_map_header "${mem_map_header}")
string(REPLACE "off_t" "int64_t" mem_map_source "${mem_map_source}")
string(REPLACE "#include \"mem_map.h\"" "#include \"mem_map.h\"\n#include \"mem_map_windows_api.h\""
  mem_map_source "${mem_map_source}")
string(REPLACE "#ifndef _WIN32\n  if (mprotect(base_begin_, base_size_, prot) == 0) {\n    prot_ = prot;\n    return true;\n  }\n#endif"
  "  if (WinArtProtect(base_begin_, base_size_, prot)) {\n    prot_ = prot;\n    return true;\n  }" mem_map_source "${mem_map_source}")
file(GENERATE OUTPUT "${CMAKE_CURRENT_BINARY_DIR}/overlay/base/mem_map.h" CONTENT "${mem_map_header}")
file(GENERATE OUTPUT "${CMAKE_CURRENT_BINARY_DIR}/overlay/base/mem_map.cc" CONTENT "${mem_map_source}")

add_library(art_mem_map STATIC "${CMAKE_CURRENT_BINARY_DIR}/overlay/base/mem_map.cc" mem_map_target_windows.cpp)
target_include_directories(art_mem_map PRIVATE "${CMAKE_CURRENT_SOURCE_DIR}" "${ART_BASE}")
target_include_directories(art_mem_map SYSTEM PUBLIC
  "${CMAKE_CURRENT_BINARY_DIR}/overlay" "${AOSP_ROOT}/art/libartbase" "${LIBBASE}/include")
target_include_directories(art_mem_map PUBLIC win_compat "${CMAKE_CURRENT_SOURCE_DIR}")
target_compile_definitions(art_mem_map PUBLIC ART_HEAP_BASE_RELATIVE ART_STATIC_LIBARTBASE NOMINMAX)
target_compile_definitions(art_mem_map PRIVATE _CRT_SECURE_NO_WARNINGS)
target_compile_options(art_mem_map PRIVATE /W0)
target_compile_options(art_mem_map PUBLIC "$<$<COMPILE_LANGUAGE:CXX>:/FIart_build_abi.h>")

add_executable(art_mem_map_target_test mem_map_target_test.cpp)
target_link_libraries(art_mem_map_target_test PRIVATE art_mem_map)
add_test(NAME art_mem_map_target COMMAND art_mem_map_target_test)

add_executable(art_mem_map_test mem_map_test.cpp test_logging.cpp "${LIBBASE}/stringprintf.cpp")
target_link_libraries(art_mem_map_test PRIVATE art_mem_map)
target_compile_definitions(art_mem_map_test PRIVATE _CRT_SECURE_NO_WARNINGS)
add_test(NAME art_mem_map COMMAND art_mem_map_test)

add_executable(art_wait_test art_wait_test.cpp art_wait_windows.cpp)
target_compile_definitions(art_wait_test PRIVATE ART_WINDOWS_WAIT_TESTING)
target_include_directories(art_wait_test PRIVATE win_compat "${CMAKE_CURRENT_SOURCE_DIR}")
add_test(NAME art_wait COMMAND art_wait_test)

add_executable(art_tls_test art_tls_test.cpp art_tls_windows.cpp)
add_test(NAME art_tls COMMAND art_tls_test)

add_executable(art_thread_stack_test art_thread_stack_windows.cpp art_thread_windows.cpp)
target_include_directories(art_thread_stack_test PRIVATE win_compat "${CMAKE_CURRENT_SOURCE_DIR}")
add_test(NAME art_thread_stack COMMAND art_thread_stack_test)

add_executable(art_atomic_pair_test art_atomic_pair_test.cpp)
add_test(NAME art_atomic_pair COMMAND art_atomic_pair_test)
set_tests_properties(art_atomic_pair PROPERTIES TIMEOUT 15)

add_executable(art_exec_test art_exec_test.cpp art_exec_windows.cpp)
target_include_directories(art_exec_test SYSTEM PRIVATE "${AOSP_ROOT}/art/runtime")
add_test(NAME art_no_aot COMMAND art_exec_test)
set_tests_properties(art_no_aot PROPERTIES TIMEOUT 15)

add_executable(art_file_lock_test art_file_lock_test.cpp)
target_include_directories(art_file_lock_test PRIVATE win_compat)
add_test(NAME art_file_lock COMMAND art_file_lock_test)
set_tests_properties(art_file_lock PROPERTIES TIMEOUT 15)

set_tests_properties(art_heap_window art_jni_abi art_dex_modifiers art_mem_map_target art_mem_map art_wait art_tls art_thread_stack
  PROPERTIES TIMEOUT 15)

set(ART_DEX_FIXTURE "" CACHE FILEPATH "Raw DEX rebuilt from the upstream E0 Java source")
if(ART_DEX_FIXTURE)
  set(DEX_LIB "${AOSP_ROOT}/art/libdexfile")
  set(ZLIB "${AOSP_ROOT}/external/zlib")
  set(ART_DEX_ENUM_SOURCE "" CACHE FILEPATH "Upstream generated operator definitions for dex_file.h")
  if(NOT EXISTS "${ART_DEX_ENUM_SOURCE}")
    message(FATAL_ERROR "Generate ART_DEX_ENUM_SOURCE using art/tools/generate_operator_out.py art/libdexfile art/libdexfile/dex/dex_file.h")
  endif()
  set(dex_sources compact_dex_file compact_offset_table descriptors_names dex_file dex_file_layout
    dex_file_exception_helpers dex_file_loader dex_file_tracking_registrar dex_file_verifier dex_instruction modifiers primitive
    signature standard_dex_file type_lookup_table utf)
  list(TRANSFORM dex_sources PREPEND "${DEX_LIB}/dex/")
  list(TRANSFORM dex_sources APPEND ".cc")
  set(zlib_sources adler32 cpu_features crc32 deflate inflate inffast inftrees trees zutil)
  foreach(source IN LISTS zlib_sources)
    list(APPEND zlib_files "${ZLIB}/${source}.c")
  endforeach()
  add_library(art_dex_core STATIC ${dex_sources} "${ART_DEX_ENUM_SOURCE}" zip_dex_windows.cpp
    "${ART_BASE}/enums.cc" "${ART_BASE}/hiddenapi_flags.cc" ${zlib_files}
    "${ZLIB}/contrib/minizip/ioapi.c" "${ZLIB}/contrib/minizip/unzip.c" "${LIBBASE}/strings.cpp")
  target_link_libraries(art_dex_core PUBLIC art_mem_map)
  target_include_directories(art_dex_core SYSTEM PUBLIC "${DEX_LIB}" "${ZLIB}" PRIVATE
    "${ZLIB}/contrib/minizip" "${AOSP_ROOT}/system/libziparchive/include" "${AOSP_ROOT}/external/googletest/googletest/include"
    "${JDK_ROOT}/include" "${JDK_ROOT}/include/win32")
  target_compile_definitions(art_dex_core PRIVATE _CRT_SECURE_NO_WARNINGS CPU_NO_SIMD NOUNCRYPT)
  target_compile_options(art_dex_core PRIVATE /W0 /Gy)
  set_source_files_properties("${DEX_LIB}/dex/descriptors_names.cc" PROPERTIES COMPILE_OPTIONS /FIalgorithm)
  set_source_files_properties("${DEX_LIB}/dex/dex_file_loader.cc" PROPERTIES COMPILE_OPTIONS /FIoptional)
  set_source_files_properties("${DEX_LIB}/dex/dex_file_layout.cc" PROPERTIES COMPILE_OPTIONS /FIsys/mman.h)
  set_source_files_properties("${LIBBASE}/strings.cpp" PROPERTIES COMPILE_DEFINITIONS strncasecmp=_strnicmp)
  add_executable(art_dex_verify_test dex_verify_test.cpp test_logging.cpp "${LIBBASE}/stringprintf.cpp")
  target_link_libraries(art_dex_verify_test PRIVATE art_dex_core)
  target_include_directories(art_dex_verify_test SYSTEM PRIVATE "${JDK_ROOT}/include" "${JDK_ROOT}/include/win32"
    "${AOSP_ROOT}/system/libziparchive/include" "${AOSP_ROOT}/external/googletest/googletest/include")
  target_compile_definitions(art_dex_verify_test PRIVATE _CRT_SECURE_NO_WARNINGS)
  target_link_options(art_dex_verify_test PRIVATE /OPT:REF /INCREMENTAL:NO)
  add_test(NAME art_dex_verify COMMAND art_dex_verify_test "${ART_DEX_FIXTURE}")
  set_tests_properties(art_dex_verify PROPERTIES TIMEOUT 15)
  set(ART_BOOT_INPUTS "" CACHE PATH "Directory containing the fingerprinted SDK 33 boot inputs")
  if(ART_BOOT_INPUTS)
    add_test(NAME art_boot_dex_verify COMMAND art_dex_verify_test "${ART_DEX_FIXTURE}" "${ART_BOOT_INPUTS}")
    set_tests_properties(art_boot_dex_verify PROPERTIES TIMEOUT 60)
  endif()
endif()

include(icu_windows.cmake)
if(TARGET art_dex_core)
  include(ojluni_windows.cmake)
endif()
include(art_boot_loader_windows.cmake)
include(art_runtime_support_windows.cmake)
include(core_deps_windows.cmake)
include(javacore_windows.cmake)
include(openjdk_windows.cmake)

set(ART_MEMCMP_OBJECT "" CACHE FILEPATH "COFF leaf generated from r84 memcmp16_arm64.S")
set(ART_INDEXOF_OBJECT "" CACHE FILEPATH "COFF leaf generated from r84 quick_entrypoints_arm64.S")
set(ART_ASM_HEADER_DIR "" CACHE PATH "Directory containing the Windows ART asm_defines.h")
if(ART_MEMCMP_OBJECT)
  add_executable(art_memcmp16_test art_memcmp16_test.cpp "${ART_MEMCMP_OBJECT}")
  if(ART_INDEXOF_OBJECT OR art_target STREQUAL "x86_64")
    if(ART_INDEXOF_OBJECT)
      target_sources(art_memcmp16_test PRIVATE "${ART_INDEXOF_OBJECT}")
    endif()
    target_include_directories(art_memcmp16_test PRIVATE "${ART_ASM_HEADER_DIR}")
    target_compile_definitions(art_memcmp16_test PRIVATE ART_TEST_INDEXOF)
  endif()
  add_test(NAME art_memcmp16 COMMAND art_memcmp16_test)
  set_tests_properties(art_memcmp16 PROPERTIES TIMEOUT 15)
endif()

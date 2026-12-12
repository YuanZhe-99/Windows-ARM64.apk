if(NOT TARGET art_boot_loader)
  return()
endif()

add_library(art_runtime_support STATIC art_runtime_platform_windows.cpp art_exec_windows.cpp
  art_quick_markers_windows.cpp art_zygote_windows.cpp art_native_bridge_windows.cpp
  art_wait_windows.cpp art_tls_windows.cpp art_thread_windows.cpp art_jni_call_windows.cpp
  art_pe_loader_windows.cpp art_native_loader_windows.cpp art_android_log_windows.cpp test_logging.cpp
  "${prepared_base}/time_utils.cc" "${prepared_base}/runtime_debug.cc" "${prepared_base}/allocator.cc"
  "${prepared_base}/arena_allocator.cc" "${prepared_base}/arena_bit_vector.cc" "${prepared_base}/bit_vector.cc"
  "${prepared_base}/malloc_arena_pool.cc" "${prepared_base}/memory_region.cc"
  "${prepared_base}/scoped_arena_allocator.cc" "${prepared_base}/metrics/metrics_common.cc"
  "${prepared_base}/scoped_flock.cc"
  "${prepared_base}/utils.cc" "${prepared_base}/memfd.cc" "${prepared_base}/membarrier.cc"
  "${prepared_base}/compiler_filter.cc" "${prepared_base}/flags.cc"
  "${prepared_base}/logging.cc"
  "${prepared_art}/odrefresh/odr_statslog_host.cc"
  "${prepared_art}/libelffile/elf/xz_utils.cc"
  "${LIBBASE}/parsebool.cpp" "${LIBBASE}/properties.cpp" "${AOSP_ROOT}/external/lz4/lib/lz4.c"
  "${prepared_art}/libprofile/profile/profile_boot_info.cc"
  "${prepared_art}/libprofile/profile/profile_compilation_info.cc"
  "${prepared_base}/hex_dump.cc" "${LIBBASE}/stringprintf.cpp"
  "${AOSP_ROOT}/libnativehelper/JNIHelp.c" "${AOSP_ROOT}/libnativehelper/ExpandableString.c")
if(art_target STREQUAL "x86_64")
  target_sources(art_runtime_support PRIVATE art_thread_x64.cpp
    "${AOSP_ROOT}/external/cpu_features/src/cpuinfo_x86.c")
  set_source_files_properties("${AOSP_ROOT}/external/cpu_features/src/cpuinfo_x86.c"
    PROPERTIES INCLUDE_DIRECTORIES "${AOSP_ROOT}/external/cpu_features/include")
endif()
if(EXISTS "${CMAKE_CURRENT_SOURCE_DIR}/generated_runtime_enums.cc")
  target_sources(art_runtime_support PRIVATE generated_runtime_enums.cc)
endif()
target_link_libraries(art_runtime_support PUBLIC art_boot_loader)
target_include_directories(art_runtime_support PRIVATE "${CMAKE_CURRENT_SOURCE_DIR}" win_compat)
target_include_directories(art_runtime_support SYSTEM PRIVATE
  "${prepared_art}/runtime" "${prepared_art}/libnativeloader/include" "${prepared_art}/libartpalette/include"
  "${prepared_art}/libnativebridge/include"
  "${prepared_art}/odrefresh/include"
  "${prepared_art}/libelffile" "${ART_RUNTIME_SOURCES}/external/lzma/C"
  "${prepared_art}/libprofile" "${AOSP_ROOT}/libnativehelper/include_jni" "${AOSP_ROOT}/libnativehelper/include"
  "${AOSP_ROOT}/system/logging/liblog/include")
target_compile_definitions(art_runtime_support PRIVATE _CRT_SECURE_NO_WARNINGS ART_DEFAULT_GC_TYPE_IS_SS ART_RUNTIME_LOGGING
  ART_STACK_OVERFLOW_GAP_arm=16384 ART_STACK_OVERFLOW_GAP_arm64=16384
  ART_STACK_OVERFLOW_GAP_x86=16384 ART_STACK_OVERFLOW_GAP_x86_64=16384)
target_compile_options(art_runtime_support PRIVATE /W0 /guard:cf
  "$<$<COMPILE_LANGUAGE:CXX>:/FIbase/mem_map.h;/FIart_file_compat.h;/FIoptional;/FIalgorithm>")

set(lzma_root "${ART_RUNTIME_SOURCES}/external/lzma/C")
set(lzma_sources 7zAlloc 7zArcIn 7zBuf2 7zBuf 7zCrc 7zCrcOpt 7zDec 7zFile 7zStream
  Aes AesOpt Alloc Bcj2 Bra86 Bra BraIA64 CpuArch Delta LzFind Lzma2Dec Lzma2Enc Lzma86Dec
  Lzma86Enc LzmaDec LzmaEnc LzmaLib Ppmd7 Ppmd7Dec Ppmd7Enc Sha256 Sort Xz XzCrc64 XzCrc64Opt
  XzDec XzEnc XzIn Bcj2Enc DllSecur LzFindMt Lzma2DecMt MtCoder MtDec Threads)
if(art_target STREQUAL "x86_64")
  # ART consumes XZ, not encrypted 7z archives. Avoid MSVC-only AES-NI intrinsics.
  list(REMOVE_ITEM lzma_sources Aes AesOpt)
endif()
foreach(source IN LISTS lzma_sources)
  target_sources(art_runtime_support PRIVATE "${lzma_root}/${source}.c")
endforeach()
target_compile_definitions(art_runtime_support PRIVATE _7ZIP_ST)

add_executable(art_quick_markers_test art_quick_markers_test.cpp)
target_link_libraries(art_quick_markers_test PRIVATE art_runtime_support)
target_include_directories(art_quick_markers_test SYSTEM PRIVATE
  "${prepared_art}/runtime" "${AOSP_ROOT}/libnativehelper/include_jni")
add_test(NAME art_quick_markers COMMAND art_quick_markers_test)
add_test(NAME art_quick_refusal COMMAND "${CMAKE_COMMAND}" "-DPROBE=$<TARGET_FILE:art_quick_markers_test>"
  -P "${CMAKE_CURRENT_SOURCE_DIR}/assert_quick_refusal.cmake")
set_tests_properties(art_quick_markers art_quick_refusal PROPERTIES TIMEOUT 15)

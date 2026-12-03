set(ART_RUNTIME_SOURCES "" CACHE PATH "Prepared r84 source tree containing the Windows ART overlays")
if(NOT ART_RUNTIME_SOURCES OR NOT ART_BOOT_INPUTS OR NOT TARGET art_dex_core)
  return()
endif()
set(prepared_art "${ART_RUNTIME_SOURCES}/art")
set(prepared_base "${prepared_art}/libartbase/base")
add_library(art_boot_loader STATIC
  "${prepared_base}/os_linux.cc" "${prepared_base}/unix_file/fd_file.cc"
  "${prepared_base}/zip_archive.cc" "${prepared_base}/file_magic.cc"
  "${prepared_base}/file_utils.cc" "${prepared_art}/libartbase/arch/instruction_set.cc"
  "${prepared_art}/libdexfile/dex/art_dex_file_loader.cc" art_boot_support_windows.cpp
  art_palette_windows.cpp)
target_link_libraries(art_boot_loader PUBLIC art_dex_core)
target_include_directories(art_boot_loader SYSTEM PRIVATE
  "${prepared_art}/libartpalette/include" "${AOSP_ROOT}/libnativehelper/include_jni"
  "${AOSP_ROOT}/system/libziparchive/include" "${AOSP_ROOT}/external/googletest/googletest/include")
target_compile_definitions(art_boot_loader PRIVATE _CRT_SECURE_NO_WARNINGS ART_FRAME_SIZE_LIMIT=1736
  ART_STACK_OVERFLOW_GAP_arm=16384 ART_STACK_OVERFLOW_GAP_arm64=16384
  ART_STACK_OVERFLOW_GAP_x86=16384 ART_STACK_OVERFLOW_GAP_x86_64=16384)
target_compile_options(art_boot_loader PRIVATE /W0 /FIbase/mem_map.h /FIart_file_compat.h /FIoptional /FIalgorithm)

add_executable(art_boot_loader_test art_boot_loader_test.cpp test_logging.cpp "${LIBBASE}/stringprintf.cpp")
target_link_libraries(art_boot_loader_test PRIVATE art_boot_loader)
target_include_directories(art_boot_loader_test SYSTEM PRIVATE "${AOSP_ROOT}/libnativehelper/include_jni")
target_compile_definitions(art_boot_loader_test PRIVATE _CRT_SECURE_NO_WARNINGS)
add_test(NAME art_boot_loader COMMAND art_boot_loader_test "${ART_BOOT_INPUTS}")
set_tests_properties(art_boot_loader PROPERTIES TIMEOUT 30)

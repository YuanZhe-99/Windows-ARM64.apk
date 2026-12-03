set(ojluni "${AOSP_ROOT}/libcore/ojluni/src/main/native")
add_executable(art_ojluni_leaf_test ojluni_leaf_test.cpp art_android_log_windows.cpp
  "${ojluni}/Adler32.c" "${ojluni}/CRC32.c" "${ojluni}/Float.c" "${ojluni}/Double.c"
  "${AOSP_ROOT}/libnativehelper/JNIHelp.c" "${AOSP_ROOT}/libnativehelper/ExpandableString.c")
target_link_libraries(art_ojluni_leaf_test PRIVATE art_dex_core)
target_include_directories(art_ojluni_leaf_test SYSTEM PRIVATE
  "${ojluni}" "${AOSP_ROOT}/libnativehelper/include_jni" "${AOSP_ROOT}/libnativehelper/include"
  "${AOSP_ROOT}/libnativehelper/include_platform" "${AOSP_ROOT}/libnativehelper/include_platform_header_only"
  "${AOSP_ROOT}/system/logging/liblog/include")
target_compile_definitions(art_ojluni_leaf_test PRIVATE _CRT_SECURE_NO_WARNINGS)
target_compile_options(art_ojluni_leaf_test PRIVATE "$<$<COMPILE_LANGUAGE:C>:/W0>")
add_test(NAME art_ojluni_leaf COMMAND art_ojluni_leaf_test)
set_tests_properties(art_ojluni_leaf PROPERTIES TIMEOUT 15)

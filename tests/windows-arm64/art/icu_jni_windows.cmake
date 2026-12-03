set(icu_bridge "${ART_ICU_ROOT}/android_icu4j/libcore_bridge/src/native")
if(NOT EXISTS "${icu_bridge}/Register.cpp")
  message(FATAL_ERROR "The pinned ICU source tree must include the Java JNI bridge")
endif()
file(GLOB icu_jni_sources CONFIGURE_DEPENDS "${icu_bridge}/*.cpp")
add_library(art_icu_jni_objects OBJECT ${icu_jni_sources})
target_link_libraries(art_icu_jni_objects PRIVATE art_icu_i18n)
target_include_directories(art_icu_jni_objects PRIVATE win_compat "${CMAKE_CURRENT_SOURCE_DIR}")
target_include_directories(art_icu_jni_objects SYSTEM PRIVATE
  "${AOSP_ROOT}/libnativehelper/include_jni" "${AOSP_ROOT}/libnativehelper/include"
  "${AOSP_ROOT}/libnativehelper/include_platform_header_only" "${AOSP_ROOT}/libnativehelper/header_only_include"
  "${AOSP_ROOT}/system/logging/liblog/include" "${AOSP_ROOT}/system/libbase/include"
  "${ART_ICU_ROOT}/android_icu4c/include" "${AOSP_ROOT}/art/libartbase")
target_compile_definitions(art_icu_jni_objects PRIVATE U_USING_ICU_NAMESPACE=0 NOMINMAX _CRT_SECURE_NO_WARNINGS)
target_compile_options(art_icu_jni_objects PRIVATE /W0 /FIfunctional)
set_source_files_properties("${icu_bridge}/Register.cpp" PROPERTIES COMPILE_DEFINITIONS JNI_OnLoad=R84IcuJniOnLoad)
set_source_files_properties("${AOSP_ROOT}/libcore/ojluni/src/main/native/Character.cpp" PROPERTIES COMPILE_OPTIONS /W0)

add_library(art_icu_jni_link_probe SHARED $<TARGET_OBJECTS:art_icu_jni_objects>
  "${AOSP_ROOT}/libcore/ojluni/src/main/native/Character.cpp"
  "${AOSP_ROOT}/libnativehelper/JNIHelp.c" "${AOSP_ROOT}/libnativehelper/ExpandableString.c"
  art_android_log_windows.cpp test_logging.cpp icu_jni_entry_windows.cpp icu_data_windows.cpp)
target_link_libraries(art_icu_jni_link_probe PRIVATE art_icu_i18n art_icu_data_stub)
target_include_directories(art_icu_jni_link_probe PRIVATE win_compat)
target_include_directories(art_icu_jni_link_probe SYSTEM PRIVATE
  "${AOSP_ROOT}/libnativehelper/include_jni" "${AOSP_ROOT}/libnativehelper/include"
  "${AOSP_ROOT}/libnativehelper/include_platform_header_only"
  "${AOSP_ROOT}/system/logging/liblog/include" "${AOSP_ROOT}/art/libartbase"
  "${AOSP_ROOT}/system/libbase/include" "${AOSP_ROOT}/libcore/ojluni/src/main/native")
target_compile_definitions(art_icu_jni_link_probe PRIVATE _CRT_SECURE_NO_WARNINGS NOMINMAX)
set_target_properties(art_icu_jni_link_probe PROPERTIES OUTPUT_NAME libicu_jni)
target_link_options(art_icu_jni_link_probe PRIVATE /EXPORT:JNI_OnLoad)
add_test(NAME art_icu_jni_pe COMMAND art_pe_loader_test $<TARGET_FILE:art_jni_abi_fixture> bundled-icu)
set_tests_properties(art_icu_jni_pe PROPERTIES TIMEOUT 15)
